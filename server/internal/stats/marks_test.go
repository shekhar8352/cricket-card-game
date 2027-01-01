package stats

import (
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// Extras are the team's and not the batter's, and a run out isn't the bowler's.
func TestMarks(t *testing.T) {
	res := played(
		ball(0, 0, "a", "p", engine.OutcomeSix, 6), ball(0, 0, "a", "p", engine.OutcomeWide, 1), ball(0, 0, "a", "p", engine.OutcomeBye, 2),
		wicket(ball(0, 0, "a", "p", "", 1), engine.DismissRunOut),
		ball(0, 1, "b", "q", engine.OutcomeFour, 4), wicket(ball(0, 4, "b", "q", "", 0), engine.DismissBowled),
		ball(1, 0, "x", "a", engine.OutcomeOne, 1), wicket(ball(1, 0, "x", "a", "", 0), engine.DismissBowled))
	same(t, "home", count(t, res, "home").Marks(), Marks{
		Runs: 14, Balls: 5, Wickets: 2, Sixes: 1, OppRuns: 1, OppBalls: 2, OppWickets: 1,
		Score: &Best{PlayerID: "p-a", Runs: 7, Balls: 3, Wickets: 1},
		Spell: &Best{PlayerID: "p-a", Runs: 1, Balls: 2, Wickets: 1},
	})
	same(t, "away", count(t, res, "away").Marks(), Marks{
		Runs: 1, Balls: 2, Wickets: 1, OppRuns: 14, OppBalls: 5, OppWickets: 2,
		Score: &Best{PlayerID: "p-x", Runs: 1, Balls: 2, Wickets: 1},
		Spell: &Best{PlayerID: "p-q", Runs: 4, Balls: 2, Wickets: 1},
	})
}

func TestMarksBest(t *testing.T) {
	bat := func(id string, runs, balls int) Line {
		return Line{PlayerID: id, Bat: &Tally{Runs: runs, Balls: balls}}
	}
	bowl := func(id string, wickets, runs int) Line {
		return Line{PlayerID: id, Bowl: &Tally{Wickets: wickets, Runs: runs, Balls: 6}}
	}
	for _, c := range []struct {
		name         string
		lines        []Line
		score, spell string
	}{
		{"most runs", []Line{bat("a", 10, 5), bat("b", 20, 30)}, "b", ""},
		{"equal runs off fewer balls", []Line{bat("a", 20, 12), bat("b", 20, 9), bat("c", 20, 10)}, "b", ""},
		{"equal on both: who batted first", []Line{bat("a", 20, 9), bat("b", 20, 9)}, "a", ""},
		{"most wickets", []Line{bowl("a", 1, 2), bowl("b", 2, 20)}, "", "b"},
		{"equal wickets for fewer runs", []Line{bowl("a", 2, 12), bowl("b", 2, 7), bowl("c", 2, 9)}, "", "b"},
		{"no runs and no wickets", []Line{bat("a", 0, 4), bowl("b", 0, 3)}, "", ""},
		{"nobody", nil, "", ""},
	} {
		m := Sheet{Lines: c.lines}.Marks()
		who := func(b *Best) string {
			if b == nil {
				return ""
			}
			return b.PlayerID
		}
		if who(m.Score) != c.score || who(m.Spell) != c.spell {
			t.Errorf("%s: score by %q and spell by %q, want %q and %q", c.name, who(m.Score), who(m.Spell), c.score, c.spell)
		}
	}
}

// The boards must not change a summary they only read.
func TestMarksLeavesSheetAlone(t *testing.T) {
	s := Sheet{Lines: []Line{{PlayerID: "a", Bat: &Tally{Runs: 5, Balls: 3}}}}
	s.Marks().Score.Runs = 99
	same(t, "the line", s.Lines[0].Bat, &Tally{Runs: 5, Balls: 3})
}
