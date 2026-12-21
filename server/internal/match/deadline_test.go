package match

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

func TestLineupDeadline(t *testing.T) {
	me, them := uuid.New(), uuid.New()
	locked := time.Now().Add(-time.Minute)
	pvp := store.MatchRow{Status: StatusLineup, HomeUserID: me, AwayUserID: &them}
	lu := func(id uuid.UUID, at *time.Time) store.LineupRow {
		return store.LineupRow{UserID: id.String(), LockedAt: at}
	}

	// The reported bug: a bot match must never auto-lock the player.
	bot := store.MatchRow{Status: StatusLineup, HomeUserID: me, IsBot: true}
	if d := LineupDeadline(bot, []store.LineupRow{lu(uuid.New(), &locked)}, me); d != nil {
		t.Fatal("bot matches must have no lineup deadline")
	}
	if d := LineupDeadline(pvp, nil, me); d != nil {
		t.Fatal("no deadline while the opponent hasn't locked in")
	}
	if d := LineupDeadline(pvp, []store.LineupRow{lu(them, nil)}, me); d != nil {
		t.Fatal("no deadline while the opponent is still choosing")
	}
	d := LineupDeadline(pvp, []store.LineupRow{lu(them, &locked)}, me)
	if d == nil || !d.Equal(locked.Add(LineupGrace)) {
		t.Fatalf("deadline should be opponent lock + grace, got %v", d)
	}
	if d := LineupDeadline(pvp, []store.LineupRow{lu(them, &locked), lu(me, &locked)}, me); d != nil {
		t.Fatal("no deadline once I have locked in")
	}
	if d := LineupDeadline(pvp, []store.LineupRow{lu(them, &locked)}, them); d != nil {
		t.Fatal("the side that locked has no deadline")
	}
	done := pvp
	done.Status = StatusComplete
	if d := LineupDeadline(done, []store.LineupRow{lu(them, &locked)}, me); d != nil {
		t.Fatal("no deadline after the lineup phase")
	}
}

func TestPlaybackSeconds(t *testing.T) {
	dot := engine.BallEvent{Over: 0, Outcome: engine.OutcomeDot, Legal: true}
	six := engine.BallEvent{Over: 1, Outcome: engine.OutcomeSix, Runs: 6, Legal: true}
	wicket := engine.BallEvent{Over: 2, Outcome: engine.OutcomeWicket, Legal: true, Dismissal: &engine.Dismissal{}}
	chance := engine.BallEvent{Over: 1, Outcome: engine.OutcomeDot, Legal: true, Chance: &engine.Chance{}}
	lastDot := engine.BallEvent{Over: engine.OversPerInnings - 1, Outcome: engine.OutcomeDot, Legal: true}
	reviewed, accepted := dot, dot
	reviewed.Review = &engine.ReviewRecord{Kind: engine.DismissLBW, OnFieldOut: true, Reviewed: true, Overturned: true}
	accepted.Review = &engine.ReviewRecord{Kind: engine.DismissLBW}
	for _, c := range []struct {
		name  string
		balls []engine.BallEvent
		want  float64
	}{
		{"nothing", nil, 0},
		{"a dot", []engine.BallEvent{dot}, 2.0},
		{"a six", []engine.BallEvent{six}, 3.0},
		{"a wicket", []engine.BallEvent{wicket}, 5.0},
		{"a dropped chance", []engine.BallEvent{chance}, 5.0},
		{"a dot in the last over", []engine.BallEvent{lastDot}, 5.0},
		{"an over", []engine.BallEvent{dot, dot, six, wicket, dot, dot}, 2 + 2 + 3 + 5 + 2 + 2},
		{"a dot after a review", []engine.BallEvent{reviewed}, 5.0},
		{"a dot after an accepted close call", []engine.BallEvent{accepted}, 2.0},
	} {
		if got := PlaybackSeconds(c.balls); got != c.want {
			t.Errorf("%s: %v seconds, want %v", c.name, got, c.want)
		}
	}
}

func TestCallDeadline(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	them := uuid.New()
	pvp := store.MatchRow{HomeUserID: uuid.New(), AwayUserID: &them, FlowVersion: 2}
	bot := store.MatchRow{HomeUserID: uuid.New(), IsBot: true, FlowVersion: 2}
	over := &Pending{Kind: engine.DecisionOver, Sides: []string{"home"}}
	next := &Pending{Kind: engine.DecisionNextBatter, Sides: []string{"home"}}
	played := []engine.BallEvent{{Outcome: engine.OutcomeDot, Legal: true}, {Outcome: engine.OutcomeFour, Runs: 4, Legal: true}}

	if d := CallDeadline(bot, over, played, now); d == nil || !d.Equal(now.Add(BotIdle)) {
		t.Fatalf("bot match: %v, want now + 10m", d)
	}
	if BotIdle != 10*time.Minute || OverCallGrace != 15*time.Second || NextBatterGrace != 8*time.Second {
		t.Fatalf("graces %v / %v / %v", BotIdle, OverCallGrace, NextBatterGrace)
	}
	if d := CallDeadline(pvp, over, played, now); d == nil || !d.Equal(now.Add(5*time.Second+OverCallGrace)) {
		t.Fatalf("PvP over call: %v, want now + 5s playback + 15s", d)
	}
	if d := CallDeadline(pvp, next, played, now); d == nil || !d.Equal(now.Add(5*time.Second+NextBatterGrace)) {
		t.Fatalf("PvP next batter: %v, want now + 5s playback + 8s", d)
	}
	// A review has 8 seconds in every match, once the balls and the appeal
	// have played; a bot match's other calls still wait 10 minutes.
	review := &Pending{Kind: engine.DecisionReview, Sides: []string{"home"}}
	if ReviewGrace != 8*time.Second || AppealSeconds != 5 {
		t.Fatalf("review grace %v after a %vs appeal", ReviewGrace, AppealSeconds)
	}
	for name, m := range map[string]store.MatchRow{"PvP": pvp, "bot": bot} {
		if d := CallDeadline(m, review, played, now); d == nil || !d.Equal(now.Add(18*time.Second)) {
			t.Fatalf("%s review: %v, want now + 5s playback + 5s appeal + 8s", name, d)
		}
		if d := CallDeadline(m, review, nil, now); d == nil || !d.Equal(now.Add(13*time.Second)) {
			t.Fatalf("%s review on an over's first ball: %v, want now + 13s", name, d)
		}
	}
	if d := CallDeadline(pvp, nil, played, now); d != nil {
		t.Fatalf("no pending call: %v, want nil", d)
	}
}

func TestUsesCalls(t *testing.T) {
	if UsesCalls(store.MatchRow{FlowVersion: 1}) {
		t.Fatal("flow 1 uses calls")
	}
	if !UsesCalls(store.MatchRow{FlowVersion: 2}) {
		t.Fatal("flow 2 doesn't use calls")
	}
}

// A decision only one player made can come before the other has seen the
// balls so far, so in a player-vs-player match the next clock waits for them.
func TestPlaysFrom(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	soon, past := now.Add(9*time.Second), now.Add(-time.Second)
	pvp := store.MatchRow{HomeUserID: uuid.New(), FlowVersion: 2}
	bot := store.MatchRow{HomeUserID: uuid.New(), IsBot: true, FlowVersion: 2}
	step := func(k engine.DecisionKind) Step { return Step{Calls: []CallRecord{{Kind: k}}} }
	for _, c := range []struct {
		name  string
		m     store.MatchRow
		until *time.Time
		step  Step
		want  time.Time
	}{
		{"a quick review answer", pvp, &soon, step(engine.DecisionReview), soon},
		{"a quick batter pick", pvp, &soon, step(engine.DecisionNextBatter), soon},
		{"an over call, made by both", pvp, &soon, step(engine.DecisionOver), now},
		{"balls that have already played", pvp, &past, step(engine.DecisionReview), now},
		{"a bot match", bot, &soon, step(engine.DecisionReview), now},
		{"a match saved before this was kept", pvp, nil, step(engine.DecisionReview), now},
		{"the start of an innings", pvp, &soon, Step{}, now},
	} {
		if got := playsFrom(c.m, &LiveState{PlaysUntil: c.until}, c.step, now); !got.Equal(c.want) {
			t.Errorf("%s: from %v, want %v", c.name, got.Sub(now), c.want.Sub(now))
		}
	}
}

// playsUntil is when everything sent so far has played, the appeal included.
func TestPlaysUntil(t *testing.T) {
	from := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	played := []engine.BallEvent{{Outcome: engine.OutcomeDot, Legal: true}, {Outcome: engine.OutcomeFour, Runs: 4, Legal: true}}
	if got := playsUntil(&Pending{Kind: engine.DecisionOver}, played, from); !got.Equal(from.Add(5 * time.Second)) {
		t.Fatalf("over call: %v, want 5s", got.Sub(from))
	}
	if got := playsUntil(&Pending{Kind: engine.DecisionReview}, played, from); !got.Equal(from.Add(10 * time.Second)) {
		t.Fatalf("review: %v, want 5s of balls + a 5s appeal", got.Sub(from))
	}
}
