package match

import (
	"context"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// HistoryPeak replays a player's ranked trophy changes from zero (with the
// floor at 0) and returns the highest count reached and when.
func HistoryPeak(hist []store.TrophyPoint) (peak int, at *time.Time) {
	t := 0
	for i := range hist {
		t = trophy.Apply(t, hist[i].Delta)
		if t > peak {
			peak, at = t, &hist[i].At
		}
	}
	return peak, at
}

// NormalizeRanks brings every player in line with the current arena rules: it
// re-resolves their held arena (new arenas, renamed ones) and raises their
// personal best to the highest count their ranked history reached. That replay
// knows nothing of season resets, so a player who has had one keeps the best
// they have: every start before it looked at their history already. Three
// queries plus one update per changed player; safe to run on every start.
func (s *Service) NormalizeRanks(ctx context.Context) (changed int, err error) {
	users, err := s.Store.EveryUser(ctx)
	if err != nil {
		return 0, err
	}
	history, err := s.Store.AllTrophyHistory(ctx)
	if err != nil {
		return 0, err
	}
	reset, err := s.Store.EverReset(ctx)
	if err != nil {
		return 0, err
	}
	for _, u := range users {
		best, bestAt := u.BestTrophies, u.BestAt
		if peak, at := HistoryPeak(history[u.ID]); peak > best && !reset[u.ID] {
			best, bestAt = peak, at
		}
		if u.Trophies > best {
			best, bestAt = u.Trophies, nil
		}
		arena := trophy.Resolve(u.Arena, u.Trophies).Name
		if arena == u.Arena && best == u.BestTrophies && (u.BestAt != nil || best == 0) {
			continue
		}
		if err := s.Store.SetArenaAndBest(ctx, u.ID, arena, best, bestAt); err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

// HistoryPoint is a player's trophies after a ranked match, or after the reset
// that started a season for them.
type HistoryPoint struct {
	MatchID  string `json:"matchId"` // empty for a reset
	At       string `json:"at"`
	Delta    int    `json:"delta"`
	Trophies int    `json:"trophies"`
	Season   int    `json:"season"` // the season a reset started, 0 for a match
}

// History is a player's trophies over time and the total before its first
// point. Both lists are oldest first, and now is the player's current total.
func History(hist []store.TrophyPoint, seasons []store.SeasonRow, now int) (start int, out []HistoryPoint) {
	out = []HistoryPoint{}
	from := 0
	for i := 0; i <= len(seasons); i++ {
		// The matches up to the next reset, which has the total they ended on.
		end, n := now, len(hist)
		if i < len(seasons) {
			end = seasons[i].Before
			n = 0
			for n < len(hist) && hist[n].At.Before(seasons[i].ChosenAt) {
				n++
			}
		}
		pts, first := replay(hist[:n], from, end)
		if i == 0 {
			start = first
		}
		out, hist = append(out, pts...), hist[n:]
		if i < len(seasons) {
			r := seasons[i]
			out = append(out, HistoryPoint{At: r.ChosenAt.Format(time.RFC3339), Delta: r.Start - r.Before, Trophies: r.Start, Season: r.Season})
			from = r.Start
		}
	}
	return start, out
}

// replay is the totals after each match, from one known total to another. If the
// matches don't add up to it (trophies were set some other way), it works
// backwards, so that the line ends where the player was.
func replay(hist []store.TrophyPoint, from, to int) (out []HistoryPoint, first int) {
	t := from
	for _, h := range hist {
		t = trophy.Apply(t, h.Delta)
		out = append(out, HistoryPoint{MatchID: h.MatchID.String(), At: h.At.Format(time.RFC3339), Delta: h.Delta, Trophies: t})
	}
	if t == to {
		return out, from
	}
	t = to
	for i := len(hist) - 1; i >= 0; i-- {
		out[i].Trophies = t
		t = max(0, t-hist[i].Delta)
	}
	return out, t
}
