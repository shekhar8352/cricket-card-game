package stats

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// Home's a and b bat to away's pace p and spin q; away's x bats to home's a.
var both = []engine.Card{
	{ID: "a", PlayerID: "p-a", BowlType: engine.BowlPace}, {ID: "b", PlayerID: "p-b", BowlType: engine.BowlPace},
	{ID: "p", PlayerID: "p-p", BowlType: engine.BowlPace}, {ID: "q", PlayerID: "p-q", BowlType: engine.BowlSpin},
	{ID: "x", PlayerID: "p-x", BowlType: engine.BowlPace},
}

func ball(innings, over int, striker, bowler string, o engine.Outcome, runs int) engine.BallEvent {
	return engine.BallEvent{Innings: innings, Over: over, StrikerID: striker, BowlerID: bowler, Outcome: o, Runs: runs,
		Legal: o != engine.OutcomeWide && o != engine.OutcomeNoBall}
}

func wicket(b engine.BallEvent, how engine.DismissalType) engine.BallEvent {
	b.Outcome, b.Dismissal = engine.OutcomeWicket, &engine.Dismissal{Type: how, BowlerID: b.BowlerID}
	return b
}

// played is a match in which home batted first.
func played(balls ...engine.BallEvent) engine.MatchResult {
	return engine.MatchResult{Balls: balls, Innings: [2]engine.InningsResult{
		{BattingSide: "home", BowlingSide: "away"}, {BattingSide: "away", BowlingSide: "home"},
	}}
}

func count(t *testing.T, res engine.MatchResult, side string) Sheet {
	t.Helper()
	s, err := Count(res, side, both)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func line(t *testing.T, s Sheet, player string) Line {
	t.Helper()
	for _, l := range s.Lines {
		if l.PlayerID == player {
			return l
		}
	}
	t.Fatalf("no line for %s in %+v", player, s.Lines)
	return Line{}
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		t.Errorf("%s: got %s, want %s", what, g, w)
	}
}

func TestCountBye(t *testing.T) {
	res := played(
		ball(0, 0, "a", "p", engine.OutcomeFour, 4),
		ball(0, 0, "a", "p", engine.OutcomeBye, 2),
		ball(0, 0, "a", "p", engine.OutcomeOne, 1))
	home, away := count(t, res, "home"), count(t, res, "away")
	same(t, "team", home.Bat[0], Tally{Runs: 7, Balls: 3, Fours: 1})
	same(t, "batter", line(t, home, "p-a").Bat, &Tally{Runs: 5, Balls: 3, Fours: 1})
	same(t, "team bowling", away.Bowl[0], Tally{Runs: 7, Balls: 3, Fours: 1})
	same(t, "bowler", line(t, away, "p-p").Bowl, &Tally{Runs: 5, Balls: 3, Fours: 1})
}

func TestCountRunOut(t *testing.T) {
	res := played(wicket(ball(0, 0, "a", "p", "", 1), engine.DismissRunOut), wicket(ball(0, 0, "b", "p", "", 0), engine.DismissBowled))
	home, away := count(t, res, "home"), count(t, res, "away")
	same(t, "batter run out", line(t, home, "p-a").Bat, &Tally{Runs: 1, Balls: 1, Wickets: 1})
	same(t, "team", home.Bat[0], Tally{Runs: 1, Balls: 2, Wickets: 2, Dots: 1})
	same(t, "bowler", line(t, away, "p-p").Bowl, &Tally{Runs: 1, Balls: 2, Wickets: 1, Dots: 1})
	same(t, "team bowling", away.Bowl[0], Tally{Runs: 1, Balls: 2, Wickets: 2, Dots: 1})
}

func TestCountExtras(t *testing.T) {
	res := played(ball(0, 0, "a", "p", engine.OutcomeWide, 1), ball(0, 0, "a", "p", engine.OutcomeNoBall, 1))
	home, away := count(t, res, "home"), count(t, res, "away")
	same(t, "team", home.Bat[0], Tally{Runs: 2})
	same(t, "bowler", line(t, away, "p-p").Bowl, &Tally{Runs: 2})
	if len(home.Lines) != 0 {
		t.Errorf("a batter who has only seen extras hasn't batted: %+v", home.Lines)
	}
}

func TestCountPhases(t *testing.T) {
	res := played(
		ball(0, 0, "a", "p", engine.OutcomeOne, 1), ball(0, 1, "a", "q", engine.OutcomeTwo, 2),
		ball(0, 2, "a", "p", engine.OutcomeFour, 4), ball(0, 3, "a", "q", engine.OutcomeSix, 6),
		ball(0, 4, "a", "p", engine.OutcomeDot, 0))
	home, away := count(t, res, "home"), count(t, res, "away")
	want := [3]Tally{{Runs: 3, Balls: 2}, {Runs: 10, Balls: 2, Fours: 1, Sixes: 1}, {Balls: 1, Dots: 1}}
	pace, spin := Tally{Runs: 5, Balls: 3, Dots: 1, Fours: 1}, Tally{Runs: 8, Balls: 2, Sixes: 1}
	same(t, "phases", home.Bat, want)
	same(t, "phases bowled", away.Bowl, want)
	same(t, "against pace and spin", home.BatVs, [2]Tally{pace, spin})
	same(t, "own pace and spin", away.BowlBy, [2]Tally{pace, spin})
	a := line(t, home, "p-a")
	same(t, "batter", []*Tally{a.Bat, a.VsPace, a.VsSpin, a.Bowl}, []*Tally{{Runs: 13, Balls: 5, Dots: 1, Fours: 1, Sixes: 1}, &pace, &spin, nil})
}

// Pace and spin add up to the phases, extras and run outs included.
func TestCountAddsUp(t *testing.T) {
	res := played(
		ball(0, 0, "a", "p", engine.OutcomeWide, 1), ball(0, 1, "a", "q", engine.OutcomeBye, 1),
		wicket(ball(0, 2, "a", "q", "", 1), engine.DismissRunOut), ball(0, 4, "b", "p", engine.OutcomeNoBall, 1))
	for side, s := range map[string]Sheet{"home": count(t, res, "home"), "away": count(t, res, "away")} {
		var phases, types Tally
		for _, x := range append(s.Bat[:], s.Bowl[:]...) {
			phases.Add(x)
		}
		for _, x := range append(s.BatVs[:], s.BowlBy[:]...) {
			types.Add(x)
		}
		same(t, side+" phases", phases, Tally{Runs: 4, Balls: 2, Wickets: 1})
		same(t, side+" pace and spin", types, phases)
	}
}

func TestCountSkipsSuperOver(t *testing.T) {
	res := played(ball(0, 0, "a", "p", engine.OutcomeOne, 1), ball(2, 0, "a", "p", engine.OutcomeSix, 6), ball(3, 0, "x", "a", engine.OutcomeSix, 6))
	s := count(t, res, "home")
	same(t, "batting", s.Bat[0], Tally{Runs: 1, Balls: 1})
	same(t, "bowling", s.Bowl[0], Tally{})
	same(t, "batter", line(t, s, "p-a").Bat, &Tally{Runs: 1, Balls: 1})
}

// The away side bats second here, and both innings are read from its side.
func TestCountAwaySide(t *testing.T) {
	res := played(ball(0, 0, "a", "p", engine.OutcomeFour, 4), ball(1, 0, "x", "a", engine.OutcomeSix, 6))
	s := count(t, res, "away")
	same(t, "batting", s.Bat[0], Tally{Runs: 6, Balls: 1, Sixes: 1})
	same(t, "bowling", s.Bowl[0], Tally{Runs: 4, Balls: 1, Fours: 1})
	if len(s.Lines) != 2 {
		t.Errorf("only the away side's own cricketers belong in its sheet: %+v", s.Lines)
	}
}

// Old teams could field two cards of one cricketer.
func TestCountSameCricketerTwice(t *testing.T) {
	cards := append([]engine.Card{{ID: "a2", PlayerID: "p-a"}}, both...)
	s, err := Count(played(ball(0, 0, "a", "p", engine.OutcomeOne, 1), ball(0, 0, "a2", "p", engine.OutcomeTwo, 2)), "home", cards)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Lines) != 1 {
		t.Fatalf("want one line, got %+v", s.Lines)
	}
	same(t, "both cards", s.Lines[0].Bat, &Tally{Runs: 3, Balls: 2})
}

func TestCountRefuses(t *testing.T) {
	good := ball(0, 0, "a", "p", engine.OutcomeOne, 1)
	for name, res := range map[string]engine.MatchResult{
		"a batter in neither team": played(ball(0, 0, "ghost", "p", engine.OutcomeOne, 1)),
		"a bowler in neither team": played(ball(0, 0, "a", "ghost", engine.OutcomeOne, 1)),
		"no balls":                 played(),
		"innings without sides":    {Balls: []engine.BallEvent{good}},
	} {
		if _, err := Count(res, "home", both); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := Count(played(good), "", both); err == nil {
		t.Error("no side: want an error")
	}
}

func TestCountEarlyEnd(t *testing.T) {
	s := count(t, played(ball(0, 0, "a", "p", engine.OutcomeOne, 1), ball(1, 1, "x", "a", engine.OutcomeTwo, 2)), "away")
	same(t, "the chase", s.Bat, [3]Tally{{Runs: 2, Balls: 1}, {}, {}})
}

func TestSheetJSON(t *testing.T) {
	s := count(t, played(ball(0, 0, "a", "p", engine.OutcomeFour, 4), ball(0, 2, "a", "q", engine.OutcomeDot, 0)), "home")
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"bat":[{"r":4,"b":1,"4":1},{"b":1,"d":1},{}],"bowl":[{},{},{}],"batVs":[{"r":4,"b":1,"4":1},{"b":1,"d":1}],"bowlBy":[{},{}],` +
		`"lines":[{"id":"p-a","bat":{"r":4,"b":2,"d":1,"4":1},"p":{"r":4,"b":1,"4":1},"s":{"b":1,"d":1}}]}`
	if string(raw) != want {
		t.Errorf("saved as\n%s\nwant\n%s", raw, want)
	}
	var back Sheet
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	same(t, "read back", back, s)
}

// The saved scorecard charges byes to the bowler and drops the run a batter
// completed before being run out. Career figures count from the balls instead.
func TestBuildCountsFromBalls(t *testing.T) {
	out := &engine.Dismissal{Type: engine.DismissRunOut}
	res := played(
		ball(0, 0, "a", "p", engine.OutcomeFour, 4), wicket(ball(0, 0, "a", "p", "", 1), engine.DismissRunOut),
		ball(1, 0, "x", "a", engine.OutcomeOne, 1), ball(1, 0, "x", "a", engine.OutcomeBye, 2))
	res.Innings[0].Batters = []engine.BatterScore{{CardID: "a", Runs: 4, Balls: 2, Fours: 1, Dismissal: out}}
	res.Innings[1].Bowlers = []engine.BowlerScore{{CardID: "a", Balls: 2, Runs: 3}}
	m := Match{ID: "m", Side: "home", Cards: both[:2], Result: res}

	r := Build([]Match{m})
	if b := r.Batting[0]; b.Runs != 5 || b.High != 5 || b.Average != 5 || b.StrikeRate != 250 {
		t.Errorf("batter %+v, want 5 runs from 2 balls", b)
	}
	if b := r.Bowling[0]; b.Runs != 1 || b.BestR != 1 || b.Economy != 3 {
		t.Errorf("bowler %+v, want 1 run from 2 balls", b)
	}
	if got, want := r.Batting[0].AvgRating, engine.PlayerRatings(res)["a"]; got != want {
		t.Errorf("rating %v, want %v as saved: the count must not move ratings", got, want)
	}
	if res.Innings[0].Batters[0].Runs != 4 || res.Innings[1].Bowlers[0].Runs != 3 {
		t.Error("Build changed the match it was given")
	}

	m.Result.Balls = nil
	r = Build([]Match{m})
	if r.Batting[0].Runs != 4 || r.Bowling[0].Runs != 3 {
		t.Errorf("without balls the scorecard stands: %+v %+v", r.Batting[0], r.Bowling[0])
	}
}
