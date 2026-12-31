package stats

import (
	"encoding/json"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// call is one over's calls, with the good reads worked out by the engine's rules.
func call(over int, app engine.Approach, fld engine.FieldPlan) engine.OverCall {
	return engine.OverCall{Over: over, Approach: app, Field: fld,
		BatRead: app == engine.BestApproachVs(fld), FieldRead: fld == engine.BestFieldVs(app)}
}

// withCalls adds the calls of both innings to a match.
func withCalls(res engine.MatchResult, first, second []engine.OverCall) engine.MatchResult {
	res.Innings[0].Calls, res.Innings[1].Calls = first, second
	return res
}

func tactics(t *testing.T, res engine.MatchResult, team Team) Tactics {
	t.Helper()
	got := CountTactics(res, team)
	if got == nil {
		t.Fatal("no tactics counted")
	}
	return *got
}

// oneOver is home going big against Protect the rope: a four, a wide and a wicket.
func oneOver() engine.MatchResult {
	return withCalls(played(
		ball(0, 0, "a", "p", engine.OutcomeFour, 4), ball(0, 0, "a", "p", engine.OutcomeWide, 1),
		wicket(ball(0, 0, "a", "p", "", 0), engine.DismissBowled),
	), []engine.OverCall{call(0, engine.ApproachAttack, engine.FieldDefend)}, nil)
}

func TestTacticsOver(t *testing.T) {
	same(t, "calls", tactics(t, oneOver(), Team{Side: "home"}).Calls, []Call{{
		Over: 0, Bat: true, Mine: "attack", Theirs: "defend", Tally: Tally{Runs: 5, Balls: 2, Wickets: 1, Dots: 1, Fours: 1},
	}})
}

func TestTacticsBowling(t *testing.T) {
	same(t, "calls", tactics(t, oneOver(), Team{Side: "away"}).Calls, []Call{{
		Over: 0, Mine: "defend", Theirs: "attack", Read: true, Tally: Tally{Runs: 5, Balls: 2, Wickets: 1, Dots: 1, Fours: 1},
	}})
}

// Balls belong to the call of their own innings and over, whatever the ball says.
func TestTacticsMatchesBalls(t *testing.T) {
	odd := ball(0, 1, "a", "q", engine.OutcomeTwo, 2)
	odd.Approach, odd.Field = "defend", "attack"
	res := withCalls(played(
		ball(0, 0, "a", "p", engine.OutcomeOne, 1), odd,
		ball(1, 0, "x", "a", engine.OutcomeSix, 6), ball(2, 0, "a", "p", engine.OutcomeSix, 6)),
		[]engine.OverCall{call(0, engine.ApproachBalanced, engine.FieldBalanced), call(1, engine.ApproachAttack, engine.FieldAttack)},
		[]engine.OverCall{call(0, engine.ApproachDefend, engine.FieldDefend)})
	same(t, "calls", tactics(t, res, Team{Side: "home"}).Calls, []Call{
		{Over: 0, Bat: true, Mine: "balanced", Theirs: "balanced", Tally: Tally{Runs: 1, Balls: 1}},
		{Over: 1, Bat: true, Mine: "attack", Theirs: "attack", Read: true, Tally: Tally{Runs: 2, Balls: 1}},
		{Over: 0, Mine: "defend", Theirs: "defend", Tally: Tally{Runs: 6, Balls: 1, Sixes: 1}},
	})
}

func TestTacticsWhoCalled(t *testing.T) {
	even := call(0, engine.ApproachBalanced, engine.FieldBalanced)
	res := withCalls(played(ball(0, 0, "a", "p", engine.OutcomeOne, 1)), []engine.OverCall{even, even}, []engine.OverCall{even})
	bat := &engine.SideCall{Approach: engine.ApproachBalanced}
	bowl := &engine.SideCall{Field: engine.FieldBalanced, NextBowler: "p"}
	for _, c := range []struct {
		name string
		own  []*engine.SideCall
		want []bool
	}{
		{"yours, the captain's, yours", []*engine.SideCall{bat, nil, bowl}, []bool{true, false, true}},
		{"not known", nil, []bool{false, false, false}},
		{"too short", []*engine.SideCall{bat, bat}, []bool{false, false, false}},
		{"too long", []*engine.SideCall{bat, bat, bowl, bowl}, []bool{false, false, false}},
		// Sent, and then the captain took over before it was played.
		{"not what was played", []*engine.SideCall{{Approach: engine.ApproachAttack}, {Approach: engine.ApproachBalanced, Card: "dig_in"}, {Field: engine.FieldBalanced, Stroke: true}}, []bool{false, false, false}},
		{"nothing chosen", []*engine.SideCall{{}, bat, {}}, []bool{false, true, false}},
	} {
		var got []bool
		for _, x := range tactics(t, res, Team{Side: "home", Own: c.own}).Calls {
			got = append(got, x.Own)
		}
		same(t, c.name, got, c.want)
	}
}

// A card and a masterstroke belong to the call that was sent with them.
func TestTacticsOwnCardAndStroke(t *testing.T) {
	c := call(0, engine.ApproachAttack, engine.FieldDefend)
	c.BatCard, c.Masterstroke, c.MasterstrokeBy = "dig_in", engine.Masterstrokes[0].Name, "bat"
	res := withCalls(played(ball(0, 0, "a", "p", engine.OutcomeOne, 1)), []engine.OverCall{c}, nil)
	sent := engine.SideCall{Approach: engine.ApproachAttack, Card: "dig_in", Stroke: true}
	if !tactics(t, res, Team{Side: "home", Own: []*engine.SideCall{&sent}}).Calls[0].Own {
		t.Error("the player's call with its card and masterstroke isn't theirs")
	}
	sent.Card = ""
	if tactics(t, res, Team{Side: "home", Own: []*engine.SideCall{&sent}}).Calls[0].Own {
		t.Error("the captain's card was counted as the player's")
	}
}

func TestTacticsStrokes(t *testing.T) {
	stroke := func(name, by, bowl string) engine.OverCall {
		c := call(0, engine.ApproachBalanced, engine.FieldBalanced)
		c.Masterstroke, c.MasterstrokeBy, c.BowlStroke = name, by, bowl
		return c
	}
	for _, c := range []struct {
		name      string
		call      engine.OverCall
		bat, bowl string
	}{
		{"batting side", stroke("Steady hands", "bat", ""), "steady_hands", ""},
		{"bowling side", stroke("Trap set", "bowl", ""), "", "trap_set"},
		{"both", stroke("Pull-shot party", "bat", "Spin web"), "pull_party", "spin_web"},
		{"gone from the game", stroke("Old trick", "bat", "Older trick"), "Old trick", "Older trick"},
		{"none", stroke("", "", ""), "", ""},
	} {
		res := withCalls(played(ball(0, 0, "a", "p", engine.OutcomeOne, 1)), []engine.OverCall{c.call}, nil)
		same(t, c.name+", batting", tactics(t, res, Team{Side: "home"}).Calls[0].Stroke, c.bat)
		same(t, c.name+", bowling", tactics(t, res, Team{Side: "away"}).Calls[0].Stroke, c.bowl)
	}
}

func TestTacticsCards(t *testing.T) {
	c := call(0, engine.ApproachBalanced, engine.FieldBalanced)
	c.BatCard, c.BowlCard = "dig_in", "card_of_old"
	res := withCalls(played(ball(0, 0, "a", "p", engine.OutcomeOne, 1)), []engine.OverCall{c}, nil)
	same(t, "batting", tactics(t, res, Team{Side: "home"}).Calls[0].Card, "dig_in")
	same(t, "bowling", tactics(t, res, Team{Side: "away"}).Calls[0].Card, "card_of_old")
}

// The line-up holds the plans for the first innings, the match the ones for the second.
func TestTacticsPlans(t *testing.T) {
	plans := engine.Lineup{BatPlan: engine.CallSteady, BowlPlan: engine.CallHunt}
	res := oneOver()
	for _, c := range []struct {
		name      string
		side      string
		lineup    engine.Lineup
		second    map[string]string
		bat, bowl string
	}{
		{"batting first", "home", plans, map[string]string{"home": "squeeze", "away": "all_out"}, "steady", "squeeze"},
		{"batting second", "away", plans, map[string]string{"home": "squeeze", "away": "all_out"}, "all_out", "hunt"},
		{"none", "home", engine.Lineup{}, nil, "captain", "captain"},
		{"left to the captain", "home", engine.Lineup{BatPlan: engine.CallCaptain}, map[string]string{"home": ""}, "captain", "captain"},
	} {
		res.BreakCalls = c.second
		got := tactics(t, res, Team{Side: c.side, Lineup: c.lineup})
		same(t, c.name, []string{got.BatPlan, got.BowlPlan}, []string{c.bat, c.bowl})
	}
}

func TestTacticsCaptain(t *testing.T) {
	cards := []engine.Card{
		{ID: "a", PlayerID: "p-a", Captaincy: &engine.Captaincy{Tactics: 40, Calm: 40}},
		{ID: "b", PlayerID: "p-b", Captaincy: &engine.Captaincy{Tactics: 90, Calm: 90}},
	}
	res := oneOver()
	res.Innings[0].Batters = []engine.BatterScore{{CardID: "a", Runs: 20, Balls: 8, NotOut: true}, {CardID: "b", Balls: 1, Dismissal: &engine.Dismissal{}}}
	ratings := engine.PlayerRatings(res)
	if ratings["a"] == ratings["b"] {
		t.Fatal("the two ratings must differ to tell the captains apart")
	}
	named := tactics(t, res, Team{Side: "home", Lineup: engine.Lineup{Cards: cards, CaptainID: "a"}})
	same(t, "named", []any{named.Captain, named.CaptainRating}, []any{"p-a", ratings["a"]})
	none := tactics(t, res, Team{Side: "home", Lineup: engine.Lineup{Cards: cards}})
	same(t, "none named", []any{none.Captain, none.CaptainRating}, []any{"p-b", ratings["b"]})
}

func TestTacticsTrained(t *testing.T) {
	cards := []engine.Card{
		{ID: "a", PlayerID: "p-a", Role: engine.RoleBAT, Path: "power"},
		{ID: "b", PlayerID: "p-b", Role: engine.RoleBOWL},
		{ID: "c", PlayerID: "p-c", Role: engine.RoleWK, Path: "power"},
	}
	res := oneOver()
	res.Innings[0].Batters = []engine.BatterScore{{CardID: "a", Runs: 20, Balls: 8}, {CardID: "b"}, {CardID: "c", Balls: 1, Dismissal: &engine.Dismissal{}}}
	ratings := engine.PlayerRatings(res)
	same(t, "trained", tactics(t, res, Team{Side: "home", Lineup: engine.Lineup{Cards: cards}}).Trained, []Trained{
		{Role: "BAT", Path: "power", Rating: ratings["a"]}, {Role: "WK", Path: "power", Rating: ratings["c"]},
	})
}

func TestTacticsOldMatch(t *testing.T) {
	if got := CountTactics(played(ball(0, 0, "a", "p", engine.OutcomeOne, 1)), Team{Side: "home"}); got != nil {
		t.Errorf("a match without over calls has no tactics: %+v", got)
	}
}

func TestTacticsEarlyEnd(t *testing.T) {
	even := func(over int) engine.OverCall { return call(over, engine.ApproachBalanced, engine.FieldBalanced) }
	res := withCalls(played(ball(0, 0, "a", "p", engine.OutcomeDot, 0), ball(1, 0, "x", "a", engine.OutcomeDot, 0), ball(1, 1, "x", "a", engine.OutcomeOne, 1)),
		[]engine.OverCall{even(0), even(1), even(2), even(3), even(4)}, []engine.OverCall{even(0), even(1)})
	batted, bowled := 0, 0
	for _, c := range tactics(t, res, Team{Side: "away"}).Calls {
		if c.Bat {
			batted++
		} else {
			bowled++
		}
	}
	same(t, "overs batted and bowled", []int{batted, bowled}, []int{2, 5})
}

// A summary without tactics reads and writes as it did before there were any.
func TestTacticsSaved(t *testing.T) {
	sheet := count(t, oneOver(), "home")
	before, _ := json.Marshal(sheet)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(before, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["t"]; ok {
		t.Errorf("no tactics must leave no trace: %s", before)
	}
	sheet.Tactics = CountTactics(oneOver(), Team{Side: "home", Own: []*engine.SideCall{{Approach: engine.ApproachAttack}}, Lineup: engine.Lineup{Cards: both[:1]}})
	saved, _ := json.Marshal(sheet)
	var back Sheet
	if err := json.Unmarshal(saved, &back); err != nil {
		t.Fatal(err)
	}
	same(t, "read back", back, sheet)
}

func TestAddUpTactics(t *testing.T) {
	over := func(bat bool, mine, theirs string, own, read bool, card, stroke string, runs int) Call {
		return Call{Bat: bat, Mine: mine, Theirs: theirs, Own: own, Read: read, Card: card, Stroke: stroke, Tally: Tally{Runs: runs, Balls: 6}}
	}
	played := []Played{
		{Outcome: "W", Sheet: Sheet{Tactics: &Tactics{Captain: "p-a", CaptainRating: 7.1, BatPlan: "steady", BowlPlan: "captain",
			Trained: []Trained{{"BAT", "power", 6.1}, {"BAT", "power", 7.2}, {"WK", "power", 5}},
			Calls: []Call{
				over(true, "attack", "defend", true, false, "dig_in", "", 5), over(true, "attack", "defend", true, false, "dig_in", "steady_hands", 7),
				over(true, "attack", "defend", false, false, "", "", 9), over(false, "defend", "attack", false, true, "", "trap_set", 4)}}}},
		{Outcome: "L", Sheet: Sheet{}}, // no over calls
		{Outcome: "L", Sheet: Sheet{Tactics: &Tactics{Captain: "p-a", CaptainRating: 6.2, BatPlan: "captain", BowlPlan: "hunt",
			Calls: []Call{over(true, "attack", "defend", false, false, "dig_in", "", 3), over(false, "defend", "attack", false, true, "dig_in", "", 8)}}}},
		{Outcome: "T", Sheet: Sheet{Tactics: &Tactics{Captain: "p-b", CaptainRating: 5, BatPlan: "steady", BowlPlan: "hunt",
			Trained: []Trained{{"BAT", "power", 8}},
			Calls:   []Call{over(true, "balanced", "attack", false, false, "", "", 2)}}}},
	}
	won, lost, tied := Results{Matches: 1, Won: 1}, Results{Matches: 1, Lost: 1}, Results{Matches: 1, Tied: 1}
	runs := func(r, overs int) Tally { return Tally{Runs: r, Balls: 6 * overs} }
	same(t, "tactics", AddUpTactics(played), TacticsSplits{
		Matches: 3,
		Batting: []Meeting{
			{Mine: "attack", Theirs: "defend", Own: true, Overs: 2, Tally: runs(12, 2)},
			{Mine: "attack", Theirs: "defend", Overs: 2, Tally: runs(12, 2)},
			{Mine: "balanced", Theirs: "attack", Overs: 1, Tally: runs(2, 1)},
		},
		Bowling: []Meeting{{Mine: "defend", Theirs: "attack", Overs: 2, Tally: runs(12, 2)}},
		Reads:   map[int]Results{1: {Matches: 2, Won: 1, Lost: 1}, 0: tied},
		Cards: []Used{
			{Code: "dig_in", Bat: true, Overs: 3, Own: 2, Tally: runs(15, 3), Results: Results{Matches: 2, Won: 1, Lost: 1}},
			{Code: "dig_in", Overs: 1, Tally: runs(8, 1), Results: lost},
		},
		Strokes: []Used{
			{Code: "steady_hands", Bat: true, Overs: 1, Own: 1, Tally: runs(7, 1), Results: won},
			{Code: "trap_set", Overs: 1, Tally: runs(4, 1), Results: won},
		},
		Plans: []Plan{{Code: "steady", Bat: true, Results: Results{Matches: 2, Won: 1, Tied: 1}}, {Code: "hunt", Results: Results{Matches: 2, Lost: 1, Tied: 1}}},
		Captains: []Led{
			{PlayerID: "p-a", RatingSum: 13.3, Results: Results{Matches: 2, Won: 1, Lost: 1}},
			{PlayerID: "p-b", RatingSum: 5, Results: tied},
		},
		Paths: []OnPath{
			{Role: "BAT", Path: "power", Cards: 3, RatingSum: 21.3, Results: Results{Matches: 2, Won: 1, Tied: 1}},
			{Role: "WK", Path: "power", Cards: 1, RatingSum: 5, Results: won},
		},
	})
}

func TestAddUpTacticsNothing(t *testing.T) {
	for name, played := range map[string][]Played{"no matches": nil, "no over calls": {{Outcome: "W"}}} {
		got, _ := json.Marshal(AddUpTactics(played))
		if want := `{"matches":0,"batting":[],"bowling":[],"reads":{},"cards":[],"strokes":[],"plans":[],"captains":[],"paths":[]}`; string(got) != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}
