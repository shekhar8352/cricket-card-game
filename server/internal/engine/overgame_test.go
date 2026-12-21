package engine

import (
	"math"
	"testing"
)

func TestSafeMixRockPaperScissors(t *testing.T) {
	bat, bowl, value := SafeMix(OverGameValues{{.5, 0, 1}, {1, .5, 0}, {0, 1, .5}})
	for i := 0; i < 3; i++ {
		if math.Abs(bat[i]-1.0/3) > 0.01 || math.Abs(bowl[i]-1.0/3) > 0.01 {
			t.Fatalf("mix should be a third each: bat %v bowl %v", bat, bowl)
		}
	}
	if math.Abs(value-0.5) > 0.01 {
		t.Fatalf("value %.3f, want 0.5", value)
	}
}

func TestSafeMixDominated(t *testing.T) {
	bat, _, value := SafeMix(OverGameValues{{.2, .3, .4}, {.3, .4, .5}, {.6, .7, .8}})
	if math.Abs(bat[2]-1) > 0.01 {
		t.Fatalf("attack dominates, mix %v", bat)
	}
	if math.Abs(value-0.6) > 0.01 {
		t.Fatalf("value %.3f, want 0.6 (the bowlers defend)", value)
	}
}

// overGameState plays seeds with captain calls until one reaches the start
// of over `over` with exactly `down` wickets, then (in a chase) leaves it
// `need` runs to win. The overs before it are played without tactic cards,
// so the states these tests use don't move when a card's effect does.
func overGameState(t *testing.T, innings, over, down, need int) (*InningsState, Lineup, Lineup) {
	t.Helper()
	for seed := int64(1); seed <= 4000; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		setup := firstInningsSetup(seed)
		if innings == 1 {
			bat, bowl = bowl, bat
			setup = chaseSetup(seed, 200)
		}
		st := mustInnings(t, setup, bat, bowl)
		for !st.Done() && st.Over < over {
			b, w := st.AutoCall(bat, bowl, "bat"), st.AutoCall(bat, bowl, "bowl")
			b.Card, w.Card = "", ""
			playOver(t, st, bat, bowl, OverInput{Bat: &b, Bowl: &w})
		}
		if st.Done() || st.Over != over || st.Wickets != down {
			continue
		}
		if d := st.Pending(bat, bowl); d == nil || d.Kind != DecisionOver {
			continue
		}
		if innings == 1 {
			st.Target = st.Runs + need
		}
		return st, bat, bowl
	}
	t.Fatalf("no seed reaches over %d with %d down", over+1, down)
	return nil, Lineup{}, Lineup{}
}

// Each cell matches the over played out many times with that pair, each
// end valued by the same table (this checks the over, not the table).
func TestOverGameMatchesSimulation(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	states := []struct{ innings, over, down, need int }{{0, 0, 0, 0}, {1, 3, 3, 20}, {1, 4, 5, 9}}
	for _, c := range states {
		st, bat, bowl := overGameState(t, c.innings, c.over, c.down, c.need)
		got, err := st.OverGame(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		wm := NewWinModel(st, bat, bowl)
		for i, a := range []Approach{ApproachDefend, ApproachBalanced, ApproachAttack} {
			for j, f := range []FieldPlan{FieldDefend, FieldBalanced, FieldAttack} {
				const n = 4000
				sum := 0.0
				for k := 0; k < n; k++ {
					s := roundTrip(t, st)
					s.Seed = st.Seed + int64(k)*7919
					playOver(t, s, bat, bowl, OverInput{Bat: &SideCall{Approach: a}, Bowl: &SideCall{Field: f}})
					sum += wm.At(s.LegalBalls, s.Wickets, s.Runs)
				}
				sim := sum / n
				t.Logf("innings %d over %d %s/%s: over game %.3f, simulated %.3f", c.innings, c.over+1, a, f, got[i][j], sim)
				if math.Abs(got[i][j]-sim) > 0.025 {
					t.Errorf("innings %d over %d %s vs %s: over game %.3f, simulated %.3f", c.innings, c.over+1, a, f, got[i][j], sim)
				}
			}
		}
	}
}

func TestOverGameEdges(t *testing.T) {
	st, bat, bowl := overGameState(t, 1, 2, 1, 20)
	st.Target = st.Runs // already reached: the chase is won whatever happens
	if v, err := st.OverGame(bat, bowl); err == nil {
		t.Fatalf("a chase already won has no over to play, got %v", v)
	}

	st, bat, bowl = overGameState(t, 1, 4, 5, 30)
	v, err := st.OverGame(bat, bowl)
	if err != nil {
		t.Fatal(err)
	}
	for i := range v {
		for j := range v[i] {
			if v[i][j] >= 0.01 {
				t.Errorf("30 off the last over with 5 down: cell %d,%d = %.4f, want below 0.01", i, j, v[i][j])
			}
		}
	}

	st, bat, bowl = overGameState(t, 0, 1, 0, 0)
	st.StrikerID = "" // a batter is out: the pick comes first
	if _, err := st.OverGame(bat, bowl); err == nil {
		t.Fatal("OverGame should refuse while a next-batter pick is pending")
	}

	// One more ball than the over would ever need still sums to one: every
	// cell is a probability.
	st, bat, bowl = overGameState(t, 0, 2, 2, 0)
	v, err = st.OverGame(bat, bowl)
	if err != nil {
		t.Fatal(err)
	}
	for i := range v {
		for j := range v[i] {
			if v[i][j] < 0 || v[i][j] > 1 {
				t.Errorf("cell %d,%d = %.4f is not a probability", i, j, v[i][j])
			}
		}
	}
}
