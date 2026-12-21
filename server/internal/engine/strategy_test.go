package engine

import (
	"math"
	"testing"
)

func cell(m []MatrixCell, a Approach, f FieldPlan) MatrixCell {
	for _, c := range m {
		if c.Approach == a && c.Field == f {
			return c
		}
	}
	panic("missing cell")
}

// No plan may be best against everything: each side's best reply must depend
// on the other side's plan, forming a cycle.
func TestNoDominantPlan(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	m := StrategyMatrix(3000)
	bestBat := func(f FieldPlan) Approach {
		best, bestRuns := Approach(""), -1.0
		for _, a := range []Approach{ApproachDefend, ApproachBalanced, ApproachAttack} {
			if r := cell(m, a, f).Runs; r > bestRuns {
				best, bestRuns = a, r
			}
		}
		return best
	}
	bestField := func(a Approach) FieldPlan {
		best, bestRuns := FieldPlan(""), math.MaxFloat64
		for _, f := range []FieldPlan{FieldDefend, FieldBalanced, FieldAttack} {
			if r := cell(m, a, f).Runs; r < bestRuns {
				best, bestRuns = f, r
			}
		}
		return best
	}
	for _, c := range m {
		t.Logf("%-8s vs %-8s field: %.1f runs, %.2f wkts", c.Approach, c.Field, c.Runs, c.Wickets)
	}
	// The cycle: attack -> (defend field) -> defend -> (attack field) -> attack.
	if got := bestField(ApproachAttack); got != FieldDefend {
		t.Errorf("best field vs attacking batting = %s, want defend", got)
	}
	if got := bestBat(FieldDefend); got != ApproachDefend {
		t.Errorf("best batting vs defensive field = %s, want defend", got)
	}
	if got := bestField(ApproachDefend); got != FieldAttack {
		t.Errorf("best field vs defensive batting = %s, want attack", got)
	}
	if got := bestBat(FieldAttack); got != ApproachAttack {
		t.Errorf("best batting vs attacking field = %s, want attack", got)
	}
	// The engine's best replies (the bot's read, read credit, the captain's
	// read bonus) are the table's, Balanced included: since Working the gaps,
	// Protect the rope is the worst field against Balanced batting.
	for _, a := range []Approach{ApproachDefend, ApproachBalanced, ApproachAttack} {
		if BestFieldVs(a) != bestField(a) {
			t.Errorf("BestFieldVs(%s) = %s, the table's best field is %s", a, BestFieldVs(a), bestField(a))
		}
	}
	for _, f := range []FieldPlan{FieldDefend, FieldBalanced, FieldAttack} {
		if BestApproachVs(f) != bestBat(f) {
			t.Errorf("BestApproachVs(%s) = %s, the table's best approach is %s", f, BestApproachVs(f), bestBat(f))
		}
	}
	// Balanced batting is the safe hedge: its worst case beats the others' worst case.
	worst := func(a Approach) float64 {
		w := math.MaxFloat64
		for _, f := range []FieldPlan{FieldDefend, FieldBalanced, FieldAttack} {
			w = math.Min(w, cell(m, a, f).Runs)
		}
		return w
	}
	if !(worst(ApproachBalanced) > worst(ApproachAttack) && worst(ApproachBalanced) > worst(ApproachDefend)) {
		t.Errorf("balanced should have the best worst case: bal=%.1f att=%.1f def=%.1f",
			worst(ApproachBalanced), worst(ApproachAttack), worst(ApproachDefend))
	}
	// Par is not checked here: since Phase 3 Balanced is the low-risk call
	// and scores below par against Balanced (design 5), and a fixed plan
	// for the whole innings is not how captains play. TestPitchPar holds
	// each pitch's par to what captains' calls actually score.
}

// A weaker side that reads the opponent's plan should win far more often than
// one that doesn't, while a much stronger side should still be favoured.
func TestCounterPlanHelpsUnderdog(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	steady := Tactics{
		BatApproach: []Approach{ApproachBalanced, ApproachBalanced, ApproachAttack},
		FieldPlan:   []FieldPlan{FieldAttack, FieldBalanced, FieldBalanced, FieldBalanced, FieldDefend},
	}
	counter := Tactics{
		BatApproach: []Approach{ApproachAttack, ApproachAttack, ApproachDefend},
		FieldPlan:   []FieldPlan{FieldDefend, FieldDefend, FieldDefend, FieldDefend, FieldDefend},
	}
	rate := func(weakPlan Tactics, gap int) float64 {
		strong := makeXI("s", gap)
		strong.Tactics = steady
		weak := makeXI("w", 0)
		weak.Tactics = weakPlan
		wins, n := 0, 10000 // the counter plan sits near 48%: fewer matches can cross 50% by luck
		for i := 0; i < n; i++ {
			r, err := Simulate(int64(50000+i), weak, strong, TossResult{})
			if err != nil {
				t.Fatal(err)
			}
			if r.Winner == "home" {
				wins++
			}
		}
		return float64(wins) / float64(n)
	}
	balanced := Tactics{
		BatApproach: []Approach{ApproachBalanced, ApproachBalanced, ApproachBalanced},
		FieldPlan:   []FieldPlan{FieldBalanced, FieldBalanced, FieldBalanced, FieldBalanced, FieldBalanced},
	}
	plain, smart := rate(balanced, underdogGap), rate(counter, underdogGap)
	t.Logf("weak vs +6: balanced plan %.1f%%, counter plan %.1f%%", plain*100, smart*100)
	if smart-plain < 0.10 {
		t.Errorf("counter plan should add at least 10pp for the underdog (got %.1f -> %.1f)", plain*100, smart*100)
	}
	if smart >= 0.5 {
		t.Errorf("a stronger side should still be favoured (underdog won %.1f%%)", smart*100)
	}
}

// Documented par scores must match what the engine actually produces.
// The limit is 3 runs for now: every pitch scores 1.5 to 2.5 runs above its
// documented par (balanced measured 47.5 before over-by-over play, 47.6
// after), so 2.5 sat on the edge of sampling noise. The Phase 3 retune
// recalibrates every par; tighten this back to 2.5 then.
func TestPitchPar(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, p := range Pitches {
		if p.Par < 41 || p.Par > 53 {
			t.Errorf("%s: par %d, want 41 to 53 (design section 5)", p.Code, p.Par)
		}
		got := PitchPar(p.Code, 3000)
		t.Logf("%-8s par %d, measured %.1f", p.Code, p.Par, got)
		if math.Abs(got-float64(p.Par)) > 2.5 {
			t.Errorf("%s: documented par %d but measured %.1f", p.Code, p.Par, got)
		}
	}
}

func TestPitchForSeedIsStableAndVaried(t *testing.T) {
	seen := map[Pitch]int{}
	for i := int64(0); i < 1000; i++ {
		p := PitchForSeed(i * 7919)
		if PitchForSeed(i*7919) != p {
			t.Fatal("pitch must be deterministic")
		}
		seen[p]++
	}
	if len(seen) != len(Pitches) {
		t.Fatalf("expected all %d pitches, saw %v", len(Pitches), seen)
	}
	if seen[PitchBalanced] < seen[PitchGreen] {
		t.Errorf("balanced should be the most common pitch: %v", seen)
	}
}

func TestComputeBallFactors(t *testing.T) {
	weak := Odds(OddsRequest{BatterRating: 75, BatterVs: 50, BowlerRating: 75, BowlType: BowlSpin, Pressure: 4, Approach: ApproachAttack, Field: FieldDefend, Over: 2})
	names := map[string]bool{}
	for _, f := range weak.Factors {
		names[f.Name] = true
	}
	for _, want := range []string{"Batting: attack", "Field: defend", "Holing out", "Matchup: weak vs spin", "Pressure"} {
		if !names[want] {
			t.Errorf("missing factor %q in %v", want, weak.Factors)
		}
	}
	base := Odds(OddsRequest{BatterRating: 75, BowlerRating: 75, BowlType: BowlSpin, Over: 2})
	if weak.WicketChance <= base.WicketChance {
		t.Errorf("weakness+pressure+holing out should raise wicket chance: %.3f vs %.3f", weak.WicketChance, base.WicketChance)
	}
	sum := 0.0
	for _, p := range base.Odds {
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("odds should sum to 1, got %f", sum)
	}
}

func TestSkillShiftFlattens(t *testing.T) {
	if SkillShift(0) != 0 || SkillShift(10) <= 0 || SkillShift(-10) >= 0 {
		t.Fatal("shift must follow the sign of the gap")
	}
	// Doubling a big gap should add much less than double the shift.
	if s20, s40 := SkillShift(20), SkillShift(40); s40 >= 2*s20 {
		t.Errorf("curve should flatten: shift(20)=%d shift(40)=%d", s20, s40)
	}
}

func TestValidateTactics(t *testing.T) {
	if err := ValidateTactics(Tactics{BatApproach: []Approach{"attack", "defend", "balanced"}, FieldPlan: []FieldPlan{"attack"}}); err != nil {
		t.Fatal(err)
	}
	if ValidateTactics(Tactics{BatApproach: []Approach{"yolo"}}) == nil {
		t.Error("unknown approach should fail")
	}
	if ValidateTactics(Tactics{FieldPlan: make([]FieldPlan, 6)}) == nil {
		t.Error("6 overs of field plan should fail")
	}
}

// Every game plan must have an answer: no bowling plan holds every batting
// plan down, and no batting plan scores well against every bowling plan.
func TestPlanBalance(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	var bat, bowl []BreakCall
	for _, d := range BreakCalls {
		if d.Side == "bat" {
			bat = append(bat, d.Code)
		} else {
			bowl = append(bowl, d.Code)
		}
	}
	const n = 800
	runs := map[[2]BreakCall]float64{}
	for _, a := range bat {
		for _, b := range bowl {
			h, w := makeXI("h", 0), makeXI("a", 0)
			h.BatPlan, w.BowlPlan = a, b
			total := 0
			for i := 0; i < n; i++ {
				fi, err := SimulateFirstInnings(int64(70000+i), h, w, TossResult{WinnerSide: "home", Decision: "bat"})
				if err != nil {
					t.Fatal(err)
				}
				total += fi.Innings.Runs
			}
			runs[[2]BreakCall{a, b}] = float64(total) / n
		}
	}
	// Judge against the average of the table: plan-vs-plan games run a little
	// above the AI-vs-AI par.
	par := 0.0
	for _, v := range runs {
		par += v
	}
	par /= float64(len(runs))
	t.Logf("average %.1f", par)
	for _, b := range bowl {
		worst := 0.0
		for _, a := range bat {
			worst = math.Max(worst, runs[[2]BreakCall{a, b}])
		}
		t.Logf("bowling %-18s worst case %.1f", b, worst)
		if d, _ := BreakCallByCode(b); d.Mode == ModeRead {
			continue // adaptive: it reads the batters, so it has no fixed weakness
		}
		if worst < par+0.5 {
			t.Errorf("bowling plan %s is safe against every batting plan (worst %.1f, average %.1f)", b, worst, par)
		}
	}
	for _, a := range bat {
		best := 1e9
		for _, b := range bowl {
			best = math.Min(best, runs[[2]BreakCall{a, b}])
		}
		t.Logf("batting %-18s held to %.1f at best", a, best)
		if d, _ := BreakCallByCode(a); d.Mode == ModeRead {
			continue
		}
		if best > par-0.5 {
			t.Errorf("batting plan %s scores well against every bowling plan (held to %.1f at best, average %.1f)", a, best, par)
		}
	}
}

// shapeTotals is a whole first innings counted up: runs, dismissals, sixes,
// and dot balls plus singles.
type shapeTotals struct{ runs, outs, sixes, dotsOnes float64 }

// approachTotals plays n first innings of reference sides on a balanced
// pitch, the batting side calling a every over and the field balanced.
func approachTotals(t *testing.T, a Approach, n int) shapeTotals {
	t.Helper()
	var tot shapeTotals
	for i := 0; i < n; i++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		st := mustInnings(t, firstInningsSetup(int64(90000+i)), bat, bowl)
		for !st.Done() {
			for _, ev := range playOver(t, st, bat, bowl, OverInput{Bat: &SideCall{Approach: a}, Bowl: &SideCall{Field: FieldBalanced}}) {
				if ev.Dismissal != nil {
					tot.outs++
				}
				switch ev.Outcome {
				case OutcomeSix:
					tot.sixes++
				case OutcomeDot, OutcomeOne:
					tot.dotsOnes++
				}
			}
		}
		tot.runs += float64(st.Runs)
	}
	return tot
}

// TestApproachShapes: each approach against Balanced has the shape the
// research measured for real batters (design section 5).
func TestApproachShapes(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	const n = 3000
	bal := approachTotals(t, ApproachBalanced, n)
	change := func(x, base float64) float64 { return 100 * (x - base) / base }
	check := func(name string, got, lo, hi float64) {
		t.Logf("%-28s %+6.1f%% (want %+.0f to %+.0f)", name, got, lo, hi)
		if got < lo || got > hi {
			t.Errorf("%s %+.1f%%, want %+.0f%% to %+.0f%%", name, got, lo, hi)
		}
	}
	t.Logf("Balanced: %.1f runs, %.2f out, %.2f sixes, %.1f dots+singles an innings", bal.runs/n, bal.outs/n, bal.sixes/n, bal.dotsOnes/n)
	safe := approachTotals(t, ApproachDefend, n)
	check("Play safe dismissals", change(safe.outs, bal.outs), -35, -25)
	check("Play safe sixes", change(safe.sixes, bal.sixes), -20, -10)
	check("Play safe dots and singles", change(safe.dotsOnes, bal.dotsOnes), 5, 10)
	check("Play safe runs", change(safe.runs, bal.runs), -6, -1)
	big := approachTotals(t, ApproachAttack, n)
	check("Go big runs", change(big.runs, bal.runs), 20, 30)
	check("Go big dismissals", change(big.outs, bal.outs), 35, 55)
}

// Review Focus 3: a free hit can't take a wicket whatever the calls, and in
// the powerplay Protect the rope adds exactly half its table.
func TestFreeHitAndPowerplayAfterRetune(t *testing.T) {
	for _, a := range OverGameApproaches {
		for _, f := range OverGameFields {
			for _, over := range []int{0, 2, 4} {
				in, _ := neutralBall(over)
				in.Approach, in.Field, in.FreeHit = a, f, true
				if w := wicketWeight(in); w != 0 {
					t.Errorf("free hit, over %d, %s vs %s: wicket weight %d", over+1, a, f, w)
				}
			}
		}
	}
	in, _ := neutralBall(0)
	in.Field = FieldDefend
	want := halve(FieldEffects[FieldDefend])
	found := false
	for _, fct := range ComputeBall(in).Factors {
		if fct.Name == "Field: "+string(FieldDefend) {
			found = true
			if fct.Effect != want {
				t.Errorf("powerplay Protect the rope adds %+v, want half its table %+v", fct.Effect, want)
			}
		}
	}
	if !found {
		t.Error("powerplay ball with Protect the rope has no field factor")
	}
}
