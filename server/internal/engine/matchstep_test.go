package engine

import (
	"encoding/json"
	"testing"
)

func mustJSONString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestStepwiseMatchEqualsSimulate: a match played innings by innings through
// the stepping helpers is the match Simulate* plays.
func TestStepwiseMatchEqualsSimulate(t *testing.T) {
	for seed := int64(1); seed <= 60; seed++ {
		home, away := makeXI("h", int(seed%7)), makeXI("a", 0)
		want1, err := SimulateFirstInnings(seed, home, away, TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		fi, st, err := StartFirstInnings(seed, home, away, TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		bat, bowl := sideLineup(home, away, fi.FirstSide), sideLineup(home, away, fi.SecondSide)
		balls, err := st.PlayToEnd(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		fi.Close(st, bat, bowl, balls)
		if got, want := mustJSONString(t, fi), mustJSONString(t, want1); got != want {
			t.Fatalf("seed %d: first innings differs\n got %.300s\nwant %.300s", seed, got, want)
		}

		want2, err := SimulateSecondInnings(seed, home, away, want1, CallCaptain, CallCaptain)
		if err != nil {
			t.Fatal(err)
		}
		st2, err := StartSecondInnings(seed, home, away, fi, CallCaptain, CallCaptain)
		if err != nil {
			t.Fatal(err)
		}
		chasing, defending := sideLineup(home, away, fi.SecondSide), sideLineup(home, away, fi.FirstSide)
		balls2, err := st2.PlayToEnd(chasing, defending)
		if err != nil {
			t.Fatal(err)
		}
		got2 := CloseMatch(home, away, fi, st2, balls2, CallCaptain, CallCaptain)
		got2.POTM, want2.POTM = "", ""
		if got, want := mustJSONString(t, got2), mustJSONString(t, want2); got != want {
			t.Fatalf("seed %d: match differs\n got %.300s\nwant %.300s", seed, got, want)
		}
	}
}

func callCandidates(bowl Lineup) []OverInput {
	var out []OverInput
	for _, a := range []Approach{ApproachDefend, ApproachBalanced, ApproachAttack, "sideways"} {
		out = append(out, OverInput{Bat: &SideCall{Approach: a}})
	}
	out = append(out,
		OverInput{},
		OverInput{Bat: &SideCall{Field: FieldAttack}},
		OverInput{Bowl: &SideCall{Approach: ApproachAttack}},
		OverInput{Bowl: &SideCall{Field: "everywhere"}},
		OverInput{Bat: &SideCall{Stroke: true}},
		OverInput{Bowl: &SideCall{Stroke: true}},
	)
	for _, c := range bowl.Cards {
		out = append(out, OverInput{Bowl: &SideCall{NextBowler: c.ID}})
	}
	return out
}

// TestCheckCallMatchesPlay: CheckCall accepts exactly the calls Play
// accepts at an over decision, refuses everywhere else, and never changes
// the state.
func TestCheckCallMatchesPlay(t *testing.T) {
	checked := 0
	for seed := int64(1); seed <= 8; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 45)} {
			// The bowling side's captain holds a bowling move, so its stroke
			// is sometimes legal; the batting side's never is.
			bat, bowl := makeXI("h", 0), withMasterstroke(makeXI("a", 0), "trap_set")
			if setup.Innings == 1 {
				bat, bowl = makeXI("a", 0), withMasterstroke(makeXI("h", 0), "trap_set")
			}
			st := mustInnings(t, setup, bat, bowl)
			for !st.Done() {
				d := st.Pending(bat, bowl)
				if d == nil || d.Kind != DecisionOver {
					if st.CheckCall(bat, bowl, OverInput{}) == nil {
						t.Fatalf("seed %d innings %d over %d: CheckCall accepted a call with no over decision pending", seed, setup.Innings, st.Over)
					}
					if d != nil {
						if err := st.SetNextBatter(bat, ""); err != nil {
							t.Fatal(err)
						}
					} else if _, err := st.Play(bat, bowl, OverInput{}); err != nil {
						t.Fatal(err)
					}
					continue
				}
				for _, in := range callCandidates(bowl) {
					before := mustJSONString(t, st)
					err := st.CheckCall(bat, bowl, in)
					if mustJSONString(t, st) != before {
						t.Fatalf("seed %d over %d: CheckCall changed the state", seed, st.Over)
					}
					_, perr := cloneState(t, st).Play(bat, bowl, in)
					if rerr := roundTrip(t, st).CheckCall(bat, bowl, in); (rerr == nil) != (err == nil) {
						t.Fatalf("seed %d over %d: CheckCall %v, after a reload %v", seed, st.Over, err, rerr)
					}
					if (err == nil) != (perr == nil) {
						t.Fatalf("seed %d innings %d over %d: call %s: CheckCall %v, Play %v", seed, setup.Innings, st.Over, mustJSONString(t, in), err, perr)
					}
					checked++
				}
				if _, err := st.Play(bat, bowl, OverInput{}); err != nil {
					t.Fatal(err)
				}
			}
			if st.CheckCall(bat, bowl, OverInput{}) == nil {
				t.Fatal("CheckCall accepted a call after the innings ended")
			}
		}
	}
	t.Logf("%d calls checked", checked)
}
