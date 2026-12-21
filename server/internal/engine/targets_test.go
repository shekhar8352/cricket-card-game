package engine

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"strconv"
	"testing"
)

// TestPhase3Targets checks the design's section 9 targets for how much the
// calls matter against how much the cards matter. Slow, so it runs only
// with ENGINE_REPORT=1 (ENGINE_REPORT_N sets the matches per row, default
// 6000):
//
//	ENGINE_REPORT=1 go test ./internal/engine -run TestPhase3Targets -v -timeout 30m
func TestPhase3Targets(t *testing.T) {
	if os.Getenv("ENGINE_REPORT") == "" {
		t.Skip("set ENGINE_REPORT=1 to check the section 9 targets")
	}
	n := 6000
	if v, err := strconv.Atoi(os.Getenv("ENGINE_REPORT_N")); err == nil && v > 0 {
		n = v
	}
	check := func(name string, got, lo, hi float64) {
		t.Logf("%-58s %6.2f (want %g to %g)", name, got, lo, hi)
		if got < lo || got > hi {
			t.Errorf("%s: %.2f, want %g to %g", name, got, lo, hi)
		}
	}

	// Both captains decide every over, no fixed plans: the fair flow the
	// read rows below are played in (the bot flow gives home about 58% at
	// +0 from its plans, see docs/research/baseline-measurements.md).
	gaps := []int{0, 2, 4, 6, 8, 10, 12, 15}
	ratingWin := map[int]float64{}
	for _, g := range gaps {
		ratingWin[g] = homeWinRate(t, n, 100000, func(seed int64) (MatchResult, error) {
			r, _, _, err := playCalls(seed, makeXI("h", g), makeXI("a", 0), nil)
			return r, err
		})
		t.Logf("home +%-2d attribute points, both sides on auto: home wins %5.1f%%", g, ratingWin[g]*100)
	}
	check("+2 attribute points, both on auto: stronger side wins %", ratingWin[2]*100, 56, 62)
	check("+10 attribute points, both on auto: stronger side wins %", ratingWin[10]*100, 75, 100)

	m := StrategyMatrix(3000)
	read := homeWinRate(t, n, 300000, func(seed int64) (MatchResult, error) {
		return readFlow(seed, makeXI("h", 0), makeXI("a", 0), "read", m)
	})
	balanced := homeWinRate(t, n, 300000, func(seed int64) (MatchResult, error) {
		return readFlow(seed, makeXI("h", 0), makeXI("a", 0), "balanced", m)
	})
	t.Logf("equal sides: perfect reads %5.1f%%, always balanced %5.1f%%", read*100, balanced*100)
	check("perfect reads vs always balanced, points", (read-balanced)*100, 30, 35)
	check("attribute edge perfect reads are worth", ratingEquivalent(ratingWin, gaps, read-balanced+0.5), 8, 10)

	shareRead := homeWinRate(t, n, 600000, func(seed int64) (MatchResult, error) {
		r, _, _, err := playCalls(seed, makeXI("h", 0), makeXI("a", 0), botReads(BotReadShare))
		return r, err
	})
	check("every call left to the captain, bot reads BotReadShare: %", shareRead*100, 40, 45)

	// Phase 3b: tactic cards, momentum, reviews.
	cardWins := 0.0
	for i := 0; i < n; i++ {
		cardSide := map[bool]string{true: "home", false: "away"}[i%2 == 0]
		r, _, _, err := playCalls(int64(700000+i), makeXI("h", 0), makeXI("a", 0), withoutCards(cardSide))
		if err != nil {
			t.Fatal(err)
		}
		switch r.Winner {
		case cardSide:
			cardWins++
		case "tie":
			cardWins += 0.5
		}
	}
	check("equal sides, both on auto: the side playing cards wins %", cardWins/float64(n)*100, 54, 58)

	charged := 0
	for i := 0; i < n; i++ {
		seed := int64(800000 + i)
		rng := rand.New(rand.NewSource(seed * 31))
		home, away := withMasterstroke(makeXI("h", 0), catalogueMove(rng)), withMasterstroke(makeXI("a", 0), catalogueMove(rng))
		r, _, _, err := playCalls(seed, home, away, nil)
		if err != nil {
			t.Fatal(err)
		}
		hit := false
		for _, inn := range r.Innings {
			for _, c := range inn.Calls {
				hit = hit || c.Charged != ""
			}
		}
		if hit {
			charged++
		}
	}
	check("catalogue captains on auto: momentum charges a move, % of matches", float64(charged)/float64(n)*100, 40, 60)

	offers := map[bool]int{} // on-field out (the batting side's offer) or not
	reviewed, overturned := 0, 0
	var with, without [2]int // wickets, legal balls
	for i := 0; i < n; i++ {
		seed := int64(900000 + i)
		r, _, _, err := playCallsWith(seed, makeXI("h", 0), makeXI("a", 0), nil,
			func(st *InningsState, bat, bowl Lineup, p *ReviewPrompt) bool {
				offers[p.OnFieldOut]++
				return st.AutoReview(bat, bowl)
			},
			func(ev BallEvent) {
				if ev.Review != nil && ev.Review.Reviewed {
					reviewed++
					if ev.Review.Overturned {
						overturned++
					}
				}
			})
		if err != nil {
			t.Fatal(err)
		}
		r0, _, _, err := playCallsWith(seed, makeXI("h", 0), makeXI("a", 0), nil,
			func(*InningsState, Lineup, Lineup, *ReviewPrompt) bool { return false }, nil)
		if err != nil {
			t.Fatal(err)
		}
		for k := range r.Innings {
			with[0], with[1] = with[0]+r.Innings[k].Wickets, with[1]+r.Innings[k].Balls
			without[0], without[1] = without[0]+r0.Innings[k].Wickets, without[1]+r0.Innings[k].Balls
		}
	}
	innings := float64(2 * n)
	t.Logf("review offers per innings: batting side %.2f, bowling side %.2f; %d reviews, %d overturned",
		float64(offers[true])/innings, float64(offers[false])/innings, reviewed, overturned)
	// 0.6, not the plan's 0.7: more dot-ball appeals would push the
	// powerplay's wickets up against the death's (TestBallRates) and pull the
	// chase's last over away from the over game (user's call, 2026-12-20).
	check("review offers per side per innings", float64(offers[true]+offers[false])/(2*innings), 0.6, 1.3)
	check("captain reviews that succeed %", float64(overturned)/float64(max(1, reviewed))*100, 35, 45)
	rate := func(w [2]int) float64 { return float64(w[0]) / float64(w[1]) }
	check("wickets per ball, captains reviewing vs no review taken, % change", (rate(with)/rate(without)-1)*100, -5, 5)
}

// catalogueMoves counts the player catalogue's masterstrokes (172 players,
// seedcatalog, 2026-12-21). The charge rate depends on the captains' moves,
// and makeXI's captains both have Steady hands.
var catalogueMoves = []struct {
	code string
	n    int
}{{"all_out_attack", 54}, {"steady_hands", 52}, {"wildcard", 27}, {"trap_set", 21}, {"spin_web", 7}, {"pace_barrage", 4},
	{"all_guns", 3}, {"chase_master", 1}, {"ice_veins", 1}, {"patient_trap", 1}, {"pull_party", 1}}

func catalogueMove(rng *rand.Rand) string {
	total := 0
	for _, m := range catalogueMoves {
		total += m.n
	}
	k := rng.Intn(total)
	for _, m := range catalogueMoves {
		if k -= m.n; k < 0 {
			return m.code
		}
	}
	return ""
}

// withoutCards leaves both sides' calls to their captains, but the side
// that isn't cardSide never plays a tactic card.
func withoutCards(cardSide string) func(st *InningsState, bat, bowl Lineup, homeBats bool) OverInput {
	return func(st *InningsState, bat, bowl Lineup, homeBats bool) OverInput {
		if (cardSide == "home") == homeBats {
			c := st.AutoCall(bat, bowl, "bowl")
			c.Card = ""
			return OverInput{Bowl: &c}
		}
		c := st.AutoCall(bat, bowl, "bat")
		c.Card = ""
		return OverInput{Bat: &c}
	}
}

// TestBallRates: balanced plans between reference sides give the shape of
// real short-format cricket (design section 5).
func TestBallRates(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	const n = 3000
	var legal, ones, fours, sixes float64
	var phaseBalls, phaseRuns, phaseOuts [NumPhases]float64
	for i := 0; i < n; i++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		st := mustInnings(t, firstInningsSetup(int64(110000+i)), bat, bowl)
		for !st.Done() {
			for _, ev := range playOver(t, st, bat, bowl, OverInput{Bat: &SideCall{Approach: ApproachBalanced}, Bowl: &SideCall{Field: FieldBalanced}}) {
				ph := PhaseOf(ev.Over)
				phaseRuns[ph] += float64(ev.Runs)
				if ev.Dismissal != nil {
					phaseOuts[ph]++
				}
				if !ev.Legal {
					continue
				}
				legal++
				phaseBalls[ph]++
				switch ev.Outcome {
				case OutcomeOne:
					ones++
				case OutcomeFour:
					fours++
				case OutcomeSix:
					sixes++
				}
			}
		}
	}
	per100 := func(x float64) float64 { return 100 * x / legal }
	rate := func(x [NumPhases]float64, ph int) float64 { return x[ph] / phaseBalls[ph] }
	t.Logf("per 100 legal balls: %.1f singles, %.1f fours, %.1f sixes", per100(ones), per100(fours), per100(sixes))
	for ph := 0; ph < NumPhases; ph++ {
		t.Logf("%-22s %.3f runs and %.4f wickets a ball", PhaseNames[ph], rate(phaseRuns, ph), rate(phaseOuts, ph))
	}
	if s := per100(ones); s < 37 || s > 45 {
		t.Errorf("singles %.1f per 100 legal balls, want 37 to 45", s)
	}
	if s := per100(sixes); s < 3 || s > 6 {
		t.Errorf("sixes %.1f per 100 legal balls, want 3 to 6", s)
	}
	if r := rate(phaseOuts, PhaseDeath) / rate(phaseOuts, PhasePowerplay); r < 1.7 {
		t.Errorf("death wickets a ball %.2f × the powerplay's, want at least 1.7", r)
	}
	if r := 100 * (rate(phaseRuns, PhaseDeath)/rate(phaseRuns, PhasePowerplay) - 1); r < 13 || r > 19 {
		t.Errorf("death runs a ball %+.1f%% on the powerplay's, want +13 to +19%%", r)
	}
}

// reasonStates are 24 over calls across both innings: {innings, over,
// wickets down, vs par} for reasonState.
var reasonStates = [][4]int{
	{0, 0, 0, 0}, {0, 1, 1, 1}, {0, 1, 2, -1}, {0, 2, 1, 0}, {0, 2, 3, -1}, {0, 3, 2, 1},
	{0, 3, 4, 0}, {0, 4, 1, 1}, {0, 4, 3, 0}, {0, 4, 5, -1}, {0, 2, 0, 1}, {0, 3, 1, -1},
	{1, 0, 0, 0}, {1, 1, 1, -1}, {1, 1, 0, 1}, {1, 2, 2, 0}, {1, 2, 4, -1}, {1, 3, 1, 1},
	{1, 3, 3, 0}, {1, 3, 5, -1}, {1, 4, 2, 0}, {1, 4, 4, 1}, {1, 4, 1, -1}, {1, 2, 1, 1},
}

// reasonState is an over call in a fixed match state: innings 0 or 1, the
// over (0-4), wickets down, and the batting side ahead (+1), level (0) or
// behind (-1) of the par rate.
func reasonState(t *testing.T, innings, over, down, vsPar int) (*InningsState, Lineup, Lineup) {
	t.Helper()
	par := float64(PitchByCode(PitchBalanced).Par)
	scale := map[int]float64{1: 1.25, 0: 1, -1: 0.78}[vsPar]
	if innings == 0 {
		st, bat, bowl := overGameState(t, 0, over, down, 0)
		st.Runs = int(math.Round(par * float64(over) / float64(OversPerInnings) * scale))
		return st, bat, bowl
	}
	// In a chase, ahead means needing less than par from here.
	left := par * float64(OversPerInnings-over) / float64(OversPerInnings)
	need := max(1, int(math.Round(left/scale)))
	return overGameState(t, 1, over, down, need)
}

// TestBalancedHasAReason: Balanced batting is the right call in some states
// ("today's table never uses Balanced: a mix of Play safe and Go big always
// does at least as well", design 5), and in most states the safe mix is not
// close to one third each (design 7).
func TestBalancedHasAReason(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	states := reasonStates
	balancedUsed, notEven := 0, 0
	nearThird := func(p [3]float64) bool {
		for _, x := range p {
			if math.Abs(x-1.0/3) > 0.08 {
				return false
			}
		}
		return true
	}
	for _, c := range states {
		st, bat, bowl := reasonState(t, c[0], c[1], c[2], c[3])
		v, err := st.OverGame(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		bm, fm, val := SafeMix(v)
		t.Logf("innings %d over %d, %d down, vs par %+d: bat %.2f/%.2f/%.2f field %.2f/%.2f/%.2f, value %.3f; cells %.3f",
			c[0]+1, c[1]+1, c[2], c[3], bm[0], bm[1], bm[2], fm[0], fm[1], fm[2], val, v)
		if bm[1] >= 0.2 {
			balancedUsed++
		}
		if !nearThird(bm) && !nearThird(fm) {
			notEven++
		}
	}
	t.Logf("Balanced batting at 0.2+ in %d of %d states; safe mix not near a third each in %d", balancedUsed, len(states), notEven)
	if balancedUsed < 3 {
		t.Errorf("Balanced batting is at 0.2+ of the safe mix in %d states, want at least 3", balancedUsed)
	}
	if notEven < 16 {
		t.Errorf("safe mix is away from a third each in %d states, want at least 16", notEven)
	}
}

// Review Focus 4: an older match resumes its second innings from the first
// innings the server stored as JSON. The first innings comes back exactly
// as stored, and the match finishes.
func TestSecondInningsFromStoredFirstInnings(t *testing.T) {
	home, away := makeXI("h", 0), makeXI("a", 0)
	for seed := int64(1); seed <= 20; seed++ {
		fi, err := SimulateFirstInnings(seed, home, away, TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		stored, err := json.Marshal(fi)
		if err != nil {
			t.Fatal(err)
		}
		var loaded FirstInnings
		if err := json.Unmarshal(stored, &loaded); err != nil {
			t.Fatal(err)
		}
		res, err := SimulateSecondInnings(seed, home, away, loaded, CallCaptain, CallCaptain)
		if err != nil {
			t.Fatal(err)
		}
		if a, b := mustJSONString(t, res.Innings[0]), mustJSONString(t, fi.Innings); a != b {
			t.Fatalf("seed %d: first innings changed on resume", seed)
		}
		if a, b := mustJSONString(t, res.Balls[:len(fi.Balls)]), mustJSONString(t, fi.Balls); a != b {
			t.Fatalf("seed %d: first-innings balls changed on resume", seed)
		}
		if res.Winner != "home" && res.Winner != "away" && res.Winner != "tie" {
			t.Fatalf("seed %d: no result (%q)", seed, res.Winner)
		}
	}
}
