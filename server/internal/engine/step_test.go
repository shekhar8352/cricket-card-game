package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func firstInningsSetup(seed int64) InningsSetup {
	return InningsSetup{
		Seed: seed, Innings: 0, BatSide: "home", BowlSide: "away", Target: -1,
		Pitch: PitchBalanced, Overs: OversPerInnings, MaxWickets: MaxWickets,
	}
}

func chaseSetup(seed int64, target int) InningsSetup {
	return InningsSetup{
		Seed: seed, Innings: 1, BatSide: "away", BowlSide: "home", Target: target,
		Pitch: PitchDusty, Cond: CondDew, Overs: OversPerInnings, MaxWickets: MaxWickets,
	}
}

func roundTrip(t *testing.T, s *InningsState) *InningsState {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var out InningsState
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

// playThrough plays an innings over by over, optionally saving and loading
// the state as JSON before every over.
func playThrough(t *testing.T, setup InningsSetup, bat, bowl Lineup, reload bool) ([]BallEvent, InningsResult) {
	t.Helper()
	s := mustInnings(t, setup, bat, bowl)
	var evs []BallEvent
	for !s.Done() {
		if reload {
			s = roundTrip(t, s)
		}
		e := playOver(t, s, bat, bowl, OverInput{})
		evs = append(evs, e...)
	}
	return evs, s.Result(bat, bowl)
}

// Saving and loading between overs changes nothing.
func TestResumeMatchesOneGo(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 50)} {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			e1, r1 := playThrough(t, setup, bat, bowl, false)
			e2, r2 := playThrough(t, setup, bat, bowl, true)
			if !reflect.DeepEqual(e1, e2) {
				t.Fatalf("seed %d innings %d: events differ after reloads", seed, setup.Innings)
			}
			if !reflect.DeepEqual(r1, r2) {
				t.Fatalf("seed %d innings %d: results differ after reloads", seed, setup.Innings)
			}
			if len(e1) == 0 {
				t.Fatalf("seed %d: no balls bowled", seed)
			}
		}
	}
}

// A chase that wins mid-over ends the innings there.
func TestStepEndsMidOver(t *testing.T) {
	for seed := int64(1); seed <= 500; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		s := mustInnings(t, chaseSetup(seed, 8), bat, bowl)
		var evs []BallEvent
		for !s.Done() {
			e := playOver(t, s, bat, bowl, OverInput{})
			evs = append(evs, e...)
		}
		legalInLast, legal := 0, 0
		last := evs[len(evs)-1]
		for _, e := range evs {
			if e.Legal {
				legal++
				if e.Over == last.Over {
					legalInLast++
				}
			}
		}
		if legalInLast == BallsPerOver || s.Runs < 8 {
			continue // ended on an over boundary, or fell short
		}
		if _, err := s.Play(bat, bowl, OverInput{}); err == nil {
			t.Fatal("PlayOver after the target was reached should fail")
		}
		r := s.Result(bat, bowl)
		if r.Balls != legal || r.Runs != s.Runs || r.Runs < 8 {
			t.Fatalf("result balls %d runs %d, want balls %d runs >= 8", r.Balls, r.Runs, legal)
		}
		return
	}
	t.Fatal("no seed reached the target mid-over")
}

// A run of dot balls at the end of an over still counts as pressure on the
// first ball of the next over, across a save and load.
func TestPressureCarriesAcrossOvers(t *testing.T) {
	for seed := int64(1); seed <= 2000; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		var prev []BallEvent
		for !s.Done() {
			s = roundTrip(t, s)
			e := playOver(t, s, bat, bowl, OverInput{})
			streak := 0
			for i := len(prev) - 1; i >= 0; i-- {
				if !prev[i].Legal || prev[i].Runs != 0 || prev[i].Dismissal != nil {
					break
				}
				streak++
			}
			if streak >= PressureStartsAt && len(e) > 0 && e[0].Masterstroke == "" {
				if want := min(streak, PressureMax); e[0].Pressure != want {
					t.Fatalf("seed %d over %d: pressure %d, want %d", seed, e[0].Over, e[0].Pressure, want)
				}
				return
			}
			prev = e
		}
	}
	t.Fatal("no over ended on a run of dot balls")
}

// A Super Over side can lose both wickets with a batter unused: the state
// has no striker, still saves and loads, and is done.
func TestSuperOverRunsOutOfBatters(t *testing.T) {
	for seed := int64(1); seed <= 3000; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		bat.BattingOrder = bat.BattingOrder[:SuperOverBatters]
		bowl.BowlingPlan = bowl.BowlingPlan[:1]
		bat.Tactics = Tactics{BatApproach: []Approach{ApproachAttack}}
		bowl.Tactics = Tactics{FieldPlan: []FieldPlan{FieldAttack}}
		setup := InningsSetup{Seed: seed, Innings: 2, BatSide: "home", BowlSide: "away", Target: -1,
			Pitch: PitchGreen, Overs: 1, MaxWickets: SuperOverWickets, SuperOver: true}
		s := mustInnings(t, setup, bat, bowl)
		playOver(t, s, bat, bowl, OverInput{})
		if s.Wickets < SuperOverWickets {
			continue
		}
		s = roundTrip(t, s)
		if s.StrikerID != "" {
			t.Errorf("striker %q after both wickets fell, want none", s.StrikerID)
		}
		if !s.Done() {
			t.Error("innings should be done after both wickets fell")
		}
		if r := s.Result(bat, bowl); r.Wickets != SuperOverWickets || !r.Declared {
			t.Errorf("result wickets %d allOut %v", r.Wickets, r.Declared)
		}
		return
	}
	t.Fatal("no seed lost both Super Over wickets")
}

// Calls given for an over override the game plans and the captains.
func TestOverInputOverridesPlan(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	setup := firstInningsSetup(5)
	setup.BatCall, setup.BowlCall = CallWicketsHand, CallHunt
	s := mustInnings(t, setup, bat, bowl)
	evs := playOver(t, s, bat, bowl, OverInput{Bat: &SideCall{Approach: ApproachAttack}, Bowl: &SideCall{Field: FieldDefend}})
	for _, e := range evs {
		if e.Approach != "attack" || e.Field != "defend" || e.Counter != "Holing out" {
			t.Fatalf("ball %d: approach %q field %q counter %q", e.Seq, e.Approach, e.Field, e.Counter)
		}
	}
	if got := s.Calls[0]; got.Approach != ApproachAttack || got.Field != FieldDefend {
		t.Errorf("recorded call %+v", got)
	}
}

// The same seed and lineups always give the same match. Player of the match
// is left out: playerOfMatch breaks points ties in map order, which Go
// randomises (a known issue that predates over-by-over play).
func TestSimulateDeterministicAcrossSeeds(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		a, err := Simulate(seed, makeXI("h", 0), makeXI("a", 0), TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Simulate(seed, makeXI("h", 0), makeXI("a", 0), TossResult{})
		a.POTM, b.POTM = "", ""
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}

// A match saved at the innings break before over-by-over play existed still
// plays its second innings.
func TestOldBreakStateResumes(t *testing.T) {
	saved := `{"toss":{"winnerSide":"away","decision":"chase"},"pitch":"dusty","conditions":"dew",
		"firstSide":"home","secondSide":"away",
		"innings":{"battingSide":"home","bowlingSide":"away","runs":45,"wickets":3,"balls":30,"byes":0,"wides":1,"noBalls":0,
			"batters":null,"bowlers":null,"fielders":null,"allOut":false},
		"balls":[],"memory":{"batCalls":{"home":["attack","balanced","balanced","attack","attack"]},
		"fieldCalls":{"away":["defend","defend","balanced","attack","defend"]},"used":{"home":true}}}`
	var fi FirstInnings
	if err := json.Unmarshal([]byte(saved), &fi); err != nil {
		t.Fatal(err)
	}
	res, err := SimulateSecondInnings(9, makeXI("h", 0), makeXI("a", 0), fi, CallCaptain, CallCaptain)
	if err != nil {
		t.Fatal(err)
	}
	if res.Innings[1].BattingSide != "away" || res.Innings[1].Balls == 0 {
		t.Fatalf("second innings %+v", res.Innings[1])
	}
	if res.Winner != "home" && res.Winner != "away" && res.Winner != "tie" {
		t.Fatalf("winner %q", res.Winner)
	}
}

// One full innings between two average sides, for the bots' rollout budget.
func BenchmarkPlayInnings(b *testing.B) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	for i := 0; i < b.N; i++ {
		s, err := NewInnings(firstInningsSetup(int64(i)), bat, bowl)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := s.PlayToEnd(bat, bowl); err != nil {
			b.Fatal(err)
		}
	}
}

// Calling for an over exactly what the captain would have called changes
// nothing else: each captain's call and each masterstroke draws its own luck.
func TestExplicitCallKeepsOtherDecisions(t *testing.T) {
	overs, strokes := 0, 0
	for seed := int64(1); seed <= 500; seed++ {
		bat, bowl := makeXI("h", 0), makeXI("a", 0)
		auto := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		byBat := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		byField := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for !auto.Done() {
			want := playOver(t, auto, bat, bowl, OverInput{})
			call := auto.Calls[len(auto.Calls)-1]
			if call.Masterstroke != "" {
				strokes++
			}
			// A side that makes its call plays a card only if it names one.
			gotBat := playOver(t, byBat, bat, bowl, OverInput{Bat: &SideCall{Approach: call.Approach, Stroke: call.MasterstrokeBy == "bat", Card: call.BatCard}})
			gotField := playOver(t, byField, bat, bowl, OverInput{Bowl: &SideCall{Field: call.Field, Stroke: call.MasterstrokeBy == "bowl", Card: call.BowlCard}})
			if !reflect.DeepEqual(want, gotBat) {
				t.Fatalf("seed %d over %d: calling the captain's own approach changed the over", seed, call.Over+1)
			}
			if !reflect.DeepEqual(want, gotField) {
				t.Fatalf("seed %d over %d: setting the captain's own field changed the over", seed, call.Over+1)
			}
			overs++
		}
	}
	if overs == 0 || strokes == 0 {
		t.Fatalf("test exercised %d overs and %d masterstrokes", overs, strokes)
	}
}
