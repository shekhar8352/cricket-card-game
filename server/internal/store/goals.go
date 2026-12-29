package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
)

// ErrLegendClaimed means the player has chosen their legend for that season.
var ErrLegendClaimed = errors.New("legend already chosen for this season")

// AddGoals records goals a player has done in a season. keys has, for each goal,
// what is counted: the match, or the captain for a goal that counts captains.
// The same key never counts twice, and nothing is added to a finished goal.
// It returns the season's progress afterwards and the goals that moved.
func (s *Store) AddGoals(ctx context.Context, userID uuid.UUID, number int, keys map[string]string) (progress map[string]int, moved []string, err error) {
	if progress, err = seasonGoals(ctx, s.Pool, userID, number); err != nil {
		return nil, nil, err
	}
	var goals, open []string
	for _, g := range season.Goals {
		if key, ok := keys[g.ID]; ok && progress[g.ID] < g.Times {
			goals, open = append(goals, g.ID), append(open, key)
		}
	}
	if len(goals) == 0 {
		return progress, nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		INSERT INTO season_goals (user_id, season, goal, key)
		SELECT $1, $2, * FROM unnest($3::text[], $4::text[])
		ON CONFLICT DO NOTHING RETURNING goal`, userID, number, goals, open)
	if err != nil {
		return nil, nil, err
	}
	if moved, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, nil, err
	}
	progress, err = seasonGoals(ctx, s.Pool, userID, number)
	return progress, moved, err
}

// seasonGoals is how often a player has done each goal of one season.
func seasonGoals(ctx context.Context, q querier, userID uuid.UUID, number int) (map[string]int, error) {
	rows, err := q.Query(ctx, `SELECT goal, count(*) FROM season_goals WHERE user_id=$1 AND season=$2 GROUP BY goal`, userID, number)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	var goal string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&goal, &n}, func() error {
		out[goal] = n
		return nil
	})
	return out, err
}

// GoalProgress is how often a player has done each goal, by season.
func (s *Store) GoalProgress(ctx context.Context, userID uuid.UUID) (map[int]map[string]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT season, goal, count(*) FROM season_goals WHERE user_id=$1 GROUP BY season, goal`, userID)
	if err != nil {
		return nil, err
	}
	out := map[int]map[string]int{}
	var number, n int
	var goal string
	_, err = pgx.ForEachRow(rows, []any{&number, &goal, &n}, func() error {
		if out[number] == nil {
			out[number] = map[string]int{}
		}
		out[number][goal] = n
		return nil
	})
	return out, err
}

// LegendsClaimed is the retired legend a player chose for each season.
func (s *Store) LegendsClaimed(ctx context.Context, userID uuid.UUID) (map[int]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT season, player_id FROM season_legends WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	var number int
	var playerID string
	_, err = pgx.ForEachRow(rows, []any{&number, &playerID}, func() error {
		out[number] = playerID
		return nil
	})
	return out, err
}

// ClaimLegend gives a player the retired legend they earned in a season, as a
// level 1 card. check decides, with the player locked, from their goals in that
// season and the last season they chose their cards for. Nothing else in the game
// makes a card of a retired legend.
func (s *Store) ClaimLegend(ctx context.Context, userID uuid.UUID, number int, playerID string,
	check func(progress map[string]int, lastChosen int) error) (CardRow, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return CardRow{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := lockUser(ctx, tx, userID); err != nil {
		return CardRow{}, err
	}
	var claimed bool
	var last int
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM season_legends WHERE user_id=$1 AND season=$2),
		(SELECT coalesce(max(season), 0) FROM user_seasons WHERE user_id=$1)`, userID, number).Scan(&claimed, &last); err != nil {
		return CardRow{}, err
	}
	if claimed {
		return CardRow{}, ErrLegendClaimed
	}
	progress, err := seasonGoals(ctx, tx, userID, number)
	if err != nil {
		return CardRow{}, err
	}
	if err := check(progress, last); err != nil {
		return CardRow{}, err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO cards (user_id, player_id, rarity, level) VALUES ($1,$2,$3,1) RETURNING id`,
		userID, playerID, engine.RarityLegend).Scan(&id); err != nil {
		return CardRow{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO season_legends (user_id, season, player_id, card_id) VALUES ($1,$2,$3,$4)`,
		userID, number, playerID, id); err != nil {
		return CardRow{}, err
	}
	card, err := s.scanCard(tx.QueryRow(ctx, cardSelect+` WHERE c.id=$1`, id))
	if err != nil {
		return CardRow{}, err
	}
	return card, tx.Commit(ctx)
}
