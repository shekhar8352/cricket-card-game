package engine

import (
	"math"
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
// per-ball model existed; the model must give the same numbers.
var winPins = []float64{
	0.477614861533, 0.397310857191, 0.385121022399, 0.244239049857, 0.246348512907, 0.220880980608,
	0.219444146025, 0.201048293240, 0.606086983248, 0.529411121282, 0.550090423512, 0.586862114313,
	0.816137694438, 0.972733101103, 1.000000000000, 0.477614861533, 0.453098389941, 0.501765441531,
	0.336994512619, 0.340061874628, 0.422134509275, 0.438250836156, 0.571159227463, 0.571928739204,
	0.508105371417, 0.420165667219, 0.365568009221, 0.365568009221, 0.284801898551, 0.291408081624,
	0.249307616211, 0.054988641187, 0.054988641187, 0.015303496604, 0.015999046748, 0.000000000000,
	0.477614861533, 0.370560089631, 0.504478072928, 0.322620385099, 0.225703009535, 0.090630286045,
	0.261185665190, 0.191534578263, 0.204180169382, 0.242622967574, 0.184296711739, 0.189746765164,
	0.225408830886, 0.225408830886, 0.068414228027, 0.080286916406, 0.032123128766, 0.085118498537,
	0.000000000000, 0.477614861533, 0.566422092599, 0.731485311981, 0.795017273138, 0.647118939774,
	0.508105371417, 0.140548976736, 0.197337522839, 0.126471875240, 0.131166879724, 0.078569245848,
	0.060025696206, 0.060947326661, 0.049875823365, 0.011022295800, 0.000000000000,
}

func TestWinModelKeepsWinChance(t *testing.T) {
	states := winStates(t)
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
// fresh model knows who came in and who is set).
const (
	winDriftMean  = 0.01
	winDriftWorst = 0.10
)
