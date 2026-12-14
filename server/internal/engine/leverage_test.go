package engine

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestDecisionLeverage prints a report of how much a player's decisions move
// the result compared with card ratings, and how long a match takes to watch.
// It measures only; it never fails. Run it with:
//
//	ENGINE_REPORT=1 go test ./internal/engine -run TestDecisionLeverage -v
//
// ENGINE_REPORT_N sets the matches per row (default 2000).
func TestDecisionLeverage(t *testing.T) {
	if os.Getenv("ENGINE_REPORT") == "" {
		t.Skip("set ENGINE_REPORT=1 to print the decision-leverage report")
	}
	n := 2000
	if v, err := strconv.Atoi(os.Getenv("ENGINE_REPORT_N")); err == nil && v > 0 {
		n = v
	}
	var out strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
	p("Decision leverage report (%d matches per row, equal sides unless stated)", n)

	// 1. Ratings: how much is a card-rating edge worth when both captains decide everything?
	p("\n## 1. Rating edge, every call left to the captains")
	gaps := []int{0, 2, 4, 6, 8, 10, 15}
	ratingWin := map[int]float64{}
	for _, g := range gaps {
		ratingWin[g] = homeWinRate(t, n, 100000, func(seed int64) (MatchResult, error) {
			return botFlow(seed, makeXI("h", g), makeXI("a", 0), "", "")
		})
		p("home +%-2d attribute points: home wins %5.1f%%", g, ratingWin[g]*100)
	}

	// 2. Game plans as they exist today: pre-match plans plus the break call.
	p("\n## 2. Today's game plans (home picks, bot captain picks its own)")
	type row struct {
		bat, bowl BreakCall
		win       float64
	}
	var bats, bowls []BreakCall
	bats, bowls = append(bats, CallCaptain), append(bowls, CallCaptain)
	for _, d := range BreakCalls {
		if d.Side == "bat" {
			bats = append(bats, d.Code)
		} else {
			bowls = append(bowls, d.Code)
		}
	}
	var rows []row
	for _, b := range bats {
		for _, w := range bowls {
			win := homeWinRate(t, n, 200000, func(seed int64) (MatchResult, error) {
				return botFlow(seed, makeXI("h", 0), makeXI("a", 0), b, w)
			})
			rows = append(rows, row{b, w, win})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].win > rows[j].win })
	base := 0.0
	for _, r := range rows {
		if r.bat == CallCaptain && r.bowl == CallCaptain {
			base = r.win
		}
	}
	p("captain decides everything: %5.1f%%", base*100)
	for i, r := range rows {
		if i < 5 || i >= len(rows)-5 {
			p("%-2d bat %-16s bowl %-18s %5.1f%%", i+1, r.bat, r.bowl, r.win*100)
		}
	}
	p("best plan pair vs worst: %+.1f points of win chance (%d pairs)", (rows[0].win-rows[len(rows)-1].win)*100, len(rows))
	p("best plan pair vs captain: %+.1f points", (rows[0].win-base)*100)

	// 3. Per-over reads: the most a call every over could be worth with
	// today's numbers. The bot's calls are drawn at random each match (one
	// approach per phase, one field per phase); home answers each with the
	// best reply (it reads the bot perfectly), the worst reply, always
	// balanced, or at random.
	p("\n## 3. A call every over, with today's numbers")
	m := StrategyMatrix(3000)
	p("runs per innings, approach (rows) vs field (columns): defend / balanced / attack")
	for _, a := range []Approach{ApproachDefend, ApproachBalanced, ApproachAttack} {
		p("  %-8s %5.1f %5.1f %5.1f", a, cell(m, a, FieldDefend).Runs, cell(m, a, FieldBalanced).Runs, cell(m, a, FieldAttack).Runs)
	}
	modes := []string{"read", "balanced", "random", "misread"}
	readWin := map[string]float64{}
	for _, mode := range modes {
		readWin[mode] = homeWinRate(t, n, 300000, func(seed int64) (MatchResult, error) {
			return readFlow(seed, makeXI("h", 0), makeXI("a", 0), mode, m)
		})
	}
	for _, mode := range modes {
		p("home %-8s every over: %5.1f%%", mode, readWin[mode]*100)
	}
	under := map[string]float64{}
	for _, mode := range []string{"read", "balanced"} {
		under[mode] = homeWinRate(t, n, 400000, func(seed int64) (MatchResult, error) {
			return readFlow(seed, makeXI("h", 0), makeXI("a", underdogGap), mode, m)
		})
		p("home %d points weaker, %-8s every over: %5.1f%%", underdogGap, mode, under[mode]*100)
	}
	p("reading every over is worth about %.0f attribute points (vs balanced)", ratingEquivalent(ratingWin, gaps, readWin["read"]-readWin["balanced"]+0.5))

	// 4. Watching time and drama, captains deciding.
	p("\n## 4. Match length and drama (today's playback timings)")
	var secs, events, lastOverAlive, close, firstSum, firstSq float64
	for i := 0; i < n; i++ {
		r, err := botFlow(int64(500000+i), makeXI("h", 0), makeXI("a", 0), "", "")
		if err != nil {
			t.Fatal(err)
		}
		secs += playbackSeconds(r.Balls, 1500)
		events += float64(len(r.Balls))
		for _, b := range r.Balls {
			if b.Innings == 1 && b.Over == OversPerInnings-1 {
				lastOverAlive++
				break
			}
		}
		a, b := r.Innings[0], r.Innings[1]
		if abs(a.Runs-b.Runs) <= 6 || (b.Runs > a.Runs && MaxWickets-b.Wickets <= 2) {
			close++
		}
		firstSum += float64(a.Runs)
		firstSq += float64(a.Runs * a.Runs)
	}
	fn := float64(n)
	mean := firstSum / fn
	p("balls shown per match: %.1f", events/fn)
	p("playback at 1x: %.0f s (%.1f min); at 2x: %.0f s", secs/fn, secs/fn/60, secs/fn/2)
	p("chase still alive going into the last over: %.0f%%", lastOverAlive/fn*100)
	p("close finish (<=6 runs or <=2 wickets): %.0f%%", close/fn*100)
	p("first-innings total: mean %.1f, sd %.1f", mean, math.Sqrt(firstSq/fn-mean*mean))
	p("player decisions today: lineup and plans before the match, one call at the break (Super Over picks on a tie)")

	t.Log("\n" + out.String())
}

// botFlow plays a match the way the server does against a bot: the away
// captain picks its own plans; home uses the given plans ("" = captain).
func botFlow(seed int64, home, away Lineup, homeBat, homeBowl BreakCall) (MatchResult, error) {
	away.BatPlan, away.BowlPlan = AutoPlans(seed, away)
	home.BatPlan, home.BowlPlan = homeBat, homeBowl
	fi, err := SimulateFirstInnings(seed, home, away, TossResult{})
	if err != nil {
		return MatchResult{}, err
	}
	homeCall := homeBowl
	if fi.RoleOf("home") == "chase" {
		homeCall = homeBat
	}
	if homeCall == "" {
		homeCall = CallCaptain
	}
	res, err := SimulateSecondInnings(seed, home, away, fi, homeCall, AutoBreakCall(seed, away, fi, "away"))
	if err != nil || res.Winner != "tie" {
		return res, err
	}
	return SimulateSuperOver(seed, home, away, res, AutoSuperOverPicks(home), AutoSuperOverPicks(away))
}

// readFlow fixes both sides' calls for every over. The bot draws one
// approach and one field per phase at random; home replies per mode.
func readFlow(seed int64, home, away Lineup, mode string, m []MatrixCell) (MatchResult, error) {
	rng := rand.New(rand.NewSource(seed ^ 0x5bd1e995))
	apps := []Approach{ApproachDefend, ApproachBalanced, ApproachAttack}
	flds := []FieldPlan{FieldDefend, FieldBalanced, FieldAttack}
	var botApp, homeApp [NumPhases]Approach
	var botFieldPhase [NumPhases]FieldPlan
	var botField, homeField [OversPerInnings]FieldPlan
	for ph := 0; ph < NumPhases; ph++ {
		botApp[ph] = apps[rng.Intn(3)]
		botFieldPhase[ph] = flds[rng.Intn(3)]
	}
	reply := func(f FieldPlan) Approach {
		switch mode {
		case "balanced":
			return ApproachBalanced
		case "random":
			return apps[rng.Intn(3)]
		}
		best, worst := apps[0], apps[0]
		for _, a := range apps {
			if cell(m, a, f).Runs > cell(m, best, f).Runs {
				best = a
			}
			if cell(m, a, f).Runs < cell(m, worst, f).Runs {
				worst = a
			}
		}
		if mode == "misread" {
			return worst
		}
		return best
	}
	field := func(a Approach) FieldPlan {
		switch mode {
		case "balanced":
			return FieldBalanced
		case "random":
			return flds[rng.Intn(3)]
		}
		best, worst := flds[0], flds[0]
		for _, f := range flds {
			if cell(m, a, f).Runs < cell(m, a, best).Runs {
				best = f
			}
			if cell(m, a, f).Runs > cell(m, a, worst).Runs {
				worst = f
			}
		}
		if mode == "misread" {
			return worst
		}
		return best
	}
	for ph := 0; ph < NumPhases; ph++ {
		homeApp[ph] = reply(botFieldPhase[ph])
	}
	for o := 0; o < OversPerInnings; o++ {
		botField[o] = botFieldPhase[PhaseOf(o)]
		homeField[o] = field(botApp[PhaseOf(o)])
	}
	home.Tactics = Tactics{BatApproach: homeApp[:], FieldPlan: homeField[:]}
	away.Tactics = Tactics{BatApproach: botApp[:], FieldPlan: botField[:]}
	return Simulate(seed, home, away, TossResult{})
}

func homeWinRate(t *testing.T, n int, seedBase int64, play func(seed int64) (MatchResult, error)) float64 {
	t.Helper()
	w := 0.0
	for i := 0; i < n; i++ {
		r, err := play(seedBase + int64(i))
		if err != nil {
			t.Fatal(err)
		}
		switch r.Winner {
		case "home":
			w++
		case "tie":
			w += 0.5
		}
	}
	return w / float64(n)
}

// ratingEquivalent finds the attribute edge that gives the same win rate,
// interpolating the rating table.
func ratingEquivalent(win map[int]float64, gaps []int, target float64) float64 {
	for i := 1; i < len(gaps); i++ {
		lo, hi := gaps[i-1], gaps[i]
		if target <= win[hi] {
			span := win[hi] - win[lo]
			if span <= 0 {
				return float64(hi)
			}
			return float64(lo) + float64(hi-lo)*(target-win[lo])/span
		}
	}
	return float64(gaps[len(gaps)-1])
}

// playbackSeconds mirrors the web client's timings (useMatchPlayback).
func playbackSeconds(balls []BallEvent, base float64) float64 {
	total := 0.0
	for i := range balls {
		d := base
		if i > 0 {
			last, next := balls[i-1], balls[i]
			switch {
			case last.Innings != next.Innings:
				d = base * 3.5
			case last.Outcome == OutcomeWicket || last.Outcome == OutcomeSix:
				d = base * 1.7
			case last.Outcome == OutcomeFour || (last.Chance != nil && !last.Chance.Converted):
				d = base * 1.4
			}
		}
		total += d
	}
	return total / 1000
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
