package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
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
	Credit  int         // the player's training XP afterwards
	Auto    bool
}

// ResetForSeason starts a season for one player, in one transaction and only
// once. plan decides from the cards and training XP the player has at that
// moment, with the player locked. If anything fails, nothing has changed.
func (s *Store) ResetForSeason(ctx context.Context, userID uuid.UUID, number int, plan func(owned []CardRow, trainingXP int) (ResetPlan, error)) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	trainingXP, err := lockUser(ctx, tx, userID)
	if err != nil {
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
	p, err := plan(owned, trainingXP)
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
	if _, err := tx.Exec(ctx, `UPDATE users SET training_xp=$2 WHERE id=$1`, userID, p.Credit); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_seasons SET auto=$3, credit=$4, xp_dropped=$5 WHERE user_id=$1 AND season=$2`,
		userID, number, p.Auto, p.Credit, trainingXP); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM season_cards WHERE user_id=$1 AND season<$2`, userID, number); err != nil {
		return err
	}
	// Bot matches nobody has started were made for the cards of last season.
	if _, err := tx.Exec(ctx, `UPDATE matches SET status='CANCELLED' WHERE home_user_id=$1 AND is_bot AND status='LINEUP_PENDING'`, userID); err != nil {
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
