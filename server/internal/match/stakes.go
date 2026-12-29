package match

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// deal is what decides how many trophies a match moves for one player. The
// match page and the settling both go by it, so what is shown is what is paid.
type deal struct {
	season   int // the season the match was made in, 0 for none
	madeAt   time.Time
	bot      bool
	mine     int
	opponent int
	streak   int // the player's wins in a row before it
}

// payout is what a result does to a player's trophies.
type payout struct {
	total     int
	streak    int // the part that is a streak bonus
	placement int // which placement match this was, 0 for none
}

func (s *Service) dealOf(m store.MatchRow, mine, opponent, streak int) deal {
	now, _ := s.Store.Season.At(m.CreatedAt)
	return deal{season: now.Number, madeAt: m.CreatedAt, bot: m.IsBot, mine: mine, opponent: opponent, streak: streak}
}

// placement is the number of the placement match this is, 0 for none.
func (d deal) placement(reset *store.SeasonRow) int {
	if d.season == 0 || !d.bot || reset == nil || reset.Season != d.season || reset.Placed >= len(trophy.PlacementSteps) {
		return 0
	}
	return reset.Placed + 1
}

// pays is the outcome of a win or a loss for the player as they are now.
func (d deal) pays(now store.TrophyState, won bool) payout {
	if now.Reset != nil && now.Reset.ChosenAt.After(d.madeAt) {
		return payout{total: now.Trophies} // made for the total they had before their reset
	}
	if n := d.placement(now.Reset); n > 0 {
		return payout{total: trophy.Place(now.Trophies, now.Reset.Start, n-1, won), placement: n}
	}
	change, bonus := trophy.Delta(d.mine, d.opponent, won), 0
	if d.season > 0 {
		change = trophy.SeasonDelta(d.mine, d.opponent, won)
	}
	if won && d.season > 0 {
		bonus = trophy.SeasonStreakBonus(d.streak+1, d.mine)
	} else if won {
		bonus = trophy.StreakBonus(d.streak + 1)
	}
	return payout{total: trophy.Apply(now.Trophies, change+bonus), streak: bonus}
}

// Stakes is what a player's trophies do after a match. All zero means that it
// moves none, because it was made before their season's reset.
type Stakes struct {
	Win       int `json:"win"`       // Streak included
	Loss      int `json:"loss"`      // zero or less
	Streak    int `json:"streak"`    // extra for a win in a row
	Placement int `json:"placement"` // 1 to 5, or 0 for an ordinary match
}

// StakesFor is what a match is worth to one of its players. It is nil if no
// trophies are at stake, if there is no opponent yet, once the match is being
// settled, and outside a season.
func (s *Service) StakesFor(ctx context.Context, m store.MatchRow, u store.User) (*Stakes, error) {
	side := SideOf(m, u.ID)
	if m.Mode != ModeRanked || side == "" || m.Status == StatusSimulating || m.Status == StatusComplete || !m.IsBot && m.AwayUserID == nil {
		return nil, nil
	}
	if _, on := s.Store.Season.At(m.CreatedAt); !on {
		return nil, nil
	}
	opponent := 0
	if m.IsBot {
		opponent = botTrophies(m)
	} else {
		id := m.HomeUserID
		if side == "home" {
			id = *m.AwayUserID
		}
		o, err := s.Store.UserByID(ctx, id)
		if err != nil {
			return nil, err
		}
		opponent = o.Trophies
	}
	streak, err := s.Store.WinStreak(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	reset, err := s.Store.LastReset(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	d, now := s.dealOf(m, u.Trophies, opponent, streak), store.TrophyState{Trophies: u.Trophies, Reset: reset}
	win, loss := d.pays(now, true), d.pays(now, false)
	return &Stakes{Win: win.total - u.Trophies, Loss: loss.total - u.Trophies, Streak: win.streak, Placement: win.placement}, nil
}

func botTrophies(m store.MatchRow) int {
	var p bot.Profile
	_ = json.Unmarshal(m.BotProfile, &p)
	return p.Trophies
}

func resolveArena(arena string, trophies int) string { return trophy.Resolve(arena, trophies).Name }
