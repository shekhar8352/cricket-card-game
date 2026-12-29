package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CardForm summarises a card's match ratings.
type CardForm struct {
	Avg     float64   `json:"avg"`
	Matches int       `json:"matches"`
	Best    float64   `json:"best"`
	Recent  []float64 `json:"recent"` // last 5, oldest first
}

// MatchXPEntry is one card's result from a finished match.
type MatchXPEntry struct {
	CardID uuid.UUID
	Rating float64
	XP     int
}

// lockUser locks the player's row and returns their training XP. Anything that
// changes several of a player's cards takes this lock before any card, so two
// such changes wait for each other instead of deadlocking.
func lockUser(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (trainingXP int, err error) {
	err = tx.QueryRow(ctx, `SELECT training_xp FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&trainingXP)
	return trainingXP, err
}

// RecordMatchXP stores ratings and applies XP for one user's cards in one
// transaction. It is idempotent per (card, match): a retry never pays twice.
// apply works out a card's new level and XP from the card as it is now, so
// training done since the match ended is kept.
func (s *Store) RecordMatchXP(ctx context.Context, matchID, userID uuid.UUID, entries []MatchXPEntry,
	apply func(c CardRow, gain int) (level, xp int)) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	for _, e := range entries {
		tag, err := tx.Exec(ctx, `
			INSERT INTO card_ratings (card_id, match_id, user_id, rating, xp)
			SELECT $1, $2, $3, $4, $5 WHERE EXISTS (SELECT 1 FROM cards WHERE id=$1 AND user_id=$3)
			ON CONFLICT (card_id, match_id) DO NOTHING`,
			e.CardID, matchID, userID, e.Rating, e.XP)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue // already recorded, or the card no longer exists
		}
		c, err := s.lockCard(ctx, tx, userID, e.CardID)
		if err != nil {
			return err
		}
		level, xp := apply(c, e.XP)
		if _, err := tx.Exec(ctx, `UPDATE cards SET xp=$2, level=$3 WHERE id=$1`, e.CardID, xp, level); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// CardForms returns rating summaries for all of a user's cards that have played.
func (s *Store) CardForms(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]CardForm, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT card_id, rating::float8,
			row_number() OVER (PARTITION BY card_id ORDER BY created_at DESC) AS rn
		FROM card_ratings WHERE user_id=$1
		ORDER BY card_id, created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type acc struct {
		sum    float64
		n      int
		best   float64
		recent []float64
	}
	tmp := map[uuid.UUID]*acc{}
	for rows.Next() {
		var id uuid.UUID
		var r float64
		var rn int
		if err := rows.Scan(&id, &r, &rn); err != nil {
			return nil, err
		}
		a := tmp[id]
		if a == nil {
			a = &acc{}
			tmp[id] = a
		}
		a.sum += r
		a.n++
		if r > a.best {
			a.best = r
		}
		if rn <= 5 {
			a.recent = append(a.recent, r)
		}
	}
	out := make(map[uuid.UUID]CardForm, len(tmp))
	for id, a := range tmp {
		out[id] = CardForm{Avg: float64(int(a.sum/float64(a.n)*10+0.5)) / 10, Matches: a.n, Best: a.best, Recent: a.recent}
	}
	return out, rows.Err()
}

// MatchXP returns what each of the user's cards earned in one match.
func (s *Store) MatchXP(ctx context.Context, matchID, userID uuid.UUID) (map[string]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT card_id, xp FROM card_ratings WHERE match_id=$1 AND user_id=$2`, matchID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id uuid.UUID
		var xp int
		if err := rows.Scan(&id, &xp); err != nil {
			return nil, err
		}
		out[id.String()] = xp
	}
	return out, rows.Err()
}

// TrainPlan decides the outcome of a training session from locked card rows and
// the player's training XP balance.
type TrainPlan func(target CardRow, sacrifices []CardRow, balance int) (TrainOutcome, error)

// TrainOutcome is the target after training, and what the session gave and cost.
type TrainOutcome struct {
	Level, XP int
	Path      string
	Gained    int
	Spent     int // training XP taken from the player's balance
}

var ErrNotOwned = errors.New("not your card")

// lockCard reads one of the player's cards and holds it until tx ends.
func (s *Store) lockCard(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID) (CardRow, error) {
	c, err := s.scanCard(tx.QueryRow(ctx, cardSelect+` WHERE c.id=$1 FOR UPDATE OF c`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, fmt.Errorf("card %s not found", id)
	}
	if err == nil && c.UserID != userID {
		return c, ErrNotOwned
	}
	return c, err
}

// lockCards reads all of the player's cards and holds them until tx ends. Lock
// the player first: that also stops new cards from arriving.
func (s *Store) lockCards(ctx context.Context, tx pgx.Tx, userID uuid.UUID) ([]CardRow, error) {
	rows, err := tx.Query(ctx, cardSelect+` WHERE c.user_id=$1 ORDER BY c.id FOR UPDATE OF c`, userID)
	if err != nil {
		return nil, err
	}
	return s.scanCards(rows)
}

// Train locks the player, the target and the sacrifice cards, applies plan, and
// commits the XP update, the charge, the deletions and the log together, so a
// failure never leaves XP granted without its cost (or the reverse).
func (s *Store) Train(ctx context.Context, userID, targetID uuid.UUID, sacIDs []uuid.UUID, plan TrainPlan) (int, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	balance, err := lockUser(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	target, err := s.lockCard(ctx, tx, userID, targetID)
	if err != nil {
		return 0, err
	}
	if sacIDs == nil {
		sacIDs = []uuid.UUID{} // the log's list can't be null
	}
	sacs := make([]CardRow, 0, len(sacIDs))
	for _, id := range sacIDs {
		c, err := s.lockCard(ctx, tx, userID, id)
		if err != nil {
			return 0, err
		}
		sacs = append(sacs, c)
	}
	out, err := plan(target, sacs, balance)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE cards SET xp=$2, level=$3, path=$4 WHERE id=$1`, targetID, out.XP, out.Level, out.Path); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET training_xp = training_xp - $2 WHERE id=$1`, userID, out.Spent); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM cards WHERE id = ANY($1)`, sacIDs); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO training_log (user_id, target_card_id, sacrifice_ids, xp_gained, new_level)
		VALUES ($1,$2,$3,$4,$5)`, userID, targetID, sacIDs, out.Gained, out.Level); err != nil {
		return 0, err
	}
	return out.Gained, tx.Commit(ctx)
}

// SetPath saves the training path that choose picks for one of the player's
// cards. The card is locked, so two requests at once can't both use its change.
func (s *Store) SetPath(ctx context.Context, userID, cardID uuid.UUID, choose func(CardRow) (path string, changed bool, err error)) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	c, err := s.lockCard(ctx, tx, userID, cardID)
	if err != nil {
		return err
	}
	path, changed, err := choose(c)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE cards SET path=$2, path_changed=$3 WHERE id=$1`, cardID, path, changed); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
