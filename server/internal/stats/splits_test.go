package stats

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func day(n int) time.Time { return time.Date(2027, 1, n, 0, 0, 0, 0, time.UTC) }

// threeMatches is a win on green against a bot batting first, a loss on an
// unknown pitch against a player batting second, and a tie on green.
func threeMatches(t *testing.T) []Played {
	first := count(t, played(
		ball(0, 0, "a", "p", engine.OutcomeFour, 4), ball(0, 2, "a", "q", engine.OutcomeSix, 6), ball(0, 4, "b", "p", engine.OutcomeDot, 0),
		wicket(ball(1, 0, "x", "a", "", 0), engine.DismissBowled), ball(1, 0, "x", "a", engine.OutcomeBye, 2)), "home")
	second := count(t, played(
		wicket(ball(0, 0, "a", "p", "", 1), engine.DismissRunOut), ball(0, 1, "a", "q", engine.OutcomeWide, 1),
		ball(1, 0, "x", "b", engine.OutcomeWide, 1)), "home")
	third := count(t, played(ball(0, 0, "b", "q", engine.OutcomeTwo, 2), ball(1, 3, "x", "a", engine.OutcomeTwo, 2)), "home")
	return []Played{
		{MatchID: "m1", At: day(1), VsBot: true, BatFirst: true, Pitch: "green", Outcome: "W", Sheet: first},
		{MatchID: "m2", At: day(2), Pitch: "", Outcome: "L", Sheet: second},
		{MatchID: "m3", At: day(3), VsBot: true, Pitch: "green", Outcome: "T", Sheet: third},
	}
}

func TestAddUp(t *testing.T) {
	s := AddUp(threeMatches(t))
	bat := Tally{Runs: 14, Balls: 5, Wickets: 1, Dots: 1, Fours: 1, Sixes: 1}
	bowl := Tally{Runs: 5, Balls: 3, Wickets: 1, Dots: 1}
	same(t, "total", s.Total, Record{Matches: 3, Won: 1, Lost: 1, Tied: 1, Bat: bat, Bowl: bowl})
	same(t, "batting", s.Batting, Side{
		Phases: [3]Tally{{Runs: 8, Balls: 3, Wickets: 1, Fours: 1}, {Runs: 6, Balls: 1, Sixes: 1}, {Balls: 1, Dots: 1}},
		Pace:   Tally{Runs: 5, Balls: 3, Wickets: 1, Dots: 1, Fours: 1}, Spin: Tally{Runs: 9, Balls: 2, Sixes: 1}})
	same(t, "bowling", s.Bowling, Side{Phases: [3]Tally{{Runs: 3, Balls: 2, Wickets: 1, Dots: 1}, {Runs: 2, Balls: 1}, {}}, Pace: bowl})

	green := Record{Matches: 2, Won: 1, Tied: 1, Bat: Tally{Runs: 12, Balls: 4, Dots: 1, Fours: 1, Sixes: 1}, Bowl: Tally{Runs: 4, Balls: 3, Wickets: 1, Dots: 1}}
	loss := Record{Matches: 1, Lost: 1, Bat: Tally{Runs: 2, Balls: 1, Wickets: 1}, Bowl: Tally{Runs: 1}}
	same(t, "pitches: none for the match without one", s.Pitches, map[string]Record{"green": green})
	same(t, "opponents", s.Opponents, map[string]Record{"bots": green, "players": loss})
	if s.Order["first"].Won != 1 || s.Order["first"].Matches != 1 || s.Order["second"].Matches != 2 || s.Order["second"].Tied != 1 {
		t.Errorf("order %+v", s.Order)
	}
	if len(s.Recent) != 3 || s.Recent[0].MatchID != "m1" || s.Recent[2].Outcome != "T" || !s.Recent[1].At.Equal(day(2)) {
		t.Fatalf("recent %+v", s.Recent)
	}
	same(t, "a recent match", []Tally{s.Recent[1].Bat, s.Recent[1].Bowl}, []Tally{loss.Bat, loss.Bowl})

	if len(s.Cricketers) != 2 || s.Cricketers[0].PlayerID != "p-a" || s.Cricketers[1].PlayerID != "p-b" {
		t.Fatalf("cricketers %+v", s.Cricketers)
	}
	a, b := s.Cricketers[0], s.Cricketers[1]
	same(t, "a's batting", a.Bat, &Skill{Innings: 2, All: Tally{Runs: 11, Balls: 3, Wickets: 1, Fours: 1, Sixes: 1},
		Pace: &Tally{Runs: 5, Balls: 2, Wickets: 1, Fours: 1}, Spin: &Tally{Runs: 6, Balls: 1, Sixes: 1},
		Pitches: map[string]Tally{"green": {Runs: 10, Balls: 2, Fours: 1, Sixes: 1}}})
	same(t, "a's bowling", a.Bowl, &Skill{Innings: 2, All: Tally{Runs: 2, Balls: 3, Wickets: 1, Dots: 1},
		Pitches: map[string]Tally{"green": {Runs: 2, Balls: 3, Wickets: 1, Dots: 1}}})
	same(t, "b's batting", b.Bat, &Skill{Innings: 2, All: Tally{Runs: 2, Balls: 2, Dots: 1}, Pace: &Tally{Balls: 1, Dots: 1}, Spin: &Tally{Runs: 2, Balls: 1},
		Pitches: map[string]Tally{"green": {Runs: 2, Balls: 2, Dots: 1}}})
	same(t, "b bowled only a wide", b.Bowl, &Skill{Innings: 0, All: Tally{Runs: 1}, Pitches: map[string]Tally{}})
}

func TestAddUpLeavesSheetsAlone(t *testing.T) {
	ms := threeMatches(t)
	before, _ := json.Marshal(ms)
	AddUp(ms)
	if after, _ := json.Marshal(ms); string(after) != string(before) {
		t.Error("adding up changed the sheets")
	}
}

func TestAddUpNothing(t *testing.T) {
	raw, err := json.Marshal(AddUp(nil))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Errorf("empty lists, not null: %s", raw)
	}
}

func TestAddUpKeepsLast59(t *testing.T) {
	var ms []Played
	for i := range 70 {
		ms = append(ms, Played{MatchID: strconv.Itoa(i), Outcome: "W"})
	}
	s := AddUp(ms)
	if len(s.Recent) != 59 || s.Recent[0].MatchID != "11" || s.Recent[58].MatchID != "69" || s.Total.Matches != 70 {
		t.Errorf("%d recent, from %s, of %d", len(s.Recent), s.Recent[0].MatchID, s.Total.Matches)
	}
}
