package match

import (
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// Matches played on calls (flow 2) wait for each call for the time the
// balls before it take to play out, plus a grace. A bot match hurries the
// player only over a review: at any other call, only when they leave it
// idle does their captain take over.
const (
	OverCallGrace   = 15 * time.Second
	NextBatterGrace = 8 * time.Second
	ReviewGrace     = 8 * time.Second // in every match, bot matches too
	BotIdle         = 10 * time.Minute
)

// AppealSeconds is how long the appeal and the umpire's decision take to
// play out before a review's time starts: as long as a wicket.
const AppealSeconds = 5.0

// UsesCalls reports whether a match is played on calls, over by over.
func UsesCalls(m store.MatchRow) bool { return m.FlowVersion >= 2 }

// PlaybackSeconds is how long balls take to play out at normal speed, at
// the upper end of each ball's time (spec 9): a wicket, a chance or any
// ball of an innings' last over 5 s, a four or six 3 s, anything else 2 s.
func PlaybackSeconds(balls []engine.BallEvent) float64 {
	total := 0.0
	for _, b := range balls {
		switch {
		case b.Dismissal != nil || b.Chance != nil || b.Over >= engine.OversPerInnings-1:
			total += 5
		case b.Outcome == engine.OutcomeFour || b.Outcome == engine.OutcomeSix:
			total += 3
		default:
			total += 2
		}
	}
	return total
}

// CallDeadline is when the open call p is due, after played (the balls
// just played) have played out: nil when nothing is open.
func CallDeadline(m store.MatchRow, p *Pending, played []engine.BallEvent, now time.Time) *time.Time {
	if p == nil {
		return nil
	}
	if m.IsBot && p.Kind != engine.DecisionReview {
		d := now.Add(BotIdle)
		return &d
	}
	playback, grace := PlaybackSeconds(played), OverCallGrace
	switch p.Kind {
	case engine.DecisionNextBatter:
		grace = NextBatterGrace
	case engine.DecisionReview: // the ball under review isn't in played yet
		playback, grace = playback+AppealSeconds, ReviewGrace
	}
	d := now.Add(time.Duration(playback*float64(time.Second)) + grace)
	return &d
}

// pauseDeadline is when the innings break or Super Over pick started at
// start is due: the grace in a player-vs-player match, BotIdle against a bot.
func pauseDeadline(m store.MatchRow, start time.Time, grace time.Duration) *time.Time {
	if m.IsBot {
		grace = BotIdle
	}
	d := start.Add(grace)
	return &d
}
