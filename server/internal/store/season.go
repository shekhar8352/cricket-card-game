package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// ErrAlreadyChosen means the player's reset for that season is done.
var ErrAlreadyChosen = errors.New("already chosen for this season")

// OwesSeason reports whether a player still has to choose their cards for the
// season being played. last is the last season they chose for. Accounts made
// during the season start with what it allows, so they don't have to.
func OwesSeason(now season.Season, createdAt time.Time, last int) bool {
	return now.Number > last && createdAt.Before(now.Start)
}

// LastSeason is the last season the player chose their cards for, 0 for none.
func (s *Store) LastSeason(ctx context.Context, userID uuid.UUID) (n int, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT coalesce(max(season), 0) FROM user_seasons WHERE user_id=$1`, userID).Scan(&n)
	return n, err
}

// ResetPlan says what happens to each card a player owns: every one of them must
// be in exactly one of the lists.
type ResetPlan struct {
	Lost    []uuid.UUID // deleted
	Reset   []uuid.UUID // back to level 1, with no path
	Trained []uuid.UUID // as they are, with a new change of path
	After   Balance
	Auto    bool
}

// Balance is what a reset changes for a player besides their cards.
type Balance struct {
	TrainingXP int
	Trophies   int
}

// SeasonRow is the record of a player's reset for a season.
type SeasonRow struct {
	Season   int
	Before   int // trophies just before the reset
	Start    int // trophies it left the player with
	Placed   int // placement matches finished
	ChosenAt time.Time
}

const seasonRowCols = `season, trophies_before, trophies_start, placed, chosen_at`

func scanSeasonRow(row pgx.CollectableRow) (r SeasonRow, err error) {
	err = row.Scan(&r.Season, &r.Before, &r.Start, &r.Placed, &r.ChosenAt)
	return r, err
}

// SeasonRow is nil if the player has had no reset for that season.
func (s *Store) SeasonRow(ctx context.Context, userID uuid.UUID, number int) (*SeasonRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+seasonRowCols+` FROM user_seasons WHERE user_id=$1 AND season=$2`, userID, number)
	return oneSeasonRow(rows, err)
}

// LastReset is the record of the player's latest reset, nil for none.
func (s *Store) LastReset(ctx context.Context, userID uuid.UUID) (*SeasonRow, error) {
	return lastReset(ctx, s.Pool, userID)
}

func lastReset(ctx context.Context, q querier, userID uuid.UUID) (*SeasonRow, error) {
	rows, err := q.Query(ctx, `SELECT `+seasonRowCols+` FROM user_seasons WHERE user_id=$1 ORDER BY season DESC LIMIT 1`, userID)
	return oneSeasonRow(rows, err)
}

// oneSeasonRow is nil if there is no row.
func oneSeasonRow(rows pgx.Rows, err error) (*SeasonRow, error) {
	if err != nil {
		return nil, err
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanSeasonRow)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

// SeasonRows is every reset a player has had, oldest first.
func (s *Store) SeasonRows(ctx context.Context, userID uuid.UUID) ([]SeasonRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+seasonRowCols+` FROM user_seasons WHERE user_id=$1 ORDER BY season`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanSeasonRow)
}

// EverReset is the players who have had a reset in any season.
func (s *Store) EverReset(ctx context.Context) (map[uuid.UUID]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT user_id FROM user_seasons`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

// ResetForSeason starts a season for one player, in one transaction and only
// once. plan decides from the cards, training XP and trophies the player has at
// that moment, with the player locked. If anything fails, nothing has changed.
func (s *Store) ResetForSeason(ctx context.Context, userID uuid.UUID, number int, plan func(owned []CardRow, now Balance) (ResetPlan, error)) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var now Balance
	if now.TrainingXP, err = lockUser(ctx, tx, userID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT trophies FROM users WHERE id=$1`, userID).Scan(&now.Trophies); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO user_seasons (user_id, season) VALUES ($1,$2) ON CONFLICT DO NOTHING`, userID, number)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAlreadyChosen
	}
	owned, err := s.lockCards(ctx, tx, userID)
	if err != nil {
		return err
	}
	p, err := plan(owned, now)
	if err != nil {
		return err
	}
	if n := len(p.Lost) + len(p.Reset) + len(p.Trained); n != len(owned) {
		return fmt.Errorf("season reset: the plan has %d cards, the player %d", n, len(owned))
	}

	// Each step must touch exactly the cards it names.
	for _, l := range []struct {
		fate string
		ids  []uuid.UUID
		sql  string
		args []any
	}{
		{"lost", p.Lost, `DELETE FROM cards WHERE user_id=$1 AND id = ANY($2)`, nil},
		{"reset", p.Reset, `UPDATE cards SET level=1, xp=0, path='', path_changed=false WHERE user_id=$1 AND id = ANY($2)`, nil},
		{"trained", p.Trained, `UPDATE cards SET path_changed=false, kept_season=$3 WHERE user_id=$1 AND id = ANY($2)`, []any{number}},
	} {
		if len(l.ids) == 0 {
			continue
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO season_cards (user_id, season, card_id, fate, player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at)
			SELECT user_id, $3, id, $4, player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at
			FROM cards WHERE user_id=$1 AND id = ANY($2)`, userID, l.ids, number, l.fate)
		if err != nil {
			return err
		}
		if n := int(tag.RowsAffected()); n != len(l.ids) {
			return fmt.Errorf("season reset: %d of %d %s cards recorded", n, len(l.ids), l.fate)
		}
		if tag, err = tx.Exec(ctx, l.sql, append([]any{userID, l.ids}, l.args...)...); err != nil {
			return err
		}
		if n := int(tag.RowsAffected()); n != len(l.ids) {
			return fmt.Errorf("season reset: %d of %d cards %s", n, len(l.ids), l.fate)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET training_xp=$2, trophies=$3, arena=$4 WHERE id=$1`,
		userID, p.After.TrainingXP, p.After.Trophies, trophy.ArenaFor(p.After.Trophies).Name); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_seasons SET auto=$3, credit=$4, xp_dropped=$5, trophies_before=$6, trophies_start=$7
		WHERE user_id=$1 AND season=$2`, userID, number, p.Auto, p.After.TrainingXP, now.TrainingXP, now.Trophies, p.After.Trophies); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM season_cards WHERE user_id=$1 AND season<$2`, userID, number); err != nil {
		return err
	}
	// Bot matches nobody has started were made for the cards of last season, and
	// a search for an opponent for its trophies.
	if _, err := tx.Exec(ctx, `UPDATE matches SET status='CANCELLED'
		WHERE home_user_id=$1 AND (is_bot AND status='LINEUP_PENDING' OR status='MATCHING')`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GiveCards gives the player a level 1 Bronze card of each cricketer that pick
// names. pick sees the cards they have with the player locked, so two calls at
// once can't both fill the same place.
func (s *Store) GiveCards(ctx context.Context, userID uuid.UUID, pick func(owned []CardRow) (playerIDs []string, err error)) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	owned, err := s.lockCards(ctx, tx, userID)
	if err != nil {
		return err
	}
	ids, err := pick(owned)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO cards (user_id, player_id, rarity, level) VALUES ($1,$2,$3,1)`, userID, id, engine.RarityBronze); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
