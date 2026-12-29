package match

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// GoalStep is how far a player is with a goal: Now of the Of times it asks for.
type GoalStep struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Now  int    `json:"now"`
	Of   int    `json:"of"`
}

func stepOf(g season.Goal, progress map[string]int) GoalStep {
	return GoalStep{ID: g.ID, Text: g.Text, Now: min(progress[g.ID], g.Times), Of: g.Times}
}

// GoalCount is a player's goals in the season being played.
type GoalCount struct {
	Done  int `json:"done"`
	Need  int `json:"need"` // for a retired legend
	Total int `json:"total"`
}

// GoalWeek is the goals that open in one week.
type GoalWeek struct {
	Week    int        `json:"week"`
	OpensAt time.Time  `json:"opensAt"`
	Goals   []GoalStep `json:"goals"` // null until the week starts
}

// LegendClaim is a legend a player has earned and not chosen yet.
type LegendClaim struct {
	Season  int           `json:"season"`
	Legends []engine.Card `json:"legends"`
	Owned   []string      `json:"owned"` // the ones among them they have a card of
}

// countGoals saves the season goals that a won match moves and returns them. A
// match counts for the season and week it was made in, whenever it ends.
func (s *Service) countGoals(ctx context.Context, m store.MatchRow, res engine.MatchResult, side string, u store.User, team engine.Lineup, reads int) ([]GoalStep, error) {
	made, on := s.Store.Season.At(m.CreatedAt)
	if !on {
		return nil, nil
	}
	met := season.Met(res, side, team, reads)
	keys := map[string]string{}
	for _, g := range season.Goals {
		if g.Week > made.Week || !slices.Contains(met, g.ID) {
			continue
		}
		keys[g.ID] = m.ID.String()
		if g.ByCaptain {
			if c := engine.CaptainOf(team); c != nil {
				keys[g.ID] = c.PlayerID
			} else {
				delete(keys, g.ID)
			}
		}
	}
	progress, moved, err := s.Store.AddGoals(ctx, u.ID, made.Number, keys)
	if err != nil {
		return nil, err
	}
	var out []GoalStep
	for _, g := range season.Goals {
		if slices.Contains(moved, g.ID) {
			out = append(out, stepOf(g, progress))
		}
	}
	return out, nil
}

// goalWeeks is every week of a season with the player's goals in it. The ones to
// come have only their date.
func goalWeeks(now season.Season, progress map[string]int) []GoalWeek {
	out := make([]GoalWeek, season.Weeks)
	for i := range out {
		out[i] = GoalWeek{Week: i + 1, OpensAt: now.Opens(i + 1)}
	}
	for _, g := range season.Goals {
		if g.Week <= now.Week {
			w := &out[g.Week-1]
			w.Goals = append(w.Goals, stepOf(g, progress))
		}
	}
	return out
}

// legendsToClaim is the ended seasons in which a player earned a legend they
// haven't chosen yet, oldest first.
func (s *Service) legendsToClaim(ctx context.Context, userID uuid.UUID, now season.Season, progress map[int]map[string]int) ([]int, error) {
	out := []int{}
	for number, p := range progress {
		if number < now.Number && season.Finished(p) >= season.GoalsNeeded {
			out = append(out, number)
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	claimed, err := s.Store.LegendsClaimed(ctx, userID)
	if err != nil {
		return nil, err
	}
	out = slices.DeleteFunc(out, func(n int) bool { return claimed[n] != "" })
	slices.Sort(out)
	return out, nil
}

// claimDetails is what a player can choose from in each of these seasons.
func (s *Service) claimDetails(ctx context.Context, userID uuid.UUID, seasons []int) ([]LegendClaim, error) {
	out := []LegendClaim{}
	if len(seasons) == 0 {
		return out, nil
	}
	rows, err := s.Store.CardsForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, n := range seasons {
		c := LegendClaim{Season: n, Legends: seedcatalog.LegendsOf(n), Owned: []string{}}
		for _, l := range c.Legends {
			if slices.ContainsFunc(rows, func(r store.CardRow) bool { return r.PlayerID == l.PlayerID }) {
				c.Owned = append(c.Owned, l.PlayerID)
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// ClaimLegend gives a player the retired legend they choose for finishing enough
// goals in a season that has ended. They must have chosen their 14 for the season
// being played first, so that the new card can't be cut straight away.
func (s *Service) ClaimLegend(ctx context.Context, user store.User, number int, playerID string) (store.CardRow, error) {
	now, on := s.Store.Season.At(time.Now())
	switch {
	case !on:
		return store.CardRow{}, stale("No season has started yet")
	case number < 1:
		return store.CardRow{}, refuse("There is no Season %d", number)
	case number >= now.Number:
		return store.CardRow{}, refuse("Season %d hasn't ended yet", number)
	case !slices.ContainsFunc(seedcatalog.LegendsOf(number), func(c engine.Card) bool { return c.PlayerID == playerID }):
		return store.CardRow{}, refuse("That cricketer isn't one of Season %d's legends", number)
	}
	card, err := s.Store.ClaimLegend(ctx, user.ID, number, playerID, func(progress map[string]int, lastChosen int) error {
		if n := season.Finished(progress); n < season.GoalsNeeded {
			return refuse("You finished %d goals in Season %d. A legend needs %d", n, number, season.GoalsNeeded)
		}
		if store.OwesSeason(now, user.CreatedAt, lastChosen) {
			return stale("Choose your 14 for Season %d first", now.Number)
		}
		return nil
	})
	if errors.Is(err, store.ErrLegendClaimed) {
		return store.CardRow{}, stale("You have already chosen your legend for Season %d", number)
	}
	return card, err
}
