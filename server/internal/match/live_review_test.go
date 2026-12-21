package match

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func reviewAnswer(side string, review bool) Answer {
	return Answer{Side: side, Source: "player", Review: &review}
}

// resolveCaptain answers the open decision with every side's captain.
func resolveCaptain(t *testing.T, l *LiveState) Step {
	t.Helper()
	answers := map[string]Answer{}
	for _, side := range l.Pending.Sides {
		answers[side] = captainAnswer(l, side)
	}
	s, err := l.Resolve(l.Pending.Seq, answers)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// atReview drives matches by captain (first innings only) from seed on
// until one waits on a review want accepts.
func atReview(t *testing.T, seed int64, botSide string, want func(l *LiveState, c *engine.ReviewPrompt) bool) (*LiveState, int64) {
	t.Helper()
	for ; seed < 3000; seed++ {
		home, away := testSides(seed)
		l, _, err := NewLive(seed, home, away, botSide)
		if err != nil {
			t.Fatal(err)
		}
		for l.Pending != nil {
			if c := l.CloseCall(); c != nil && want(l, c) {
				return l, seed
			}
			resolveCaptain(t, l)
		}
	}
	t.Fatal("no such review in 3,000 matches")
	return nil, 0
}

func anyReview(*LiveState, *engine.ReviewPrompt) bool { return true }

// A close call waits for the one side that may review it, whichever side
// that is, and never for the bot.
func TestLiveReviewAsksTheRightSide(t *testing.T) {
	t.Parallel()
	asked := map[string]int{}
	for seed := int64(1); seed <= 60; seed++ {
		home, away := testSides(seed)
		playLive(t, seed, home, away, "", captainAnswer, false, func(l *LiveState) {
			c := l.CloseCall()
			if (l.Pending.Kind == engine.DecisionReview) != (c != nil) {
				t.Fatalf("seed %d: %s decision with close call %v", seed, l.Pending.Kind, c)
			}
			if c == nil {
				return
			}
			if !slices.Equal(l.Pending.Sides, []string{c.Side}) {
				t.Fatalf("seed %d: the review waits for %v, want only %s", seed, l.Pending.Sides, c.Side)
			}
			if l.Pending.Over != l.Inn.Over || l.Pending.Ball != l.Inn.Mid.Legal {
				t.Fatalf("seed %d: review at over %d ball %d, innings at %d.%d", seed, l.Pending.Over, l.Pending.Ball, l.Inn.Over, l.Inn.Mid.Legal)
			}
			role := "bowl"
			if c.Side == l.Inn.BatSide {
				role = "bat"
			}
			asked[role]++
		})
	}
	if asked["bat"] == 0 || asked["bowl"] == 0 {
		t.Fatalf("reviews asked %v, want both sides", asked)
	}

	bots := 0
	for seed := int64(1); seed <= 30; seed++ {
		home, away := testSides(seed)
		run := playLive(t, seed, home, away, "away", captainAnswer, false, func(l *LiveState) {
			if c := l.CloseCall(); c != nil && c.Side != "home" {
				t.Fatalf("seed %d: play stopped for the bot's review", seed)
			}
		})
		for _, c := range run.calls {
			if c.Kind != engine.DecisionReview {
				continue
			}
			if c.Review == nil {
				t.Fatalf("seed %d: a review recorded without its answer: %+v", seed, c)
			}
			if c.Side == "away" {
				bots++
				if c.Source != "bot" {
					t.Fatalf("seed %d: the bot's review has source %q", seed, c.Source)
				}
			}
		}
	}
	if bots == 0 {
		t.Fatal("the bot was never offered a review")
	}
}

// CloseCall hands out a copy: changing it leaves the match alone.
func TestLiveCloseCallIsACopy(t *testing.T) {
	l, _ := atReview(t, 1, "", anyReview)
	before := liveJSON(t, l)
	c := l.CloseCall()
	yes := true
	c.Answer, c.Side, c.Ball.Runs = &yes, "nobody", 6
	if liveJSON(t, l) != before {
		t.Fatal("changing the close call changed the match")
	}
}

// Yes sends the call upstairs and no leaves it; either way the ball joins
// the log exactly once and the over plays on.
func TestLiveReviewAnswers(t *testing.T) {
	t.Parallel()
	overturned := 0
	for i, seed := 0, int64(1); i < 12; i, seed = i+1, seed+1 {
		var base *LiveState
		base, seed = atReview(t, seed, "", anyReview)
		for _, review := range []bool{true, false} {
			l := reloadLive(t, base)
			c, side, over := l.CloseCall(), l.Pending.Sides[0], l.Inn.Over
			n := len(l.Balls)
			step, err := l.Resolve(l.Pending.Seq, map[string]Answer{side: reviewAnswer(side, review)})
			if err != nil {
				t.Fatal(err)
			}
			if len(step.Balls) == 0 || len(l.Balls) != n+len(step.Balls) || len(l.HomeWin) != len(l.Balls) {
				t.Fatalf("seed %d: %d balls then %d, %d win chances", seed, n, len(l.Balls), len(l.HomeWin))
			}
			b := step.Balls[0]
			if b.Seq != c.Ball.Seq || b.Over != over || b.Review == nil || b.Review.Reviewed != review || b.Review.By != side {
				t.Fatalf("seed %d: answered %v, first ball %+v review %+v", seed, review, b, b.Review)
			}
			if !review && (b.Review.Overturned || (b.Dismissal != nil) != c.OnFieldOut) {
				t.Fatalf("seed %d: accepting the call changed it", seed)
			}
			if b.Review.Overturned {
				overturned++
			}
			for j := 1; j < len(l.Balls); j++ {
				if l.Balls[j].Seq != l.Balls[j-1].Seq+1 {
					t.Fatalf("seed %d: ball %d follows ball %d", seed, l.Balls[j].Seq, l.Balls[j-1].Seq)
				}
			}
			var rec *CallRecord
			for j := range step.Calls {
				if step.Calls[j].Kind == engine.DecisionReview && rec == nil {
					rec = &step.Calls[j]
				}
			}
			if rec == nil || rec.Side != side || rec.Source != "player" || rec.Auto || rec.Review == nil || *rec.Review != review {
				t.Fatalf("seed %d: recorded %+v", seed, rec)
			}
		}
	}
	if overturned == 0 {
		t.Fatal("no review in 12 was overturned")
	}
}

// A timed-out review leaves the umpire's call standing and the review
// unused, and never counts as one of the two missed calls.
func TestLiveReviewTimeout(t *testing.T) {
	t.Parallel()
	l, _ := atReview(t, 1, "", anyReview)
	c, side := l.CloseCall(), l.Pending.Sides[0]
	l.Missed[side] = 1 // an over call missed just before
	step, err := l.Resolve(l.Pending.Seq, map[string]Answer{side: {Side: side, Source: "timeout"}})
	if err != nil {
		t.Fatal(err)
	}
	b := step.Balls[0]
	if b.Review == nil || b.Review.Reviewed || (b.Dismissal != nil) != c.OnFieldOut {
		t.Fatalf("after a timeout: %+v review %+v, want the umpire's call", b, b.Review)
	}
	if l.Inn.ReviewLost[side] {
		t.Fatal("a timed-out review was used up")
	}
	if l.Missed[side] != 1 || l.Handed[side] != "" {
		t.Fatalf("after a missed review: %d missed, handed %q; want the over call's 1 and nothing", l.Missed[side], l.Handed[side])
	}
	if len(step.Calls) == 0 || step.Calls[0].Source != "timeout" || step.Calls[0].Review == nil || *step.Calls[0].Review {
		t.Fatalf("recorded %+v", step.Calls)
	}

	// Another over call missed is the second in a row.
	for l.Pending != nil && (l.Pending.Kind != engine.DecisionOver || !slices.Contains(l.Pending.Sides, side)) {
		answers := map[string]Answer{}
		for _, s := range l.Pending.Sides {
			answers[s] = Answer{Side: s, Source: "captain"}
			if s == side {
				l.Missed[s] = 1 // a pick or review in between isn't the point here
			}
		}
		if _, err := l.Resolve(l.Pending.Seq, answers); err != nil {
			t.Fatal(err)
		}
		l.Missed[side] = 1
	}
	if l.Pending == nil {
		t.Fatal("the innings ended before the next over call; pick another seed")
	}
	answers := map[string]Answer{}
	for _, s := range l.Pending.Sides {
		answers[s] = Answer{Side: s, Source: "captain"}
	}
	answers[side] = Answer{Side: side, Source: "timeout"}
	if _, err := l.Resolve(l.Pending.Seq, answers); err != nil {
		t.Fatal(err)
	}
	if l.Handed[side] != "missed" {
		t.Fatalf("an over call missed before and after the review: handed %q, want missed", l.Handed[side])
	}

	// Missing every review of a match, and nothing else, never hands it over.
	misses := 0
	for seed := int64(1); seed <= 20; seed++ {
		home, away := testSides(seed)
		run := playLive(t, seed, home, away, "", func(l *LiveState, side string) Answer {
			if l.Pending.Kind == engine.DecisionReview {
				misses++
				return Answer{Side: side, Source: "timeout"}
			}
			return Answer{Side: side, Source: "captain"}
		}, false, nil)
		if len(run.live.Handed) != 0 {
			t.Fatalf("seed %d: handed %v after missed reviews only", seed, run.live.Handed)
		}
	}
	if misses < 2 {
		t.Fatalf("only %d reviews came up", misses)
	}
}

// Late, wrong-side and wrong-kind answers are refused and change nothing.
func TestLiveReviewRefusals(t *testing.T) {
	yes := true
	l, _ := atReview(t, 1, "", anyReview)
	side := l.Pending.Sides[0]
	other := map[string]string{"home": "away", "away": "home"}[side]
	seq, before := l.Pending.Seq, liveJSON(t, l)
	for _, c := range []struct {
		name string
		seq  int
		a    Answer
		want error
	}{
		{"the side that can't review it", seq, reviewAnswer(other, true), ErrNotYourCall},
		{"the other side's captain", seq, Answer{Side: other, Source: "captain"}, ErrNotYourCall},
		{"an old decision", seq - 1, reviewAnswer(side, true), ErrStaleCall},
		{"no yes or no", seq, Answer{Side: side, Source: "player"}, nil},
		{"an over call", seq, Answer{Side: side, Source: "player", Call: &engine.SideCall{}, Review: &yes}, nil},
		{"a batter", seq, Answer{Side: side, Source: "player", Batter: "c1", Review: &yes}, nil},
		{"the captain with an answer", seq, Answer{Side: side, Source: "captain", Review: &yes}, nil},
	} {
		err := l.Check(c.seq, c.a)
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: %v, want a refusal (%v)", c.name, err, c.want)
		}
		if _, err := l.Resolve(c.seq, map[string]Answer{c.a.Side: c.a}); err == nil {
			t.Errorf("%s: resolved", c.name)
		}
		if liveJSON(t, l) != before {
			t.Fatalf("%s: changed the state", c.name)
		}
	}
	// Answered once, the same decision is over.
	if _, err := l.Resolve(seq, map[string]Answer{side: reviewAnswer(side, true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Resolve(seq, map[string]Answer{side: reviewAnswer(side, false)}); !errors.Is(err, ErrStaleCall) {
		t.Fatalf("a second answer: %v, want stale", err)
	}

	// A review answer fits no other decision.
	kinds := map[engine.DecisionKind]bool{}
	home, away := testSides(1)
	for seed := int64(1); seed <= 5; seed++ {
		playLive(t, seed, home, away, "", captainAnswer, false, func(l *LiveState) {
			if l.Pending.Kind == engine.DecisionReview {
				return
			}
			kinds[l.Pending.Kind] = true
			before := liveJSON(t, l)
			s := l.Pending.Sides[0]
			if err := l.Check(l.Pending.Seq, reviewAnswer(s, true)); err == nil {
				t.Fatalf("a review was accepted at a %s decision", l.Pending.Kind)
			}
			if liveJSON(t, l) != before {
				t.Fatal("Check changed the state")
			}
		})
	}
	if len(kinds) != 2 {
		t.Fatalf("checked %v, want over and next_batter", kinds)
	}
}

// A review can end the innings: a not out overturned into the last wicket.
// The match then moves on once, with the wicket on the scorecard.
func TestLiveReviewEndsInnings(t *testing.T) {
	for seed := int64(1); ; seed++ {
		var l *LiveState
		l, seed = atReview(t, seed, "", func(l *LiveState, c *engine.ReviewPrompt) bool { return !c.OnFieldOut })
		l.Inn.Wickets = l.Inn.MaxWickets - 1 // the pair at the crease is the last
		side, runs := l.Pending.Sides[0], l.Inn.Runs
		step, err := l.Resolve(l.Pending.Seq, map[string]Answer{side: reviewAnswer(side, true)})
		if err != nil {
			t.Fatal(err)
		}
		if !step.Balls[0].Review.Overturned {
			continue
		}
		if len(step.Balls) != 1 || l.Pending != nil || !l.Inn.Done() {
			t.Fatalf("seed %d: %d balls after the last wicket, pending %+v, done %v", seed, len(step.Balls), l.Pending, l.Inn.Done())
		}
		fi := l.CloseFirst()
		if fi.Innings.Wickets != l.Inn.MaxWickets || fi.Innings.Runs != runs || len(fi.Balls) != len(l.Balls) {
			t.Fatalf("seed %d: closed at %d/%d, want %d/%d", seed, fi.Innings.Runs, fi.Innings.Wickets, runs, l.Inn.MaxWickets)
		}
		// Play the chase out by captain: the result counts the innings as closed.
		if _, err := l.StartSecond(seed, l.Home, l.Away, engine.CallCaptain, engine.CallCaptain); err != nil {
			t.Fatal(err)
		}
		for l.Pending != nil {
			resolveCaptain(t, l)
		}
		res := l.Result(engine.CallCaptain, engine.CallCaptain)
		if res.Innings[0].Runs != runs || res.Innings[0].Wickets != l.Inn.MaxWickets || res.Winner == "" {
			t.Fatalf("seed %d: result %+v", seed, res.Innings[0])
		}
		return
	}
}

// A side that hands its calls over during its own review leaves the review
// to its captain too.
func TestLiveReviewHandedOver(t *testing.T) {
	t.Parallel()
	said := map[bool]int{}
	for i, seed := 0, int64(1); i < 15; i, seed = i+1, seed+1 {
		var l *LiveState
		l, seed = atReview(t, seed, "", anyReview)
		side := l.Pending.Sides[0]
		bat, bowl := l.lineups()
		want := reloadLive(t, l).Inn.AutoReview(bat, bowl)
		l.Hand(side, "finish")
		step, err := l.Resolve(l.Pending.Seq, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := step.Balls[0].Review.Reviewed; got != want {
			t.Fatalf("seed %d: reviewed %v, the captain would say %v", seed, got, want)
		}
		said[want]++
	}
	if said[true] == 0 || said[false] == 0 {
		t.Fatalf("captains said %v, want both answers covered", said)
	}
}

// A match saved before reviews paused play carries on: captains decide the
// innings under way, and the chase asks the players.
func TestLivePre3cStateResumes(t *testing.T) {
	t.Parallel()
	second := 0
	for seed := int64(1); seed <= 20; seed++ {
		home, away := testSides(seed)
		l, _, err := NewLive(seed, home, away, "")
		if err != nil {
			t.Fatal(err)
		}
		if !l.Inn.ReviewDecisions {
			t.Fatal("a new match doesn't ask players about reviews")
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(liveJSON(t, l)), &raw); err != nil {
			t.Fatal(err)
		}
		delete(raw["inn"].(map[string]any), "reviewDecisions")
		b, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "reviewDecisions") {
			t.Fatal("the old state still names reviewDecisions")
		}
		l = &LiveState{}
		if err := json.Unmarshal(b, l); err != nil {
			t.Fatal(err)
		}
		for l.Pending != nil {
			if l.Pending.Kind == engine.DecisionReview {
				t.Fatalf("seed %d: an innings saved before 3c stopped for a review", seed)
			}
			resolveCaptain(t, l)
		}
		l.CloseFirst()
		if _, err := l.StartSecond(seed, l.Home, l.Away, engine.CallCaptain, engine.CallCaptain); err != nil {
			t.Fatal(err)
		}
		for l.Pending != nil {
			if l.Pending.Kind == engine.DecisionReview {
				second++
			}
			resolveCaptain(t, l)
		}
		if w := l.Result(engine.CallCaptain, engine.CallCaptain).Winner; w == "" {
			t.Fatalf("seed %d: no result", seed)
		}
	}
	if second == 0 {
		t.Fatal("no review was asked in any chase")
	}
}
