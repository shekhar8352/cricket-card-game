package engine

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestOverWinner(t *testing.T) {
	cases := []struct {
		name                                 string
		runs, wickets                        int
		par                                  float64
		batRead, fieldRead, chaseWon, allOut bool
		want                                 string
	}{
		{"par + 3, no wicket", 12, 0, 9, false, false, false, false, "bat"},
		{"par + 3 with a wicket", 12, 1, 9, false, false, false, false, ""},
		{"par + 3 with a wicket, batting read", 12, 1, 9, true, false, false, false, "bat"},
		{"par + 3 with a wicket, field read", 12, 1, 9, false, true, false, false, "bowl"},
		{"a huge over with two wickets", 21, 2, 9, false, false, false, false, ""},
		{"just short of par + 3", 12, 0, 9.2, false, false, false, false, ""},
		{"par - 3", 6, 0, 9, false, false, false, false, "bowl"},
		{"just above par - 3", 7, 0, 9.5, false, false, false, false, ""},
		{"a wicket", 8, 1, 9, false, false, false, false, ""},
		{"two wickets", 8, 2, 9, false, false, false, false, "bowl"},
		{"batting read", 8, 0, 9, true, false, false, false, "bat"},
		{"field read", 8, 0, 9, false, true, false, false, "bowl"},
		{"both read", 8, 0, 9, true, true, false, false, ""},
		{"big over into the field's read", 14, 0, 9, false, true, false, false, ""},
		{"batting read, a wicket", 10, 1, 9, true, false, false, false, "bat"},
		{"batting read, two wickets", 10, 2, 9, true, false, false, false, ""},
		{"chase won", 5, 0, 5, false, false, true, false, "bat"},
		{"chase won losing two", 5, 2, 5, false, false, true, false, ""},
		{"all out", 9, 1, 9, false, false, false, true, "bowl"},
		{"all out on a batting read", 9, 1, 9, true, false, false, true, ""},
	}
	for _, c := range cases {
		if got := overWinner(c.runs, c.wickets, c.par, c.batRead, c.fieldRead, c.chaseWon, c.allOut); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// overParRate is the over's par: the pitch's par pace batting first, the
// rate still needed (at the over's start) in a chase.
func overParRate(s *InningsState) float64 {
	if s.Target > 0 {
		return float64(s.Target-s.Runs) / float64(s.Overs-s.Over)
	}
	return float64(PitchByCode(s.Pitch).Par) / float64(OversPerInnings)
}

// strokesBy is which sides played a masterstroke in an over.
func strokesBy(s *InningsState, c OverCall) map[string]bool {
	return map[string]bool{
		s.BatSide:  c.MasterstrokeBy == "bat",
		s.BowlSide: c.MasterstrokeBy == "bowl" || c.BowlStroke != "",
	}
}

// checkMomentumOver plays an over and checks the bar against the over's
// result: it moves one step toward the side that won, at most ±Max, and a
// full bar charges that side's masterstroke unless it holds a charge.
func checkMomentumOver(t *testing.T, s *InningsState, bat, bowl Lineup, in OverInput) OverCall {
	t.Helper()
	bar, runs, wkts, par := s.Mem.Bar, s.Runs, s.Wickets, overParRate(s)
	charged := map[string]bool{"home": s.Mem.Charged["home"], "away": s.Mem.Charged["away"]}
	used := map[string]bool{"home": s.Mem.Used["home"], "away": s.Mem.Used["away"]}
	playOver(t, s, bat, bowl, in)
	c := s.Calls[len(s.Calls)-1]
	// A side can take a charge unless it still holds one: a move played in
	// this over that wasn't the side's own use spent the charge.
	canCharge := map[string]bool{}
	for _, side := range []string{"home", "away"} {
		spent := strokesBy(s, c)[side] && used[side] == s.Mem.Used[side]
		canCharge[side] = !charged[side] || spent
	}
	winner := overWinner(s.Runs-runs, s.Wickets-wkts, par, c.BatRead, c.FieldRead,
		s.Target > 0 && s.Runs >= s.Target, s.Wickets >= s.MaxWickets)
	wonBy := map[string]string{"bat": s.BatSide, "bowl": s.BowlSide}[winner]
	if c.WonBy != wonBy {
		t.Fatalf("over %d: won by %q, the over's result says %q", c.Over+1, c.WonBy, wonBy)
	}
	want, chargedBy := bar, ""
	switch wonBy {
	case "home":
		want = min(bar+1, MomentumRule.Max)
	case "away":
		want = max(bar-1, -MomentumRule.Max)
	}
	if want == MomentumRule.Max && canCharge["home"] && wonBy == "home" {
		want, chargedBy = 0, "home"
	}
	if want == -MomentumRule.Max && canCharge["away"] && wonBy == "away" {
		want, chargedBy = 0, "away"
	}
	if c.Momentum != want || s.Mem.Bar != want || c.Charged != chargedBy {
		t.Fatalf("over %d won by %q from %+d: bar %+d (memory %+d) charged %q, want %+d charged %q",
			c.Over+1, wonBy, bar, c.Momentum, s.Mem.Bar, c.Charged, want, chargedBy)
	}
	if chargedBy != "" && !s.Mem.Charged[chargedBy] {
		t.Fatalf("over %d: %s charged, not in memory", c.Over+1, chargedBy)
	}
	return c
}

// playMatchChecked plays both innings with the captains' calls, checking
// every over's momentum, and returns the over calls of each innings.
func playMatchChecked(t *testing.T, seed int64, home, away Lineup) ([]OverCall, []OverCall, *InningsState) {
	t.Helper()
	fi, st, err := StartFirstInnings(seed, home, away, TossResult{})
	if err != nil {
		t.Fatal(err)
	}
	bat, bowl := sideLineup(home, away, fi.FirstSide), sideLineup(home, away, fi.SecondSide)
	for !st.Done() {
		checkMomentumOver(t, st, bat, bowl, OverInput{})
	}
	first := st.Calls
	fi.Close(st, bat, bowl, nil)
	st2, err := StartSecondInnings(seed, home, away, fi, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if st2.Mem.Bar != st.Mem.Bar || fmt.Sprint(st2.Mem.Charged) != fmt.Sprint(st.Mem.Charged) {
		t.Fatalf("seed %d: bar %+d charged %v after the break, %+d %v before", seed, st2.Mem.Bar, st2.Mem.Charged, st.Mem.Bar, st.Mem.Charged)
	}
	for !st2.Done() {
		checkMomentumOver(t, st2, bowl, bat, OverInput{})
	}
	return first, st2.Calls, st2
}

func TestMomentumMovesOneStep(t *testing.T) {
	won, charges := 0, 0
	for seed := int64(1); seed <= 150; seed++ {
		first, second, _ := playMatchChecked(t, seed, makeXI("h", 0), makeXI("a", 0))
		for _, c := range append(first, second...) {
			if c.WonBy != "" {
				won++
			}
			if c.Charged != "" {
				charges++
			}
		}
	}
	if won == 0 || charges == 0 {
		t.Fatalf("150 matches: %d overs won, %d charges", won, charges)
	}
	t.Logf("150 matches: %d overs won, %d charges", won, charges)
}

// readCalls makes the over a read for one side: the batting side reads the
// field (Attack into Balanced), or the field reads the bat (an Attack field
// against Defend).
func readCalls(bat bool) OverInput {
	if bat {
		return OverInput{Bat: &SideCall{Approach: ApproachAttack}, Bowl: &SideCall{Field: FieldBalanced}}
	}
	return OverInput{Bat: &SideCall{Approach: ApproachDefend}, Bowl: &SideCall{Field: FieldAttack}}
}

func TestMomentumCharges(t *testing.T) {
	home := withMasterstroke(makeXI("h", 0), "ice_veins") // a last-over move
	away := makeXI("a", 0)
	for seed := int64(1); seed <= 200; seed++ {
		st := mustInnings(t, firstInningsSetup(seed), home, away)
		if bat, _ := st.StrokeOptions(home, away); bat != "" {
			t.Fatalf("seed %d: Ice in the veins offered in over 1", seed)
		}
		st.Mem.Bar = MomentumRule.Max - 1
		c := checkMomentumOver(t, st, home, away, readCalls(true))
		if c.WonBy != "home" {
			continue
		}
		if c.Charged != "home" || c.Momentum != 0 {
			t.Fatalf("seed %d: a full bar left %+d, charged %q", seed, c.Momentum, c.Charged)
		}
		if bat, _ := st.StrokeOptions(home, away); bat != "ice_veins" {
			t.Fatalf("seed %d: the charged move isn't offered in over 2 (got %q)", seed, bat)
		}
		return
	}
	t.Fatal("no seed's first over went to the batting side")
}

// A charge is one extra use of the masterstroke, whatever its condition.
func TestChargeIsAnExtraUse(t *testing.T) {
	away := makeXI("a", 0)
	play := func(t *testing.T, st *InningsState, home Lineup, stroke bool) {
		t.Helper()
		in := readCalls(true)
		in.Bat.Stroke = stroke
		playOver(t, st, home, away, in)
		if got := st.Calls[len(st.Calls)-1].MasterstrokeBy == "bat"; got != stroke {
			t.Fatalf("over %d: masterstroke played %v, called %v", st.Over, got, stroke)
		}
	}
	offered := func(st *InningsState, home Lineup) string {
		bat, _ := st.StrokeOptions(home, away)
		return bat
	}
	t.Run("a used move comes back", func(t *testing.T) {
		home := withMasterstroke(makeXI("h", 0), "steady_hands") // no condition
		for seed := int64(1); seed <= 200; seed++ {
			st := mustInnings(t, firstInningsSetup(seed), home, away)
			st.Mem.Used["home"], st.Mem.Bar = true, MomentumRule.Max-1
			if got := offered(st, home); got != "" {
				t.Fatalf("a used move with no charge is offered: %q", got)
			}
			c := checkMomentumOver(t, st, home, away, readCalls(true))
			if c.WonBy != "home" {
				continue
			}
			if c.Charged != "home" || c.Momentum != 0 {
				t.Fatalf("seed %d: a full bar left %+d, charged %q", seed, c.Momentum, c.Charged)
			}
			if got := offered(st, home); got != "steady_hands" {
				t.Fatalf("seed %d: the charged move isn't offered (got %q)", seed, got)
			}
			play(t, st, home, true)
			if st.Mem.Charged["home"] || offered(st, home) != "" {
				t.Fatalf("seed %d: the extra use wasn't spent", seed)
			}
			return
		}
		t.Fatal("no seed's first over went to the batting side")
	})
	t.Run("the side's own use goes first", func(t *testing.T) {
		home := withMasterstroke(makeXI("h", 0), "steady_hands")
		st := mustInnings(t, firstInningsSetup(1), home, away)
		st.Mem.Charged["home"] = true
		play(t, st, home, true)
		if !st.Mem.Used["home"] || !st.Mem.Charged["home"] || offered(st, home) != "steady_hands" {
			t.Fatalf("after one play: used %v, charged %v, offered %q", st.Mem.Used, st.Mem.Charged, offered(st, home))
		}
		play(t, st, home, true)
		if st.Mem.Charged["home"] || offered(st, home) != "" {
			t.Fatalf("after two plays: charged %v, offered %q", st.Mem.Charged, offered(st, home))
		}
	})
	t.Run("off its condition, the charge is spent and the own use kept", func(t *testing.T) {
		home := withMasterstroke(makeXI("h", 0), "ice_veins") // the last over only
		for seed := int64(1); seed <= 200; seed++ {
			st := mustInnings(t, firstInningsSetup(seed), home, away)
			st.Mem.Charged["home"] = true
			play(t, st, home, true)
			if st.Mem.Used["home"] || st.Mem.Charged["home"] {
				t.Fatalf("over 1: used %v, charged %v", st.Mem.Used, st.Mem.Charged)
			}
			for !st.Done() && st.Over < st.Overs-1 {
				st.Mem.Bar = 0 // no second charge
				if got := offered(st, home); got != "" {
					t.Fatalf("over %d: offered %q with no charge", st.Over+1, got)
				}
				play(t, st, home, false)
			}
			if st.Done() {
				continue
			}
			if got := offered(st, home); got != "ice_veins" {
				t.Fatalf("seed %d: the last over offers %q", seed, got)
			}
			return
		}
		t.Fatal("no innings reached the last over")
	})
}

func TestMomentumEdges(t *testing.T) {
	t.Run("chase won mid-over", func(t *testing.T) {
		for seed := int64(1); seed <= 400; seed++ {
			bat, bowl := makeXI("a", 0), makeXI("h", 0)
			st := mustInnings(t, chaseSetup(seed, 30), bat, bowl)
			var c OverCall
			for !st.Done() {
				c = checkMomentumOver(t, st, bat, bowl, readCalls(true))
			}
			if st.Runs >= st.Target && st.LegalBalls%BallsPerOver != 0 && c.WonBy == "away" {
				return
			}
		}
		t.Fatal("no chase was won mid-over by the batting side")
	})
	t.Run("all out", func(t *testing.T) {
		for seed := int64(1); seed <= 400; seed++ {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			st := mustInnings(t, firstInningsSetup(seed), bat, bowl)
			var c OverCall
			for !st.Done() {
				c = checkMomentumOver(t, st, bat, bowl, readCalls(false))
			}
			if st.Wickets >= st.MaxWickets && c.WonBy == "away" {
				return
			}
		}
		t.Fatal("no innings ended all out")
	})
	t.Run("a bowling move charged for the side batting second", func(t *testing.T) {
		home, away := makeXI("h", 0), withMasterstroke(makeXI("a", 0), "patient_trap") // a middle-overs move
		var fi FirstInnings
		var st *InningsState
		var seed int64
		for seed = 1; seed <= 20; seed++ {
			var err error
			if fi, st, err = StartFirstInnings(seed, home, away, TossResult{}); err != nil {
				t.Fatal(err)
			}
			if fi.FirstSide == "home" {
				break
			}
		}
		if fi.FirstSide != "home" {
			t.Fatal("no toss in 20 seeds sent home in first")
		}
		if _, bowlOpt := st.StrokeOptions(home, away); bowlOpt != "" {
			t.Fatalf("Patient trap offered in the powerplay: %q", bowlOpt)
		}
		st.Mem.Charged["away"] = true
		if _, bowlOpt := st.StrokeOptions(home, away); bowlOpt != "patient_trap" {
			t.Fatalf("away bowling, charged: offered %q", bowlOpt)
		}
		// Play the first innings with no masterstroke called, then away bats.
		for !st.Done() {
			playOver(t, st, home, away, OverInput{Bat: &SideCall{Approach: ApproachBalanced}, Bowl: &SideCall{Field: FieldBalanced}})
		}
		fi.Close(st, home, away, nil)
		st2, err := StartSecondInnings(seed, home, away, fi, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if !st2.Mem.Charged["away"] {
			t.Fatal("the charge didn't carry across the break")
		}
		for !st2.Done() {
			if batOpt, _ := st2.StrokeOptions(away, home); batOpt != "" {
				t.Fatalf("over %d: away batting was offered %q", st2.Over+1, batOpt)
			}
			playOver(t, st2, away, home, OverInput{})
			if c := st2.Calls[len(st2.Calls)-1]; c.MasterstrokeBy == "bat" {
				t.Fatalf("over %d: away played a masterstroke while batting", c.Over+1)
			}
		}
	})
	t.Run("a full bar with a charge in hand", func(t *testing.T) {
		home, away := makeXI("h", 0), makeXI("a", 0)
		for seed := int64(1); seed <= 200; seed++ {
			st := mustInnings(t, firstInningsSetup(seed), home, away)
			st.Mem.Used["home"], st.Mem.Charged["home"], st.Mem.Bar = true, true, MomentumRule.Max
			c := checkMomentumOver(t, st, home, away, readCalls(true)) // no move called
			if c.WonBy != "home" {
				continue
			}
			if c.Momentum != MomentumRule.Max || c.Charged != "" || !st.Mem.Charged["home"] {
				t.Fatalf("seed %d: bar %+d charged %q with a charge in hand", seed, c.Momentum, c.Charged)
			}
			return
		}
		t.Fatal("no seed's first over went to the batting side")
	})
}

func TestMomentumNeverInWinChance(t *testing.T) {
	st, bat, bowl := overGameState(t, 1, 2, 2, 25)
	before := WinChance(st, bat, bowl)
	st.Mem.Bar = 2
	st.Mem.Charged["away"] = true
	if after := WinChance(st, bat, bowl); after != before {
		t.Fatalf("win chance %.6f with the bar at +2 and a charge, %.6f without", after, before)
	}
}

// A state saved before momentum (no bar, no charges, an over paused before
// it recorded its start) resumes: that over goes unscored, later ones count.
func TestPre3bPausedOverResumes(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	for seed := int64(1); seed <= 300; seed++ {
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
			t.Fatal(err)
		}
		if s.Mid == nil || s.Done() {
			continue // no pause for a new batter mid-over
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(stateJSON(t, s)), &raw); err != nil {
			t.Fatal(err)
		}
		mem := raw["memory"].(map[string]any)
		delete(mem, "bar")
		delete(mem, "charged")
		mid := raw["mid"].(map[string]any)
		for _, k := range []string{"momentum", "startRuns", "startWickets", "parRate"} {
			delete(mid, k)
		}
		b, _ := json.Marshal(raw)
		var old InningsState
		if err := json.Unmarshal(b, &old); err != nil {
			t.Fatal(err)
		}
		finishOver(t, &old, bat, bowl)
		if c := old.Calls[len(old.Calls)-1]; c.WonBy != "" || c.Momentum != 0 || old.Mem.Bar != 0 {
			t.Fatalf("seed %d: the resumed pre-3b over was scored: %+v", seed, c)
		}
		for !old.Done() {
			checkMomentumOver(t, &old, bat, bowl, OverInput{})
		}
		return
	}
	t.Fatal("no innings paused mid-over")
}
