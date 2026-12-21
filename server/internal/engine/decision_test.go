package engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func mustInnings(t *testing.T, setup InningsSetup, bat, bowl Lineup) *InningsState {
	t.Helper()
	s, err := NewInnings(setup, bat, bowl)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// playOver plays the next over to its end, giving every next-batter pick
// to the default. It returns the over's balls.
func playOver(t *testing.T, s *InningsState, bat, bowl Lineup, in OverInput) []BallEvent {
	t.Helper()
	evs, err := s.Play(bat, bowl, in)
	if err != nil {
		t.Fatal(err)
	}
	return append(evs, finishOver(t, s, bat, bowl)...)
}

// finishOver plays the over in progress to its end, giving every next-batter
// pick to the default, and makes a pick still owed after it.
func finishOver(t *testing.T, s *InningsState, bat, bowl Lineup) []BallEvent {
	t.Helper()
	var evs []BallEvent
	for !s.Done() && s.Mid != nil {
		if err := s.SetNextBatter(bat, ""); err != nil {
			t.Fatal(err)
		}
		e, err := s.Play(bat, bowl, OverInput{})
		if err != nil {
			t.Fatal(err)
		}
		evs = append(evs, e...)
	}
	if !s.Done() {
		if d := s.Pending(bat, bowl); d != nil && d.Kind == DecisionNextBatter {
			if err := s.SetNextBatter(bat, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	return evs
}

// playByDecisions plays an innings one decision at a time, answering every
// one with the default and optionally saving and loading the state first.
func playByDecisions(t *testing.T, setup InningsSetup, bat, bowl Lineup, reload bool) ([]BallEvent, InningsResult, int) {
	t.Helper()
	s := mustInnings(t, setup, bat, bowl)
	var evs []BallEvent
	picks := 0
	for !s.Done() {
		if reload {
			s = roundTrip(t, s)
		}
		d := s.Pending(bat, bowl)
		if d != nil && d.Kind == DecisionNextBatter {
			if err := s.SetNextBatter(bat, ""); err != nil {
				t.Fatal(err)
			}
			picks++
			continue
		}
		e, err := s.Play(bat, bowl, OverInput{})
		if err != nil {
			t.Fatal(err)
		}
		evs = append(evs, e...)
	}
	return evs, s.Result(bat, bowl), picks
}

// Stopping at every decision, saving and loading, and taking the defaults
// plays exactly as a whole innings in one go.
func TestPausesMatchOneGo(t *testing.T) {
	picks := 0
	for seed := int64(1); seed <= 200; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 50)} {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			wantR, wantE, err := playInnings(setup, bat, bowl)
			if err != nil {
				t.Fatal(err)
			}
			gotE, gotR, n := playByDecisions(t, setup, bat, bowl, true)
			picks += n
			if !reflect.DeepEqual(gotE, wantE) {
				t.Fatalf("seed %d innings %d: balls differ", seed, setup.Innings)
			}
			if !reflect.DeepEqual(gotR, wantR) {
				t.Fatalf("seed %d innings %d: result differs", seed, setup.Innings)
			}
		}
	}
	if picks == 0 {
		t.Fatal("no next-batter decision was raised")
	}
}

// After a wicket the batting side can send in any batter not yet in.
func TestNextBatterPick(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for !s.Done() {
			d := s.Pending(bat, bowl)
			if d == nil || d.Kind != DecisionNextBatter {
				if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want := []string{}
			for _, id := range bat.BattingOrder {
				if !containsID(s.In, id) {
					want = append(want, id)
				}
			}
			if d.Side != "home" || !reflect.DeepEqual(d.Options, want) || len(want) < 2 {
				t.Fatalf("seed %d: decision %+v, want options %v for home", seed, d, want)
			}
			pick, skipped := want[len(want)-1], want[0]
			if err := s.SetNextBatter(bat, pick); err != nil {
				t.Fatal(err)
			}
			if !containsID(s.In, pick) || containsID(s.In, skipped) {
				t.Fatalf("seed %d: in %v after picking %s over %s", seed, s.In, pick, skipped)
			}
			if s.Mid == nil {
				continue // wicket on the last ball: the pick comes in for the next over
			}
			evs, err := s.Play(bat, bowl, OverInput{})
			if err != nil {
				t.Fatal(err)
			}
			if len(evs) == 0 || (evs[0].StrikerID != pick && evs[0].NonStrikerID != pick) {
				t.Fatalf("seed %d: %s picked but not at the crease", seed, pick)
			}
			return
		}
	}
	t.Fatal("no seed raised a pick mid-over")
}

// With one batter left, or none, there is nothing to choose and no pause.
func TestNoChoiceNoPause(t *testing.T) {
	lastIn := 0
	for seed := int64(1); seed <= 400; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		bat.Tactics = Tactics{BatApproach: []Approach{ApproachAttack}} // more wickets
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for !s.Done() {
			d := s.Pending(bat, bowl)
			if d != nil && d.Kind == DecisionNextBatter {
				if len(d.Options) < 2 {
					t.Fatalf("seed %d: pick raised with options %v", seed, d.Options)
				}
				if err := s.SetNextBatter(bat, ""); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
				t.Fatal(err)
			}
			if s.Wickets == MaxWickets-1 && !s.Done() {
				lastIn++
			}
		}
	}
	if lastIn == 0 {
		t.Fatal("no innings reached its last pair")
	}
}

// Play can't go on until the pick is made, and refusing changes nothing.
func TestPlayRefusedWhilePickPending(t *testing.T) {
	s, bat, bowl := pausedForPick(t, true)
	before := stateJSON(t, s)
	if _, err := s.Play(bat, bowl, OverInput{}); err == nil {
		t.Fatal("Play went on with a pick pending")
	}
	if stateJSON(t, s) != before {
		t.Fatal("state changed after the refusal")
	}
	for _, id := range []string{"hb1", "nobody", "ap1"} { // already in, a stranger, a fielder
		if err := s.SetNextBatter(bat, id); err == nil {
			t.Errorf("%s accepted as next batter", id)
		}
	}
	if stateJSON(t, s) != before {
		t.Fatal("state changed after refusing a pick")
	}
}

// Once an over is under way its calls are made: a resumed over takes none.
func TestCallsFixedMidOver(t *testing.T) {
	s, bat, bowl := pausedForPick(t, true)
	if err := s.SetNextBatter(bat, ""); err != nil {
		t.Fatal(err)
	}
	before := stateJSON(t, s)
	if _, err := s.Play(bat, bowl, OverInput{Bat: &SideCall{Approach: ApproachDefend}}); err == nil {
		t.Fatal("a call was taken in the middle of an over")
	}
	if stateJSON(t, s) != before {
		t.Fatal("state changed after the refusal")
	}
}

// A free hit owed when play stopped for a pick is still owed after it.
func TestFreeHitSurvivesPause(t *testing.T) {
	s, bat, bowl := pausedForPick(t, true)
	s.FreeHit = true
	s = roundTrip(t, s)
	if err := s.SetNextBatter(bat, ""); err != nil {
		t.Fatal(err)
	}
	evs, err := s.Play(bat, bowl, OverInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) == 0 || !evs[0].FreeHit {
		t.Fatal("the free hit was lost across the pause")
	}
}

// A wicket on the over's last ball: the pick comes first, then the next
// over's call, and the new batter starts at the non-striker's end.
func TestWicketOnLastBall(t *testing.T) {
	s, bat, bowl := pausedForPick(t, false)
	over := s.Over
	if err := s.SetNextBatter(bat, ""); err != nil {
		t.Fatal(err)
	}
	if d := s.Pending(bat, bowl); d == nil || d.Kind != DecisionOver || d.Over != over {
		t.Fatalf("after the pick: %+v, want the call for over %d", d, over+1)
	}
	if s.NonStrikerID != s.In[len(s.In)-1] {
		t.Fatalf("new batter %s is not the non-striker (%s)", s.In[len(s.In)-1], s.NonStrikerID)
	}
}

// pausedForPick finds a first innings stopped for a next-batter pick, in the
// middle of an over (midOver) or after a wicket on its last ball.
func pausedForPick(t *testing.T, midOver bool) (*InningsState, Lineup, Lineup) {
	t.Helper()
	for seed := int64(1); seed <= 2000; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for !s.Done() {
			d := s.Pending(bat, bowl)
			if d != nil && d.Kind == DecisionNextBatter {
				if (s.Mid != nil) == midOver {
					return s, bat, bowl
				}
				if err := s.SetNextBatter(bat, ""); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Fatalf("no seed paused for a pick (mid-over %v)", midOver)
	return nil, Lineup{}, Lineup{}
}

func TestEmptySetupRejected(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	if _, err := NewInnings(InningsSetup{Seed: 1}, bat, bowl); err == nil {
		t.Error("an innings with no overs and no wickets was started")
	}
	one := bat
	one.BattingOrder = bat.BattingOrder[:1]
	if _, err := NewInnings(firstInningsSetup(1), one, bowl); err == nil {
		t.Error("an innings with one batter was started")
	}
}

// A saved state missing a scorecard entry is repaired, not a panic.
func TestReloadWithMissingScores(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := roundTrip(t, mustInnings(t, firstInningsSetup(4), bat, bowl))
	delete(s.Bat, s.StrikerID)
	delete(s.Bowl, s.NextBowler)
	if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
		t.Fatal(err)
	}
	if s.Bat[bat.BattingOrder[0]] == nil || s.Bowl[bowl.BowlingPlan[0]] == nil {
		t.Fatal("missing scorecard entries were not recreated")
	}
}

// The seed is saved as a string: JavaScript loses digits past 2^53.
func TestSeedSavedAsString(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	setup := firstInningsSetup(1)
	setup.Seed = 1<<62 + 1
	b, err := json.Marshal(mustInnings(t, setup, bat, bowl))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"seed":"4611686018427387905"`) {
		t.Fatalf("seed not saved as a string: %.80s", b)
	}
	var back InningsState
	if err := json.Unmarshal(b, &back); err != nil || back.Seed != setup.Seed {
		t.Fatalf("seed %d after a round trip (err %v)", back.Seed, err)
	}
}
