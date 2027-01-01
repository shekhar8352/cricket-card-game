package stats

import "cmp"

// Best is what one cricketer did in a match, or a team.
type Best struct {
	PlayerID             string
	Runs, Balls, Wickets int
}

// Marks are one side's match in plain numbers, for comparing players.
type Marks struct {
	Runs, Balls, Wickets, Sixes   int   // the team's batting
	OppRuns, OppBalls, OppWickets int   // its bowling
	Score                         *Best // most runs, then fewest balls; nil without a run
	Spell                         *Best // most wickets, then fewest runs; nil without a wicket
}

// Marks adds up the summary. Of two equal scores or spells, the first in the
// summary counts.
func (s Sheet) Marks() Marks {
	var bat, bowl Tally
	for i := range s.Bat {
		bat.Add(s.Bat[i])
		bowl.Add(s.Bowl[i])
	}
	m := Marks{
		Runs: bat.Runs, Balls: bat.Balls, Wickets: bat.Wickets, Sixes: bat.Sixes,
		OppRuns: bowl.Runs, OppBalls: bowl.Balls, OppWickets: bowl.Wickets,
	}
	for _, l := range s.Lines {
		if t := l.Bat; t != nil && t.Runs > 0 {
			if b := bestOf(l, *t); m.Score == nil || byScore(b, *m.Score) < 0 {
				m.Score = &b
			}
		}
		if t := l.Bowl; t != nil && t.Wickets > 0 {
			if b := bestOf(l, *t); m.Spell == nil || bySpell(b, *m.Spell) < 0 {
				m.Spell = &b
			}
		}
	}
	return m
}

func bestOf(l Line, t Tally) Best {
	return Best{PlayerID: l.PlayerID, Runs: t.Runs, Balls: t.Balls, Wickets: t.Wickets}
}

// The better of two comes first in these orders.

func byTotal(a, b Best) int {
	return cmp.Or(cmp.Compare(b.Runs, a.Runs), cmp.Compare(a.Wickets, b.Wickets))
}
func byScore(a, b Best) int {
	return cmp.Or(cmp.Compare(b.Runs, a.Runs), cmp.Compare(a.Balls, b.Balls))
}
func bySpell(a, b Best) int {
	return cmp.Or(cmp.Compare(b.Wickets, a.Wickets), cmp.Compare(a.Runs, b.Runs))
}
