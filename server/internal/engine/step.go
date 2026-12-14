package engine

import (
	"errors"
	"fmt"
)

// InningsSetup is everything an innings needs before the first ball.
type InningsSetup struct {
	Seed        int64          `json:"seed"`
	Innings     int            `json:"innings"` // 0 and 1; a Super Over is 2 and 3
	BatSide     string         `json:"batSide"`
	BowlSide    string         `json:"bowlSide"`
	Target      int            `json:"target"` // -1 when batting first
	Pitch       Pitch          `json:"pitch"`
	Cond        Conditions     `json:"cond,omitempty"` // applies from the second innings on
	BatCall     BreakCall      `json:"batCall,omitempty"`
	BowlCall    BreakCall      `json:"bowlCall,omitempty"`
	Overs       int            `json:"overs"`
	MaxWickets  int            `json:"maxWickets"`
	SuperOver   bool           `json:"superOver,omitempty"`
	NoPowerplay bool           `json:"noPowerplay,omitempty"` // measurement only
	Mem         *CaptainMemory `json:"memory"`                // nil starts a fresh memory
}

// InningsState is an innings in progress. It is saved between overs (as
// JSON) and played on with PlayOver; the lineups are passed in each time.
type InningsState struct {
	InningsSetup
	Over         int                      `json:"over"` // next over to bowl, 0-based
	StrikerID    string                   `json:"strikerId"`
	NonStrikerID string                   `json:"nonStrikerId"`
	NextBat      int                      `json:"nextBat"` // batting-order index of the next batter in
	Runs         int                      `json:"runs"`
	Wickets      int                      `json:"wickets"`
	LegalBalls   int                      `json:"legalBalls"`
	Byes         int                      `json:"byes"`
	Wides        int                      `json:"wides"`
	NoBalls      int                      `json:"noBalls"`
	Seq          int                      `json:"seq"`
	DotStreak    int                      `json:"dotStreak"` // consecutive dot balls, for pressure
	FreeHit      bool                     `json:"freeHit"`
	Faced        map[string]int           `json:"faced"`    // balls faced by batter
	Reprieve     map[string]int           `json:"reprieve"` // dropped chances by batter
	Bat          map[string]*BatterScore  `json:"bat"`
	Bowl         map[string]*BowlerScore  `json:"bowl"`
	Field        map[string]*FielderScore `json:"field"`
	Calls        []OverCall               `json:"calls"`

	dice *dice
}

// OverInput is what has been decided for the next over. Empty fields are
// left to a fixed Tactics plan, then the side's game plan, then its captain.
type OverInput struct {
	Approach Approach  `json:"approach,omitempty"`
	Field    FieldPlan `json:"field,omitempty"`
}

// NewInnings starts an innings with the first two batters in the order.
func NewInnings(setup InningsSetup, batting, bowling Lineup) *InningsState {
	s := &InningsState{InningsSetup: setup, NextBat: 2}
	if s.Mem == nil {
		s.Mem = newMemory()
	}
	s.ensure()
	if len(batting.BattingOrder) > 0 {
		s.StrikerID = batting.BattingOrder[0]
	}
	if len(batting.BattingOrder) > 1 {
		s.NonStrikerID = batting.BattingOrder[1]
	}
	for _, c := range batting.Cards {
		s.Bat[c.ID] = &BatterScore{CardID: c.ID, NotOut: true}
	}
	for _, c := range bowling.Cards {
		s.Bowl[c.ID] = &BowlerScore{CardID: c.ID}
		s.Field[c.ID] = &FielderScore{CardID: c.ID, IsKeeper: c.Role == RoleWK}
	}
	return s
}

// ensure fills in maps a saved state may lack, so play never writes to nil.
func (s *InningsState) ensure() {
	if s.Faced == nil {
		s.Faced = map[string]int{}
	}
	if s.Reprieve == nil {
		s.Reprieve = map[string]int{}
	}
	if s.Bat == nil {
		s.Bat = map[string]*BatterScore{}
	}
	if s.Bowl == nil {
		s.Bowl = map[string]*BowlerScore{}
	}
	if s.Field == nil {
		s.Field = map[string]*FielderScore{}
	}
	if s.Mem == nil {
		s.Mem = newMemory()
	}
	if s.Mem.BatCalls == nil {
		s.Mem.BatCalls = map[string][]Approach{}
	}
	if s.Mem.FieldCalls == nil {
		s.Mem.FieldCalls = map[string][]FieldPlan{}
	}
	if s.Mem.Used == nil {
		s.Mem.Used = map[string]bool{}
	}
	if s.dice == nil {
		s.dice = newDice()
	}
}

// Done reports whether the innings is over: overs used up, all out, or the
// target reached.
func (s *InningsState) Done() bool {
	return s.Over >= s.Overs || s.Wickets >= s.MaxWickets || (s.Target > 0 && s.Runs >= s.Target)
}

func cardID(c *Card) string {
	if c == nil {
		return ""
	}
	return c.ID
}

// PlayOver plays the next over, or what is left of the innings within it.
func (s *InningsState) PlayOver(batting, bowling Lineup, in OverInput) ([]BallEvent, error) {
	if s.Done() {
		return nil, errors.New("the innings is over")
	}
	s.ensure()
	over := s.Over
	if over >= len(bowling.BowlingPlan) {
		return nil, fmt.Errorf("no bowler planned for over %d", over+1)
	}
	bowler := CardByID(bowling.Cards, bowling.BowlingPlan[over])
	if bowler == nil {
		return nil, fmt.Errorf("bowler %s for over %d is not in the side", bowling.BowlingPlan[over], over+1)
	}
	striker, non := CardByID(batting.Cards, s.StrikerID), CardByID(batting.Cards, s.NonStrikerID)
	if striker == nil {
		return nil, fmt.Errorf("striker %q is not in the side", s.StrikerID)
	}
	batCaptain, bowlCaptain := CaptainOf(batting), CaptainOf(bowling)
	calm := 50
	if batCaptain != nil {
		calm = CaptaincyOf(*batCaptain).Calm
	}
	cond := CondClear
	if s.Innings >= 1 {
		cond = s.Cond
	}
	sit := situation{over: over, wickets: s.Wickets, runs: s.Runs, target: s.Target}
	if s.SuperOver {
		sit.over = OversPerInnings - 1 // treat as a last over
	}

	// The captains' calls for this over. Order: the call given for the over,
	// a fixed Tactics plan (tests, odds tool), the side's game plan, then
	// the captain's own call.
	app, fld := batting.Tactics.ApproachFor(over), bowling.Tactics.FieldFor(over)
	switch {
	case in.Approach != "":
		app = in.Approach
	case len(batting.Tactics.BatApproach) == 0:
		if st, ok := planStep(s.BatCall, sit, bowler, striker, bowling, true); ok && !s.SuperOver {
			app = approachOf(st)
		} else if batCaptain != nil {
			app = chooseApproach(s.dice.at(s.Seed, s.Innings, over, slotBatCall), *batCaptain, sit, s.Mem.FieldCalls[s.BowlSide], s.BatCall)
		}
	}
	switch {
	case in.Field != "":
		fld = in.Field
	case len(bowling.Tactics.FieldPlan) == 0:
		if st, ok := planStep(s.BowlCall, sit, bowler, striker, bowling, false); ok && !s.SuperOver {
			fld = fieldOf(st)
		} else if bowlCaptain != nil {
			fld = chooseField(s.dice.at(s.Seed, s.Innings, over, slotFieldCall), *bowlCaptain, sit, s.Mem.BatCalls[s.BatSide], s.BowlCall)
		}
	}
	call := OverCall{Over: over, Approach: app, Field: fld, BatRead: app == BestApproachVs(fld), FieldRead: fld == BestFieldVs(app)}

	// At most one masterstroke per side per match.
	var batStroke, bowlStroke *Masterstroke
	if !s.SuperOver {
		if batCaptain != nil && !s.Mem.Used[s.BatSide] {
			if m, ok := maybeMasterstroke(s.dice.at(s.Seed, s.Innings, over, slotBatStroke), *batCaptain, "bat", sit, bowler); ok {
				batStroke, s.Mem.Used[s.BatSide] = &m, true
				call.Masterstroke, call.MasterstrokeBy = m.Name, "bat"
			}
		}
		if bowlCaptain != nil && !s.Mem.Used[s.BowlSide] && batStroke == nil {
			if m, ok := maybeMasterstroke(s.dice.at(s.Seed, s.Innings, over, slotBowlStroke), *bowlCaptain, "bowl", sit, bowler); ok {
				bowlStroke, s.Mem.Used[s.BowlSide] = &m, true
				call.Masterstroke, call.MasterstrokeBy = m.Name, "bowl"
			}
		}
	}
	s.Calls = append(s.Calls, call)
	s.Mem.BatCalls[s.BatSide] = append(s.Mem.BatCalls[s.BatSide], app)
	s.Mem.FieldCalls[s.BowlSide] = append(s.Mem.FieldCalls[s.BowlSide], fld)

	var events []BallEvent
	legalInOver := 0
	for delivery := 0; legalInOver < BallsPerOver && s.Wickets < s.MaxWickets; delivery++ {
		if s.Target > 0 && s.Runs >= s.Target {
			break
		}
		tc := ballTactics{
			approach: app, field: fld, pressure: s.DotStreak, pitch: s.Pitch, cond: cond,
			freeHit: s.FreeHit, link: Link(striker, non), calm: calm,
			armband:   batCaptain != nil && striker.ID == batCaptain.ID,
			batStroke: batStroke, bowlStroke: bowlStroke,
			rival:     bowling.Rivals[bowler.PlayerID+"|"+striker.PlayerID] >= RivalDismissals,
			powerplay: !s.SuperOver && !s.NoPowerplay && PhaseOf(over) == PhasePowerplay,
		}
		ev := resolveBall(s.dice.at(s.Seed, s.Innings, over, delivery), s.Innings, over, legalInOver, s.Seq,
			striker, non, bowler, batting, bowling, s.Wickets, s.Runs, s.Target, s.Faced[striker.ID], s.Reprieve[striker.ID], tc)
		if batStroke != nil {
			ev.Masterstroke, ev.MasterstrokeBy = batStroke.Name, "bat"
		} else if bowlStroke != nil {
			ev.Masterstroke, ev.MasterstrokeBy = bowlStroke.Name, "bowl"
		}
		// A no-ball earns a free hit; it carries over wides until a legal ball is bowled.
		if ev.Outcome == OutcomeNoBall {
			s.FreeHit = true
		} else if ev.Legal {
			s.FreeHit = false
		}
		if ev.Legal && ev.Runs == 0 && ev.Dismissal == nil {
			s.DotStreak++
		} else {
			s.DotStreak = 0
		}
		ev.Score = s.Runs + ev.Runs
		ev.Wickets = s.Wickets
		if ev.Dismissal != nil {
			ev.Wickets++
		}
		events = append(events, ev)
		s.Seq++
		striker, non = s.record(ev, striker, non, bowler, batting, bowling)
		if ev.Legal {
			legalInOver++
		}
	}
	if striker != nil && non != nil {
		striker, non = non, striker // ends change at the end of the over
	}
	s.StrikerID, s.NonStrikerID = cardID(striker), cardID(non)
	s.Over++
	return events, nil
}

// record adds a delivery to the scorecard and returns the batters at the
// crease afterwards (striker is nil once the innings has no batter left).
func (s *InningsState) record(ev BallEvent, striker, non, bowler *Card, batting, bowling Lineup) (*Card, *Card) {
	bs := s.Bat[striker.ID]
	bo := s.Bowl[bowler.ID]
	if ev.Legal {
		s.LegalBalls++
		bs.Balls++
		s.Faced[striker.ID]++
		bo.Balls++
	}
	s.Runs += ev.Runs
	bo.Runs += ev.Runs
	switch ev.Extras.Type {
	case ExtraWide:
		s.Wides += ev.Extras.Runs
	case ExtraNoBall:
		s.NoBalls += ev.Extras.Runs
	case ExtraBye:
		s.Byes += ev.Extras.Runs
	}
	switch {
	case ev.Outcome == OutcomeFour:
		bs.Fours++
		bs.Runs += ev.Runs
	case ev.Outcome == OutcomeSix:
		bs.Sixes++
		bs.Runs += ev.Runs
	case ev.Legal && ev.Dismissal == nil && ev.Extras.Type != ExtraBye:
		bs.Runs += ev.Runs // byes don't count to the batter
	}

	if ev.FieldingSave && ev.Shot.Zone != ZonePitch && ev.Shot.Zone != ZoneWicketKeep {
		if f := ZoneFielder(bowling.Cards, bowler.ID, ev.Shot.Zone); f != nil {
			s.Field[f.ID].RunsSaved++
		}
	}
	if ev.Chance != nil {
		if fs := s.Field[ev.Chance.FielderID]; fs != nil {
			if ev.Chance.Converted {
				switch ev.Chance.Type {
				case ChanceCaught, ChanceCaughtBehind, ChanceCaughtBowled:
					fs.Catches++
				case ChanceStumped:
					fs.Stumpings++
				}
			} else {
				fs.Drops++
				s.Reprieve[striker.ID]++
			}
		}
	}
	if ev.Dismissal == nil {
		if ev.Runs%2 == 1 {
			striker, non = non, striker
		}
		return striker, non
	}
	if ev.Dismissal.Type == DismissRunOut && ev.Dismissal.FielderID != "" {
		if fs := s.Field[ev.Dismissal.FielderID]; fs != nil {
			fs.RunOuts++
		}
	}
	if ev.Dismissal.Type != DismissRunOut {
		bo.Wickets++
	}
	bs.Dismissal = ev.Dismissal
	bs.NotOut = false
	s.Wickets++
	if s.NextBat < len(batting.BattingOrder) && s.Wickets < s.MaxWickets {
		striker = CardByID(batting.Cards, batting.BattingOrder[s.NextBat])
		s.NextBat++
	} else {
		striker = nil
	}
	return striker, non
}

// Result is the innings scorecard so far.
func (s *InningsState) Result(batting, bowling Lineup) InningsResult {
	inn := InningsResult{
		BattingSide: s.BatSide,
		BowlingSide: s.BowlSide,
		Runs:        s.Runs,
		Wickets:     s.Wickets,
		Balls:       s.LegalBalls,
		Byes:        s.Byes,
		Wides:       s.Wides,
		NoBalls:     s.NoBalls,
		Declared:    s.Wickets >= s.MaxWickets,
		Calls:       append([]OverCall(nil), s.Calls...),
	}
	for _, id := range batting.BattingOrder {
		if b := s.Bat[id]; b != nil {
			inn.Batters = append(inn.Batters, *b)
		}
	}
	for _, id := range bowling.BowlingPlan {
		if b := s.Bowl[id]; b != nil && !containsBowler(inn.Bowlers, id) {
			bc := *b
			bc.Overs = float64(bc.Balls/6) + float64(bc.Balls%6)/10
			inn.Bowlers = append(inn.Bowlers, bc)
		}
	}
	// Keeper first in the fielding table.
	if wk := Keeper(bowling.Cards); wk != nil {
		if f := s.Field[wk.ID]; f != nil {
			inn.Fielders = append(inn.Fielders, *f)
		}
	}
	for _, c := range bowling.Cards {
		if c.Role == RoleWK {
			continue
		}
		if f := s.Field[c.ID]; f != nil {
			inn.Fielders = append(inn.Fielders, *f)
		}
	}
	return inn
}
