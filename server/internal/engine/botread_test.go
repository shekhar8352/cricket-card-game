package engine

import (
	"math"
	"testing"
)

// overDecisions walks innings with every call left to the captains and
// calls visit at every over decision.
func overDecisions(t *testing.T, seeds int, visit func(st *InningsState, bat, bowl Lineup)) {
	t.Helper()
	for seed := int64(1); seed <= int64(seeds); seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 40+int(seed%4)*5)} {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			if setup.Innings == 1 {
				bat, bowl = bowl, bat
			}
			st := mustInnings(t, setup, bat, bowl)
			for !st.Done() {
				d := st.Pending(bat, bowl)
				if d != nil && d.Kind == DecisionNextBatter {
					if err := st.SetNextBatter(bat, ""); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if d != nil {
					visit(st, bat, bowl)
				}
				if _, err := st.Play(bat, bowl, OverInput{}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestBotCallReadsOnlyAutoCalls(t *testing.T) {
	overDecisions(t, 10, func(st *InningsState, bat, bowl Lineup) {
		for _, role := range []string{"bat", "bowl"} {
			if call, read := st.BotCall(bat, bowl, role, false); call != nil || read {
				t.Fatalf("over %d: the bot read an explicit call (%s)", st.Over, role)
			}
		}
	})
}

func TestBotCallIsBestReply(t *testing.T) {
	reads := 0
	overDecisions(t, 20, func(st *InningsState, bat, bowl Lineup) {
		for _, role := range []string{"bat", "bowl"} {
			call, read := st.BotCall(bat, bowl, role, true)
			if !read {
				if call != nil {
					t.Fatal("a call without a read")
				}
				continue
			}
			reads++
			in := OverInput{Bat: call}
			if role == "bat" {
				if want := BestApproachVs(st.AutoCall(bat, bowl, "bowl").Field); call.Approach != want {
					t.Fatalf("over %d: bot bats %s, best reply %s", st.Over, call.Approach, want)
				}
			} else {
				in = OverInput{Bowl: call}
				if want := BestFieldVs(st.AutoCall(bat, bowl, "bat").Approach); call.Field != want {
					t.Fatalf("over %d: bot sets %s, best reply %s", st.Over, call.Field, want)
				}
			}
			if _, err := cloneState(t, st).Play(bat, bowl, in); err != nil {
				t.Fatalf("over %d: the bot's read call is refused: %v", st.Over, err)
			}
		}
	})
	if reads == 0 {
		t.Fatal("the bot never read a call")
	}
}

func TestBotCallReadShare(t *testing.T) {
	n, reads := 0, 0
	overDecisions(t, 200, func(st *InningsState, bat, bowl Lineup) {
		n++
		if _, read := st.BotCall(bat, bowl, "bowl", true); read {
			reads++
		}
	})
	got := float64(reads) / float64(n)
	t.Logf("read %d of %d over calls (%.3f; share %.2f)", reads, n, got, BotReadShare)
	if math.Abs(got-BotReadShare) > 0.03 {
		t.Fatalf("read share %.3f, want %.2f ± 0.03", got, BotReadShare)
	}
}

func TestBotCallDeterministic(t *testing.T) {
	overDecisions(t, 6, func(st *InningsState, bat, bowl Lineup) {
		before := mustJSONString(t, st)
		a, ra := st.BotCall(bat, bowl, "bat", true)
		b, rb := st.BotCall(bat, bowl, "bat", true)
		c, rc := roundTrip(t, st).BotCall(bat, bowl, "bat", true)
		if mustJSONString(t, st) != before {
			t.Fatal("BotCall changed the state")
		}
		if ra != rb || ra != rc || mustJSONString(t, a) != mustJSONString(t, b) || mustJSONString(t, a) != mustJSONString(t, c) {
			t.Fatalf("over %d: BotCall gave %v/%v/%v", st.Over, ra, rb, rc)
		}
	})
}
