package season

import "github.com/sudhanshushekhar/cricket-card-game/internal/engine"

// Goal is something to do in won ranked matches. Each match that does it counts
// once, until it has been done Times times.
type Goal struct {
	ID        string
	Week      int // opens at the start of this week, and stays open until the season ends
	Times     int
	Text      string
	ByCaptain bool // counts different captains instead of matches

	met func(m *won) bool
}

// GoalsNeeded is how many finished goals earn a retired legend.
const GoalsNeeded = 16

// Goals are the same every season, four opening each week. The numbers were
// measured so that an average player needs 40 to 50 matches for GoalsNeeded.
// Once a season is running, change them only in the players' favour.
var Goals = []Goal{
	{ID: "win", Week: 1, Times: 10, Text: "Win", met: func(m *won) bool { return true }},
	{ID: "first", Week: 1, Times: 3, Text: "Win after batting first", met: func(m *won) bool { return !m.chased }},
	{ID: "chase", Week: 1, Times: 3, Text: "Win after batting second", met: func(m *won) bool { return m.chased }},
	{ID: "bat25", Week: 1, Times: 4, Text: "Win with a player scoring 25 or more", met: func(m *won) bool { return m.topScore >= 25 }},

	{ID: "captains", Week: 2, Times: 4, Text: "Win with different captains", ByCaptain: true, met: func(m *won) bool { return true }},
	{ID: "sixes", Week: 2, Times: 3, Text: "Win with 4 or more sixes", met: func(m *won) bool { return m.sixes >= 4 }},
	{ID: "wickets", Week: 2, Times: 3, Text: "Win taking 4 or more wickets", met: func(m *won) bool { return m.bowled.Wickets >= 4 }},
	{ID: "green", Week: 2, Times: 2, Text: "Win on a green seamer", met: func(m *won) bool { return m.pitch == engine.PitchGreen }},

	{ID: "dusty", Week: 3, Times: 2, Text: "Win on a dusty turner", met: func(m *won) bool { return m.pitch == engine.PitchDusty }},
	{ID: "bowlers", Week: 3, Times: 2, Text: "Win with wickets for 3 different bowlers", met: func(m *won) bool { return m.wicketTakers >= 3 }},
	{ID: "nolegend", Week: 3, Times: 3, Text: "Win with no Legend card in your team", met: func(m *won) bool { return m.legends == 0 }},
	{ID: "reads", Week: 3, Times: 4, Text: "Win with 5 or more good reads", met: func(m *won) bool { return m.reads >= 5 }},

	{ID: "flat", Week: 4, Times: 2, Text: "Win on a flat road", met: func(m *won) bool { return m.pitch == engine.PitchFlat }},
	{ID: "early", Week: 4, Times: 2, Text: "Win a chase with an over to spare", met: func(m *won) bool {
		// The target has to be reached: a side all out level early on can still win the Super Over.
		return m.chased && m.batted.Runs > m.bowled.Runs && engine.OversPerInnings*engine.BallsPerOver-m.batted.Balls >= engine.BallsPerOver
	}},
	{ID: "hands", Week: 4, Times: 3, Text: "Win with a run-out or a stumping", met: func(m *won) bool { return m.hands > 0 }},
	{ID: "humble", Week: 4, Times: 3, Text: "Win with 3 or more Silver or Bronze cards in your team", met: func(m *won) bool { return m.humble >= 3 }},

	{ID: "bowler3", Week: 5, Times: 2, Text: "Win with a bowler taking 3 or more wickets", met: func(m *won) bool { return m.bestBowling >= 3 }},
	{ID: "margin", Week: 5, Times: 2, Text: "Win by 10 or more runs", met: func(m *won) bool { return !m.chased && m.batted.Runs-m.bowled.Runs >= 10 }},
	{ID: "safe", Week: 5, Times: 3, Text: "Win losing no more than 1 wicket", met: func(m *won) bool { return m.batted.Wickets <= 1 }},
	{ID: "countries", Week: 5, Times: 2, Text: "Win with players from 5 or more countries in your team", met: func(m *won) bool { return m.countries >= 5 }},

	{ID: "fifty", Week: 6, Times: 3, Text: "Win scoring 50 or more", met: func(m *won) bool { return m.batted.Runs >= 50 }},
	{ID: "hold", Week: 6, Times: 1, Text: "Win keeping the opponent to 40 or fewer", met: func(m *won) bool { return m.bowled.Runs <= 40 }},
	{ID: "bowlcap", Week: 6, Times: 2, Text: "Win with a bowler as captain", met: func(m *won) bool { return m.captain == engine.RoleBOWL }},
	{ID: "strike", Week: 6, Times: 2, Text: "Win taking a wicket in the first over", met: func(m *won) bool { return m.earlyWicket }},
}

// won is a match as the side that won it saw it. The innings are the main ones:
// a Super Over decides who won and nothing else.
type won struct {
	batted, bowled *engine.InningsResult // the innings this side batted and bowled in
	chased         bool
	pitch          engine.Pitch
	reads          int
	captain        engine.Role

	topScore, sixes            int
	wicketTakers, bestBowling  int
	hands                      int // run-outs and stumpings
	earlyWicket                bool
	legends, humble, countries int
}

// Met is every goal a finished match moves for the side that played team, open
// or not. reads is how many of the other captain's calls it read. There are none
// for a side that didn't win.
func Met(res engine.MatchResult, side string, team engine.Lineup, reads int) []string {
	if side == "" || res.Winner != side {
		return nil
	}
	m := &won{pitch: res.Pitch, reads: reads}
	bowledIn := 0
	if res.Innings[0].BattingSide == side {
		bowledIn = 1
	}
	m.chased = bowledIn == 0
	m.batted, m.bowled = &res.Innings[1-bowledIn], &res.Innings[bowledIn]

	for _, b := range m.batted.Batters {
		m.topScore = max(m.topScore, b.Runs)
		m.sixes += b.Sixes
	}
	for _, b := range m.bowled.Bowlers {
		if b.Wickets > 0 {
			m.wicketTakers++
		}
		m.bestBowling = max(m.bestBowling, b.Wickets)
	}
	for _, f := range m.bowled.Fielders {
		m.hands += f.RunOuts + f.Stumpings
	}
	for _, b := range res.Balls {
		if b.Innings == bowledIn && b.Over == 0 && b.Dismissal != nil {
			m.earlyWicket = true
		}
	}
	countries := map[string]bool{}
	for _, c := range team.Cards {
		countries[c.Country] = true
		switch c.Rarity {
		case engine.RarityLegend:
			m.legends++
		case engine.RaritySilver, engine.RarityBronze:
			m.humble++
		}
	}
	m.countries = len(countries)
	if c := engine.CaptainOf(team); c != nil {
		m.captain = c.Role
	}

	var out []string
	for _, g := range Goals {
		if g.met(m) {
			out = append(out, g.ID)
		}
	}
	return out
}

// Finished is how many goals have been done as often as they ask, given how
// often each has been done so far.
func Finished(progress map[string]int) int {
	n := 0
	for _, g := range Goals {
		if progress[g.ID] >= g.Times {
			n++
		}
	}
	return n
}
