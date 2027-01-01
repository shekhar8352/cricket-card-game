package store

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
)

// Standings returns every player's matches that fit the filter added up, with
// the best of them. Matches whose plain numbers aren't filled in yet are left out.
//
// The database only reads the rows. Picking each player's best there takes joins
// or large sorts, and with a filter it misjudges them and can take 40 seconds.
func (s *Store) Standings(ctx context.Context, f SheetFilter) ([]stats.Standing, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT user_id, played_at, bat_first, outcome, runs, balls, wickets, sixes, opp_runs, opp_balls, opp_wickets,
			coalesce(score_player, ''), coalesce(score_runs, 0), coalesce(score_balls, 0),
			coalesce(spell_player, ''), coalesce(spell_wickets, 0), coalesce(spell_runs, 0)
		FROM match_sheets WHERE runs IS NOT NULL AND `+sheetFits, f.args(stats.SheetReadable)...)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]*stats.Standing{}
	var (
		id           uuid.UUID
		at           time.Time
		first        bool
		outcome      string
		m            stats.Marks
		score, spell stats.Best
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &at, &first, &outcome,
		&m.Runs, &m.Balls, &m.Wickets, &m.Sixes, &m.OppRuns, &m.OppBalls, &m.OppWickets,
		&score.PlayerID, &score.Runs, &score.Balls, &spell.PlayerID, &spell.Wickets, &spell.Runs}, func() error {
		m.Score, m.Spell = nil, nil
		if score.PlayerID != "" {
			m.Score = &score
		}
		if spell.PlayerID != "" {
			m.Spell = &spell
		}
		p := byID[id]
		if p == nil {
			p = &stats.Standing{UserID: id}
			byID[id] = p
		}
		p.Add(at, first, outcome, m)
		return nil
	}); err != nil {
		return nil, err
	}

	rows, err = s.Pool.Query(ctx, `SELECT id, username FROM users WHERE id = ANY($1)`, slices.Collect(maps.Keys(byID)))
	if err != nil {
		return nil, err
	}
	out := make([]stats.Standing, 0, len(byID))
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		p := byID[id]
		p.Username = PublicName(name)
		out = append(out, *p)
		return nil
	})
	return out, err
}

// SheetsCounted is how many of everyone's finished ranked matches are fully
// counted, and how many there are.
func (s *Store) SheetsCounted(ctx context.Context) (counted, played int, err error) {
	err = s.Pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE h.runs IS NOT NULL AND (m.is_bot OR m.away_user_id IS NULL OR a.runs IS NOT NULL)), count(*)
		FROM matches m
		LEFT JOIN match_sheets h ON h.user_id = m.home_user_id AND h.match_id = m.id AND h.version = $1
		LEFT JOIN match_sheets a ON a.user_id = m.away_user_id AND a.match_id = m.id AND a.version = $1
		WHERE `+rankedDone, stats.SheetVersion).Scan(&counted, &played)
	return counted, played, err
}
