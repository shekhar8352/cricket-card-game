package stats

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// SheetVersion says what a Sheet holds and how it is counted. Raise it when
// either changes: every match is then counted again. Version 2 added Tactics.
const SheetVersion = 2

// SheetReadable is the oldest version whose figures, apart from Tactics, are
// still right. They stay on show while the matches are counted again.
const SheetReadable = 1

// Tally adds up balls. Balls are the legal ones and Dots the legal ones without
// a run, wickets included. Whose runs and wickets they are depends on where the
// tally stands: see Sheet and Line.
type Tally struct {
	Runs    int `json:"r,omitempty"`
	Balls   int `json:"b,omitempty"`
	Wickets int `json:"w,omitempty"`
	Dots    int `json:"d,omitempty"`
	Fours   int `json:"4,omitempty"`
	Sixes   int `json:"6,omitempty"`
}

func (t *Tally) Add(o Tally) {
	t.Runs += o.Runs
	t.Balls += o.Balls
	t.Wickets += o.Wickets
	t.Dots += o.Dots
	t.Fours += o.Fours
	t.Sixes += o.Sixes
}

// Line is one cricketer's match, nil where they did nothing. A batter's runs
// leave out all extras; a bowler's leave out byes, and their wickets run outs.
type Line struct {
	PlayerID string `json:"id"`
	Bat      *Tally `json:"bat,omitempty"`
	VsPace   *Tally `json:"p,omitempty"`
	VsSpin   *Tally `json:"s,omitempty"`
	Bowl     *Tally `json:"bowl,omitempty"`
}

// Sheet is one side's match without the Super Over: what the Stats page adds up.
// The team's tallies have every run and wicket, so the phases add up to the
// innings, and so do pace and spin.
type Sheet struct {
	Bat    [3]Tally `json:"bat"` // by phase: overs 1-2, 3-4 and 5
	Bowl   [3]Tally `json:"bowl"`
	BatVs  [2]Tally `json:"batVs"`  // against pace, against spin
	BowlBy [2]Tally `json:"bowlBy"` // own pace, own spin
	Lines  []Line   `json:"lines"`  // by cricketer, whichever card they were on

	Tactics *Tactics `json:"t,omitempty"` // nil when not counted, or the match has no over calls
}

func phaseOf(over int) int {
	switch {
	case over <= 1:
		return 0
	case over <= 3:
		return 1
	}
	return 2
}

func batterRuns(b engine.BallEvent) int {
	switch b.Outcome {
	case engine.OutcomeWide, engine.OutcomeNoBall, engine.OutcomeBye:
		return 0
	}
	return b.Runs
}

func bowlerRuns(b engine.BallEvent) int {
	if b.Outcome == engine.OutcomeBye {
		return 0
	}
	return b.Runs
}

// tallies is one ball as it counts for the team, the batter and the bowler.
func tallies(b engine.BallEvent) (team, batter, bowler Tally) {
	team.Runs = b.Runs
	if b.Legal {
		team.Balls = 1
		if b.Runs == 0 {
			team.Dots = 1
		}
	}
	switch b.Outcome {
	case engine.OutcomeFour:
		team.Fours = 1
	case engine.OutcomeSix:
		team.Sixes = 1
	}
	if b.Dismissal != nil {
		team.Wickets = 1
	}
	batter, bowler = team, team
	batter.Runs, bowler.Runs = batterRuns(b), bowlerRuns(b)
	if b.Dismissal != nil && b.Dismissal.Type == engine.DismissRunOut {
		bowler.Wickets = 0
	}
	return team, batter, bowler
}

// Count adds up one side's match from its balls. cards are both teams'.
func Count(res engine.MatchResult, side string, cards []engine.Card) (Sheet, error) {
	if side != "home" && side != "away" {
		return Sheet{}, fmt.Errorf("no side %q", side)
	}
	byID := map[string]engine.Card{}
	for _, c := range cards {
		byID[c.ID] = c
	}
	s := Sheet{Lines: []Line{}}
	at := map[string]int{} // a cricketer's place in Lines
	of := func(c engine.Card) *Line {
		i, ok := at[c.PlayerID]
		if !ok {
			i = len(s.Lines)
			at[c.PlayerID] = i
			s.Lines = append(s.Lines, Line{PlayerID: c.PlayerID})
		}
		return &s.Lines[i]
	}
	add := func(to **Tally, t Tally) {
		if *to == nil {
			*to = &Tally{}
		}
		(*to).Add(t)
	}
	counted := false
	for _, b := range res.Balls {
		if b.Innings > 1 {
			continue // the Super Over
		}
		counted = true
		inn := res.Innings[b.Innings]
		if inn.BattingSide == inn.BowlingSide {
			return Sheet{}, fmt.Errorf("innings %d has no sides", b.Innings+1)
		}
		striker, ok1 := byID[b.StrikerID]
		bowler, ok2 := byID[b.BowlerID]
		if !ok1 || !ok2 {
			return Sheet{}, fmt.Errorf("ball %d: its batter or bowler is in neither team", b.Seq)
		}
		phase, kind := phaseOf(b.Over), 0
		if bowler.BowlType == engine.BowlSpin {
			kind = 1
		}
		team, bat, bowl := tallies(b)
		if inn.BattingSide != side {
			s.Bowl[phase].Add(team)
			s.BowlBy[kind].Add(team)
			add(&of(bowler).Bowl, bowl)
			continue
		}
		s.Bat[phase].Add(team)
		s.BatVs[kind].Add(team)
		if bat == (Tally{}) {
			continue // only an extra: it doesn't make this an innings for the batter
		}
		l := of(striker)
		add(&l.Bat, bat)
		if kind == 0 {
			add(&l.VsPace, bat)
		} else {
			add(&l.VsSpin, bat)
		}
	}
	if !counted {
		return Sheet{}, errors.New("no balls to count")
	}
	return s, nil
}

// Recount puts right the runs on a saved scorecard, which charges byes to the
// bowler and leaves out the run a batter completed before being run out. A match
// without balls keeps the card it has. The rows it was given are not touched.
func Recount(res *engine.MatchResult) {
	if len(res.Balls) == 0 {
		return
	}
	type key struct {
		innings int
		card    string
	}
	bat, bowl := map[key]int{}, map[key]int{}
	for _, b := range res.Balls {
		bat[key{b.Innings, b.StrikerID}] += batterRuns(b)
		bowl[key{b.Innings, b.BowlerID}] += bowlerRuns(b)
	}
	for i := range res.Innings {
		inn := &res.Innings[i]
		inn.Batters, inn.Bowlers = slices.Clone(inn.Batters), slices.Clone(inn.Bowlers)
		for j := range inn.Batters {
			inn.Batters[j].Runs = bat[key{i, inn.Batters[j].CardID}]
		}
		for j := range inn.Bowlers {
			inn.Bowlers[j].Runs = bowl[key{i, inn.Bowlers[j].CardID}]
		}
	}
}
