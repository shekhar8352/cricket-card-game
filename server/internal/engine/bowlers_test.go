package engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestBowlerOptions(t *testing.T) {
	l := makeXI("a", 0) // bowlers ap1, as1 (2 overs each), all-rounder aar (1 over)
	cases := []struct {
		bowled []string
		want   []string
	}{
		{nil, []string{"aar", "ap1", "as1"}}, // in l.Cards order
		{[]string{"ap1"}, []string{"aar", "as1"}},
		{[]string{"ap1", "aar"}, []string{"as1"}}, // ap1 again would leave as1 to bowl twice in a row
		{[]string{"ap1", "as1", "ap1", "as1"}, []string{"aar"}},
		{[]string{"ap1", "as1", "ap1", "as1", "aar"}, nil}, // bowled out
	}
	for _, c := range cases {
		if got := BowlerOptions(l, c.bowled); !reflect.DeepEqual(got, c.want) {
			t.Errorf("after %v: options %v, want %v", c.bowled, got, c.want)
		}
	}
}

func stateJSON(t *testing.T, s *InningsState) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The bowling side names the next over's bowler in its call for this over.
func TestNextBowlerNamedAhead(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	bowl.BowlingPlan = []string{"ap1", "as1", "ap1", "as1", "aar"}
	s := mustInnings(t, firstInningsSetup(3), bat, bowl)
	playOver(t, s, bat, bowl, OverInput{Bowl: &SideCall{NextBowler: "aar"}})
	if s.Done() {
		t.Skip("innings ended in the first over")
	}
	evs := playOver(t, s, bat, bowl, OverInput{})
	if s.Bowled[0] != "ap1" || s.Bowled[1] != "aar" {
		t.Fatalf("bowled %v, want ap1 then aar", s.Bowled)
	}
	for _, e := range evs {
		if e.BowlerID != "aar" {
			t.Fatalf("over 2 ball %d bowled by %s, want aar", e.Seq, e.BowlerID)
		}
	}
}

// An illegal next bowler is refused before anything is played.
func TestIllegalNextBowlerRejected(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	bowl.BowlingPlan = []string{"ap1", "as1", "ap1", "as1", "aar"}
	s := mustInnings(t, firstInningsSetup(3), bat, bowl)
	before := stateJSON(t, s)
	for _, next := range []string{"ap1", "ab1", "nobody"} { // this over's bowler, a batter, a stranger
		if _, err := s.Play(bat, bowl, OverInput{Bowl: &SideCall{NextBowler: next}}); err == nil {
			t.Errorf("next bowler %q accepted", next)
		}
		if after := stateJSON(t, s); after != before {
			t.Fatalf("state changed after refusing %q", next)
		}
	}
}

// When an earlier pick has made the plan's next bowler illegal, the captain
// picks the first legal one, and the innings still ends with a legal order.
func TestAutoBowlerFallsBack(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		bowl.BowlingPlan = []string{"ap1", "as1", "ap1", "as1", "aar"}
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		playOver(t, s, bat, bowl, OverInput{Bowl: &SideCall{NextBowler: "aar"}})
		for !s.Done() {
			playOver(t, s, bat, bowl, OverInput{})
		}
		if len(s.Bowled) < OversPerInnings {
			continue // all out early
		}
		used := bowl
		used.BowlingPlan = s.Bowled
		if err := ValidateBowlingPlan(used); err != nil {
			t.Fatalf("seed %d: bowled %v: %v", seed, s.Bowled, err)
		}
		if want := []string{"ap1", "aar", "as1", "ap1", "as1"}; !reflect.DeepEqual(s.Bowled, want) {
			t.Fatalf("seed %d: bowled %v, want %v", seed, s.Bowled, want)
		}
		return
	}
	t.Fatal("no seed lasted five overs")
}

// There is no over after the last one, so nobody can be named for it.
func TestNoBowlerAfterLastOver(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	for seed := int64(1); seed <= 200; seed++ {
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for !s.Done() && s.Over < OversPerInnings-1 {
			playOver(t, s, bat, bowl, OverInput{})
		}
		if s.Done() {
			continue
		}
		before := stateJSON(t, s)
		if _, err := s.Play(bat, bowl, OverInput{Bowl: &SideCall{NextBowler: "ap1"}}); err == nil {
			t.Fatal("a bowler was named for an over after the last")
		}
		if stateJSON(t, s) != before {
			t.Fatal("state changed after the refusal")
		}
		if _, err := s.Play(bat, bowl, OverInput{}); err != nil || s.NextBowler != "" {
			t.Fatalf("last over: err %v, next bowler %q", err, s.NextBowler)
		}
		return
	}
	t.Fatal("no seed reached the last over")
}

// TestNextBowlerOptionsForTheCall: an over decision carries this over's
// bowler and the legal names for the over after; every one is accepted and
// nothing else is. The last over names nobody.
func TestNextBowlerOptionsForTheCall(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	st := mustInnings(t, firstInningsSetup(7), bat, bowl)
	for !st.Done() {
		d := st.Pending(bat, bowl)
		if d == nil || d.Kind != DecisionOver {
			if d != nil {
				if err := st.SetNextBatter(bat, ""); err != nil {
					t.Fatal(err)
				}
			} else if _, err := st.Play(bat, bowl, OverInput{}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if d.Bowler != st.NextBowler || d.Bowler == "" {
			t.Fatalf("over %d: decision names bowler %q, state %q", d.Over, d.Bowler, st.NextBowler)
		}
		opts := st.NextBowlerOptions(bowl)
		if d.Over == st.Overs-1 {
			if len(opts) != 0 || len(d.NextBowlers) != 0 {
				t.Fatalf("last over offers next bowlers %v / %v", opts, d.NextBowlers)
			}
		} else if len(opts) == 0 || strings.Join(opts, ",") != strings.Join(d.NextBowlers, ",") {
			t.Fatalf("over %d: options %v, decision %v", d.Over, opts, d.NextBowlers)
		}
		for _, c := range bowl.Cards {
			trial := cloneState(t, st)
			_, err := trial.Play(bat, bowl, OverInput{Bowl: &SideCall{NextBowler: c.ID}})
			if ok := containsID(opts, c.ID); ok != (err == nil) {
				t.Fatalf("over %d: %s offered=%v, Play err=%v", d.Over, c.ID, ok, err)
			}
		}
		pick := ""
		if len(opts) > 0 {
			pick = opts[len(opts)-1]
		}
		if _, err := st.Play(bat, bowl, OverInput{Bowl: &SideCall{NextBowler: pick}}); err != nil {
			t.Fatal(err)
		}
	}
}

func cloneState(t *testing.T, st *InningsState) *InningsState {
	t.Helper()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var out InningsState
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}
