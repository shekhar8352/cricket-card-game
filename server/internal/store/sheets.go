package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
)

// SheetRow is one player's ranked match as the Stats page counts it.
type SheetRow struct {
	UserID, MatchID uuid.UUID
	PlayedAt        time.Time // when the match was made
	VsBot, BatFirst bool
	Pitch           string // "" for the oldest matches
	Outcome         string // "W", "L" or "T"
	Data            []byte // stats.Sheet
}

// SaveSheet records a match for a player, in place of what was there.
func (s *Store) SaveSheet(ctx context.Context, r SheetRow) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO match_sheets (user_id, match_id, version, played_at, vs_bot, pitch, bat_first, outcome, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (user_id, match_id) DO UPDATE SET version = EXCLUDED.version, played_at = EXCLUDED.played_at,
			vs_bot = EXCLUDED.vs_bot, pitch = EXCLUDED.pitch, bat_first = EXCLUDED.bat_first,
			outcome = EXCLUDED.outcome, data = EXCLUDED.data
	`, r.UserID, r.MatchID, stats.SheetVersion, r.PlayedAt, r.VsBot, r.Pitch, r.BatFirst, r.Outcome, r.Data)
	return err
}

// MatchKey is a match's place in the order they were made. The zero key comes
// after the newest.
type MatchKey struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// MatchesWithoutSheet returns finished ranked matches made before one, newest
// first, that lack an up-to-date sheet for one of their players.
func (s *Store) MatchesWithoutSheet(ctx context.Context, before MatchKey, limit int) ([]MatchKey, error) {
	var at *time.Time
	if !before.CreatedAt.IsZero() {
		at = &before.CreatedAt
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT m.created_at, m.id FROM matches m
		WHERE m.status = 'COMPLETE' AND m.mode = 'ranked' AND m.result IS NOT NULL
			AND ($1::timestamptz IS NULL OR (m.created_at, m.id) < ($1, $2::uuid))
			AND (NOT EXISTS (SELECT 1 FROM match_sheets x WHERE x.user_id = m.home_user_id AND x.match_id = m.id AND x.version = $3)
				OR NOT m.is_bot AND m.away_user_id IS NOT NULL
				AND NOT EXISTS (SELECT 1 FROM match_sheets x WHERE x.user_id = m.away_user_id AND x.match_id = m.id AND x.version = $3))
		ORDER BY m.created_at DESC, m.id DESC LIMIT $4
	`, at, before.ID, stats.SheetVersion, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (k MatchKey, err error) {
		err = row.Scan(&k.CreatedAt, &k.ID)
		return k, err
	})
}

// SheetFilter picks a player's matches. The zero filter means all of them.
type SheetFilter struct {
	From, To        time.Time // made from From up to but not at To; zero means no limit
	VsBot, BatFirst *bool
	Pitch           string
}

// Sheets returns a player's sheets that fit the filter, oldest match first. oldest
// is the oldest version to read.
func (s *Store) Sheets(ctx context.Context, userID uuid.UUID, f SheetFilter, oldest int) ([]SheetRow, error) {
	limit := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		return &t
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT user_id, match_id, played_at, vs_bot, bat_first, pitch, outcome, data FROM match_sheets
		WHERE user_id = $1 AND version BETWEEN $2 AND $8
			AND ($3::timestamptz IS NULL OR played_at >= $3)
			AND ($4::timestamptz IS NULL OR played_at < $4)
			AND ($5::boolean IS NULL OR vs_bot = $5)
			AND ($6::boolean IS NULL OR bat_first = $6)
			AND ($7 = '' OR pitch = $7)
		ORDER BY played_at, match_id
	`, userID, oldest, limit(f.From), limit(f.To), f.VsBot, f.BatFirst, f.Pitch, stats.SheetVersion)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r SheetRow, err error) {
		err = row.Scan(&r.UserID, &r.MatchID, &r.PlayedAt, &r.VsBot, &r.BatFirst, &r.Pitch, &r.Outcome, &r.Data)
		return r, err
	})
}

// SheetCount is how many of a player's finished ranked matches have a sheet of
// version oldest or later, and how many there are.
func (s *Store) SheetCount(ctx context.Context, userID uuid.UUID, oldest int) (counted, played int, err error) {
	err = s.Pool.QueryRow(ctx, `
		SELECT count(x.match_id), count(*) FROM matches m
		LEFT JOIN match_sheets x ON x.user_id = $1 AND x.match_id = m.id AND x.version BETWEEN $2 AND $3
		WHERE m.status = 'COMPLETE' AND m.mode = 'ranked' AND m.result IS NOT NULL
			AND (m.home_user_id = $1 OR m.away_user_id = $1 AND NOT m.is_bot)
	`, userID, oldest, stats.SheetVersion).Scan(&counted, &played)
	return counted, played, err
}

// PlayerNames returns the name, country and role of cricketers by id, also of
// those who have left the catalogue.
func (s *Store) PlayerNames(ctx context.Context, ids []string) (map[string]engine.Card, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, name, country, role FROM players WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]engine.Card{}
	for rows.Next() {
		var c engine.Card
		if err := rows.Scan(&c.PlayerID, &c.Name, &c.Country, &c.Role); err != nil {
			return nil, err
		}
		out[c.PlayerID] = c
	}
	return out, rows.Err()
}
