package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
)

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
