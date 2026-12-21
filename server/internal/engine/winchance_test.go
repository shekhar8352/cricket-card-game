package engine

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

func balancedTactics(l Lineup) Lineup {
	l.Tactics = Tactics{BatApproach: []Approach{ApproachBalanced}, FieldPlan: []FieldPlan{FieldBalanced}}
	return l
}

func freshChase(t *testing.T, target int) (*InningsState, Lineup, Lineup) {
	t.Helper()
	bat, bowl := makeXI("a", 0), makeXI("h", 0)
	return mustInnings(t, chaseSetup(1, target), bat, bowl), bat, bowl
}

func TestChaseTableEdges(t *testing.T) {
	s, bat, bowl := freshChase(t, 50)
	tb := NewChaseTable(bat, bowl, s)
	for b := 0; b <= 30; b++ {
		for w := 0; w <= MaxWickets; w++ {
			if p := tb.P(b, w, 0); p != 1 {
				t.Fatalf("P(%d, %d, 0) = %v, want 1: the target is reached", b, w, p)
			}
		}
	}
	for w := 1; w <= MaxWickets; w++ {
		if p := tb.P(0, w, 2); p != 0 {
			t.Errorf("P(0, %d, 2) = %v, want 0: no balls left, one short of a tie", w, p)
		}
		if p := tb.P(0, w, 1); p != 0.5 {
			t.Errorf("P(0, %d, 1) = %v, want 0.5: scores level is a tie", w, p)
		}
	}
	for b := 1; b <= 30; b++ {
		if p := tb.P(b, 0, 2); p != 0 {
			t.Errorf("P(%d, 0, 2) = %v, want 0: all out short", b, p)
		}
		if p := tb.P(b, 0, 1); p != 0.5 {
			t.Errorf("P(%d, 0, 1) = %v, want 0.5: all out with scores level is a tie", b, p)
		}
	}
}

func TestChaseTableMonotone(t *testing.T) {
	s, bat, bowl := freshChase(t, 60)
	tb := NewChaseTable(bat, bowl, s)
	const slack = 1e-9
	for b := 0; b <= 30; b++ {
		for w := 0; w <= MaxWickets; w++ {
			for r := 0; r <= 60; r++ {
				p := tb.P(b, w, r)
				if r > 0 && p > tb.P(b, w, r-1)+slack {
					t.Fatalf("needing %d off %d balls (%d wickets) beats needing %d", r, b, w, r-1)
				}
				if b > 0 && p < tb.P(b-1, w, r)-slack {
					t.Fatalf("%d needed: %d balls (%d wickets) worse than %d balls (%.4f < %.4f)", r, b, w, b-1, p, tb.P(b-1, w, r))
				}
				if w > 0 && p < tb.P(b, w-1, r)-slack {
					t.Fatalf("%d needed off %d balls: %d wickets worse than %d", r, b, w, w-1)
				}
			}
		}
	}
}

// The table agrees with the engine: at the start of a chase between
// balanced plans it is within 5 points of thousands of simulated chases.
func TestChaseTableCalibrated(t *testing.T) {
	const n = 4000
	for _, target := range []int{40, 50, 60} {
		bat, bowl := balancedTactics(makeXI("a", 0)), balancedTactics(makeXI("h", 0))
		s := mustInnings(t, chaseSetup(1, target), bat, bowl)
		want := NewChaseTable(bat, bowl, s).P(OversPerInnings*BallsPerOver, MaxWickets, target)
		won := 0.0
		for seed := int64(1); seed <= n; seed++ {
			r, _, err := playInnings(chaseSetup(seed, target), bat, bowl)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case r.Runs >= target:
				won++
			case r.Runs == target-1:
				won += 0.5
			}
		}
		got := won / n
		t.Logf("target %d: table %.3f, simulated %.3f", target, want, got)
		if math.Abs(got-want) > 0.05 {
			t.Errorf("target %d: table says %.3f, %d chases say %.3f", target, want, n, got)
		}
	}
}

func TestWinChanceStable(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	for _, setup := range []InningsSetup{firstInningsSetup(3), chaseSetup(3, 45)} {
		s := mustInnings(t, setup, bat, bowl)
		playOver(t, s, bat, bowl, OverInput{})
		a, b := WinChance(s, bat, bowl), WinChance(s, bat, bowl)
		c := WinChance(roundTrip(t, s), bat, bowl)
		if a != b || a != c {
			t.Fatalf("innings %d: win chance %v, %v, then %v after a reload", setup.Innings, a, b, c)
		}
		if a <= 0 || a >= 1 {
			t.Fatalf("innings %d: win chance %v after one over", setup.Innings, a)
		}
	}
}

func TestFirstInningsEven(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(1), bat, bowl)
	if p := WinChance(s, bat, bowl); p < 0.42 || p > 0.58 {
		t.Fatalf("equal sides before ball 1: batting first wins %.3f", p)
	}
}

// When the innings is over the number is the result.
func TestWinChanceAtTheEnd(t *testing.T) {
	bat, bowl := makeXI("a", 0), makeXI("h", 0)
	for seed := int64(1); seed <= 50; seed++ {
		s := mustInnings(t, chaseSetup(seed, 45), bat, bowl)
		if _, err := s.PlayToEnd(bat, bowl); err != nil {
			t.Fatal(err)
		}
		want := 0.0
		switch {
		case s.Runs >= 45:
			want = 1
		case s.Runs == 44:
			want = 0.5
		}
		if p := WinChance(s, bat, bowl); p != want {
			t.Fatalf("seed %d: chase ended on %d/%d, win chance %v, want %v", seed, s.Runs, s.Wickets, p, want)
		}
	}
}

func TestShownPercent(t *testing.T) {
	cases := []struct {
		p     float64
		final bool
		want  int
	}{
		{0.004, false, 1}, {0.996, false, 99}, {1, true, 100}, {0, true, 0},
		{0.505, false, 51}, {0.5049, false, 50}, {0.3333, false, 33},
	}
	for _, c := range cases {
		if got := ShownPercent(c.p, c.final); got != c.want {
			t.Errorf("ShownPercent(%v, %v) = %d, want %d", c.p, c.final, got, c.want)
		}
	}
	if !Settled(0.019) || !Settled(0.981) || Settled(0.02) || Settled(0.5) || Settled(0.98) {
		t.Error("settled means below 2% or above 98%")
	}
}

func BenchmarkWinChance(b *testing.B) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s, err := NewInnings(firstInningsSetup(1), bat, bowl)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < b.N; i++ {
		WinChance(s, bat, bowl)
	}
}

// winStates walks a few innings decision by decision and returns the state
// at every stop (over calls, next-batter picks and the end), for both
// innings, with its lineups.
type winState struct {
	st        *InningsState
	bat, bowl Lineup
}

func winStates(t *testing.T) []winState {
	t.Helper()
	var out []winState
	for seed := int64(1); seed <= 4; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 40+5*int(seed))} {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			if setup.Innings == 1 {
				bat, bowl = bowl, bat
			}
			st := mustInnings(t, setup, bat, bowl)
			for {
				out = append(out, winState{roundTrip(t, st), bat, bowl})
				if st.Done() {
					break
				}
				if d := st.Pending(bat, bowl); d != nil && d.Kind == DecisionNextBatter {
					if err := st.SetNextBatter(bat, ""); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if _, err := st.Play(bat, bowl, OverInput{}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return out
}

// winPins is WinChance at every winStates stop, measured before the
// per-ball model existed; the model must give the same numbers. A
// deliberate change to the engine re-measures them (WIN_PINS=1).
var winPins = []float64{
	0.435229021957, 0.681067999082, 0.622361906779, 0.593936318974, 0.570958727488, 0.627423437367,
	0.453934458462, 0.536632938135, 0.529210349028, 0.337251878424, 0.339848842495, 0.318467287833,
	0.123791084254, 0.125901929667, 0.083809742224, 0.000000000000, 0.435229021957, 0.314586145682,
	0.321815359185, 0.242506956816, 0.301280233336, 0.246047524695, 0.228629522724, 0.232279340160,
	0.260631100038, 0.298300172342, 0.297821888067, 0.218400620871, 0.303490163126, 0.300196075965,
	0.200620859797, 0.206062886408, 0.279710923351, 0.744831135062, 0.660925299768, 0.660925299768,
	1.000000000000, 0.435229021957, 0.314586145682, 0.321815359185, 0.242506956816, 0.192552613612,
	0.202213266845, 0.181069249604, 0.371197967396, 0.312869835062, 0.312869835062, 0.218400620871,
	0.202227690606, 0.342403163309, 0.239859109352, 0.245384158559, 0.214804375773, 0.181507518147,
	0.188094718941, 0.150180034318, 0.150180034318, 0.071890738759, 0.075209465227, 0.075110049591,
	0.000000000000, 0.435229021957, 0.507982252183, 0.622361906779, 0.819492295533, 0.918868983147,
	0.884624787288, 0.884624787288, 0.879014892465, 0.138378304488, 0.141402826221, 0.091920940654,
	0.095700126412, 0.109176522276, 0.116826761106, 0.117195098900, 0.021084922462, 0.021096980607,
	0.000000000002, 0.000000000002, 0.000000000000,
}

func TestWinModelKeepsWinChance(t *testing.T) {
	states := winStates(t)
	if os.Getenv("WIN_PINS") != "" {
		// After a deliberate change to the engine: print the pins to paste
		// into winPins (each stop's model must still equal WinChance).
		var b strings.Builder
		for i, w := range states {
			m := NewWinModel(w.st, w.bat, w.bowl).At(w.st.LegalBalls, w.st.Wickets, w.st.Runs)
			if math.Abs(m-WinChance(w.st, w.bat, w.bowl)) > 1e-9 {
				t.Fatalf("stop %d: model %.12f, WinChance %.12f", i, m, WinChance(w.st, w.bat, w.bowl))
			}
			sep := " "
			if i%6 == 0 {
				sep = "\n\t"
			}
			fmt.Fprintf(&b, "%s%.12f,", sep, m)
		}
		t.Skipf("var winPins = []float64{%s\n}", b.String())
	}
	if len(states) != len(winPins) {
		t.Fatalf("%d states, %d pins", len(states), len(winPins))
	}
	for i, w := range states {
		m := NewWinModel(w.st, w.bat, w.bowl)
		got := m.At(w.st.LegalBalls, w.st.Wickets, w.st.Runs)
		if math.Abs(got-winPins[i]) > 1e-9 || math.Abs(WinChance(w.st, w.bat, w.bowl)-winPins[i]) > 1e-9 {
			t.Fatalf("stop %d (innings %d, over %d): model %.12f, WinChance %.12f, pinned %.12f",
				i, w.st.Innings, w.st.Over, got, WinChance(w.st, w.bat, w.bowl), winPins[i])
		}
	}
}

// TestWinChanceAfterEachBall: a model built where play stops gives a number
// after every ball until the next stop: exact once the innings is over, 1
// the moment the target is reached, and close to a fresh WinChance at the
// next stop (the fresh one knows who is in and who is set).
func TestWinChanceAfterEachBall(t *testing.T) {
	var sum, worst float64
	n := 0
	for seed := int64(1); seed <= 40; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 35+int(seed%5)*6)} {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			if setup.Innings == 1 {
				bat, bowl = bowl, bat
			}
			st := mustInnings(t, setup, bat, bowl)
			for !st.Done() {
				if d := st.Pending(bat, bowl); d != nil && d.Kind == DecisionNextBatter {
					if err := st.SetNextBatter(bat, ""); err != nil {
						t.Fatal(err)
					}
					continue
				}
				m := NewWinModel(st, bat, bowl)
				balls, err := st.Play(bat, bowl, OverInput{})
				if err != nil {
					t.Fatal(err)
				}
				ps := m.AfterEach(balls)
				if len(ps) != len(balls) || len(ps) == 0 {
					t.Fatalf("%d numbers for %d balls", len(ps), len(balls))
				}
				for i, p := range ps {
					if p < 0 || p > 1 || math.IsNaN(p) {
						t.Fatalf("seed %d innings %d ball %d: win chance %v", seed, setup.Innings, i, p)
					}
					if st.Target > 0 && balls[i].Score >= st.Target && p != 1 {
						t.Fatalf("seed %d: target reached, win chance %v", seed, p)
					}
				}
				end, last := WinChance(st, bat, bowl), ps[len(ps)-1]
				if st.Done() {
					if last != end {
						t.Fatalf("seed %d innings %d: last ball %v, finished innings %v", seed, setup.Innings, last, end)
					}
					continue
				}
				d := math.Abs(last - end)
				sum, worst, n = sum+d, max(worst, d), n+1
			}
		}
	}
	t.Logf("model built at the last stop vs a fresh one at the next: mean gap %.4f, worst %.4f (%d stops)", sum/float64(n), worst, n)
	if sum/float64(n) > winDriftMean || worst > winDriftWorst {
		t.Fatalf("mean gap %.4f (limit %v), worst %.4f (limit %v)", sum/float64(n), winDriftMean, worst, winDriftWorst)
	}
}

// winDriftMean and winDriftWorst bound the gap between a model built at
// one stop, read where play next stops, and a fresh model built there.
// Measured over 407 stops: mean 0.0027, worst 0.054 (after a wicket the
// fresh model knows who came in and who is set). After Phase 3a, over 429
// stops: mean 0.0045, worst 0.063.
const (
	winDriftMean  = 0.01
	winDriftWorst = 0.10
)
