package engine

// Momentum: each over goes to the batting side, the bowling side or
// neither, and moves a bar one step toward the side that won it. A full bar
// gives that side a charge: one extra use of its masterstroke, in any over
// of its role, whatever the move's condition and even if it is already
// used. A side holds one charge at a time. The bar is home-positive, carries
// across the break, and is never part of the win chance. A Super Over has no
// momentum.

// MomentumRules are the numbers behind the bar.
type MomentumRules struct {
	Max          int `json:"max"`          // the bar runs from -Max (away) to +Max (home)
	RunsAbovePar int `json:"runsAbovePar"` // the batting side wins an over this far above par
	RunsBelowPar int `json:"runsBelowPar"` // the bowling side wins an over this far below par
	Wickets      int `json:"wickets"`      // the bowling side wins an over with this many wickets
}

var MomentumRule = MomentumRules{Max: 3, RunsAbovePar: 3, RunsBelowPar: 3, Wickets: 2}

// A captain plays a charged masterstroke with chance
// ChargedPlayBase + Tactics/ChargedPlayTacticsDivisor, and always in the
// innings' last over.
const (
	ChargedPlayBase           = 0.6
	ChargedPlayTacticsDivisor = 250.0
)

// overWinner is who won an over: "bat", "bowl" or "" when neither side
// did or both did. In a big over that cost wickets, the runs and the wickets
// cancel out, so only a read or the innings' result can win it.
func overWinner(runs, wickets int, parRate float64, batRead, fieldRead, chaseWon, allOut bool) string {
	r := MomentumRule
	big := float64(runs) >= parRate+float64(r.RunsAbovePar)
	bat := chaseWon || batRead || (big && wickets == 0)
	bowl := allOut || fieldRead || (!big && wickets >= r.Wickets) || float64(runs) <= parRate-float64(r.RunsBelowPar)
	switch {
	case bat && !bowl:
		return "bat"
	case bowl && !bat:
		return "bowl"
	}
	return ""
}

// parRate is the coming over's par: the pitch's par pace batting first, the
// rate still needed in a chase.
func (s *InningsState) parRate() float64 {
	if s.Target > 0 {
		return float64(s.Target-s.Runs) / float64(max(1, s.Overs-s.Over))
	}
	return float64(PitchByCode(s.Pitch).Par) / float64(OversPerInnings)
}

// scoreOver moves the bar for the over that just ended. When it fills, the
// side takes a charge, unless it still holds one: then the bar stays full.
func (s *InningsState) scoreOver(m *OverInProgress) {
	if !m.Momentum || len(s.Calls) == 0 {
		return
	}
	c := &s.Calls[len(s.Calls)-1]
	winner := overWinner(s.Runs-m.StartRuns, s.Wickets-m.StartWickets, m.ParRate, c.BatRead, c.FieldRead,
		s.Target > 0 && s.Runs >= s.Target, s.Wickets >= s.MaxWickets)
	switch winner {
	case "bat":
		c.WonBy = s.BatSide
	case "bowl":
		c.WonBy = s.BowlSide
	}
	max := MomentumRule.Max
	switch c.WonBy {
	case "home":
		s.Mem.Bar = min(s.Mem.Bar+1, max)
	case "away":
		s.Mem.Bar = maxInt(s.Mem.Bar-1, -max)
	}
	for side, full := range map[string]int{"home": max, "away": -max} {
		if c.WonBy == side && s.Mem.Bar == full && !s.Mem.Charged[side] {
			s.Mem.Charged[side], s.Mem.Bar, c.Charged = true, 0, side
		}
	}
	c.Momentum = s.Mem.Bar
}

// useStroke spends a side's masterstroke for an over: its own use when the
// move could be played without a charge, else the charge.
func (s *InningsState) useStroke(side string, m *Masterstroke, o overStart) {
	switch {
	case m == nil:
	case s.Mem.Charged[side] && (s.Mem.Used[side] || !m.triggered(o.sit, o.bowler)):
		s.Mem.Charged[side] = false
	default:
		s.Mem.Used[side] = true
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
