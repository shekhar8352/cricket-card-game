package engine

import (
	"errors"
	"fmt"
)

// InningsSetup is everything an innings needs before the first ball.
type InningsSetup struct {
	Seed        int64      `json:"seed,string"`
	Innings     int        `json:"innings"` // 0 and 1; a Super Over is 2 and 3
	BatSide     string     `json:"batSide"`
	BowlSide    string     `json:"bowlSide"`
	Target      int        `json:"target"` // -1 when batting first
	Pitch       Pitch      `json:"pitch"`
	Cond        Conditions `json:"cond,omitempty"` // applies from the second innings on
	BatCall     BreakCall  `json:"batCall,omitempty"`
	BowlCall    BreakCall  `json:"bowlCall,omitempty"`
	Overs       int        `json:"overs"`
	MaxWickets  int        `json:"maxWickets"`
	SuperOver   bool       `json:"superOver,omitempty"`
	NoPowerplay bool       `json:"noPowerplay,omitempty"` // measurement only
	// ReviewDecisions: a close call stops play for the side that may review
	// it (DecisionReview); off, its captain decides at once.
	ReviewDecisions bool           `json:"reviewDecisions,omitempty"`
	Mem             *CaptainMemory `json:"memory"` // nil starts a fresh memory
}

// InningsState is an innings in progress. It is saved between decisions (as
// JSON) and played on with Play; the lineups are passed in each time.
type InningsState struct {
	InningsSetup
	Over         int                      `json:"over"` // next over to bowl, 0-based
	StrikerID    string                   `json:"strikerId"`
	NonStrikerID string                   `json:"nonStrikerId"`
	In           []string                 `json:"in"` // batters who have come in, in order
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
	Bowled       []string                 `json:"bowled"`          // bowler of each over started
	NextBowler   string                   `json:"nextBowler"`      // who bowls the next over not yet started
	Hands        map[string][]string      `json:"hands,omitempty"` // side -> tactic cards still in hand
	Dealt        bool                     `json:"dealt,omitempty"` // hands were dealt (states saved before tactic cards hold none)
	Mid          *OverInProgress          `json:"mid,omitempty"`
	ReviewLost   map[string]bool          `json:"reviewLost,omitempty"` // side -> lost its review this innings

	dice *dice
}

// OverInput is each side's call for the next over. A nil side, and any empty
// part of a side's call, is left to a fixed Tactics plan, then the side's game
// plan, then its captain.
type OverInput struct {
	Bat  *SideCall `json:"bat,omitempty"`
	Bowl *SideCall `json:"bowl,omitempty"`
}

// SideCall is one side's call for an over. The batting side sets Approach;
// the bowling side sets Field and names who bowls the over after this one.
// Either may play its masterstroke (see StrokeOptions) and one tactic card
// (see CardOptions). A side that makes a call plays its masterstroke only
// with Stroke, and a card only by naming it.
type SideCall struct {
	Approach   Approach  `json:"approach,omitempty"`
	Field      FieldPlan `json:"field,omitempty"`
	NextBowler string    `json:"nextBowler,omitempty"`
	Stroke     bool      `json:"stroke,omitempty"` // play the side's masterstroke this over
	Card       string    `json:"card,omitempty"`   // tactic card to play this over, from the side's hand
}

// NewInnings starts an innings with the first two batters in the order.
func NewInnings(setup InningsSetup, batting, bowling Lineup) (*InningsState, error) {
	if setup.Overs <= 0 || setup.MaxWickets <= 0 {
		return nil, fmt.Errorf("an innings needs overs and wickets (got %d and %d)", setup.Overs, setup.MaxWickets)
	}
	order := batting.BattingOrder
	if len(order) < 2 {
		return nil, fmt.Errorf("an innings needs two batters (got %d)", len(order))
	}
	s := &InningsState{InningsSetup: setup, StrikerID: order[0], NonStrikerID: order[1], In: []string{order[0], order[1]}}
	if len(bowling.BowlingPlan) > 0 {
		s.NextBowler = bowling.BowlingPlan[0]
	}
	s.ensure(batting, bowling)
	s.dealHands(batting, bowling)
	return s, nil
}

// ensure fills in what a saved state may lack, so play never writes to nil:
// its maps, and a scorecard entry for every card in the two lineups.
func (s *InningsState) ensure(batting, bowling Lineup) {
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
	for _, c := range batting.Cards {
		if s.Bat[c.ID] == nil {
			s.Bat[c.ID] = &BatterScore{CardID: c.ID, NotOut: true}
		}
	}
	for _, c := range bowling.Cards {
		if s.Bowl[c.ID] == nil {
			s.Bowl[c.ID] = &BowlerScore{CardID: c.ID}
		}
		if s.Field[c.ID] == nil {
			s.Field[c.ID] = &FielderScore{CardID: c.ID, IsKeeper: c.Role == RoleWK}
		}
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
	if s.Mem.Charged == nil {
		s.Mem.Charged = map[string]bool{}
	}
	if s.ReviewLost == nil {
		s.ReviewLost = map[string]bool{}
	}
	if s.Hands == nil {
		s.Hands = map[string][]string{}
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

// DecisionKind is what an innings is waiting for.
type DecisionKind string

const (
	DecisionOver       DecisionKind = "over"        // both sides' calls for the next over
	DecisionNextBatter DecisionKind = "next_batter" // the batting side sends in a batter
	DecisionReview     DecisionKind = "review"      // a side may review a close call
)

// Decision is what an innings is waiting for before it can play on.
type Decision struct {
	Kind    DecisionKind `json:"kind"`
	Over    int          `json:"over"`              // 0-based: the over the decision is for
	Side    string       `json:"side,omitempty"`    // next_batter: the batting side
	Options []string     `json:"options,omitempty"` // next_batter: batters not yet in, in order
	// over: who bowls this over, and who the bowling side may name for the
	// over after (none in the last over).
	Bowler      string   `json:"bowler,omitempty"`
	NextBowlers []string `json:"nextBowlers,omitempty"`
	// review: the close call, the umpire's ball and the cue.
	Review *ReviewPrompt `json:"review,omitempty"`
}

// OverInProgress is an over stopped part-way, for a next-batter pick or a
// review: its calls, and how far it has got. Its bowler is the last in Bowled.
type OverInProgress struct {
	Approach   Approach      `json:"approach"`
	Field      FieldPlan     `json:"field"`
	BatStroke  *Masterstroke `json:"batStroke,omitempty"`
	BowlStroke *Masterstroke `json:"bowlStroke,omitempty"`
	BatCard    *TacticCard   `json:"batCard,omitempty"`
	BowlCard   *TacticCard   `json:"bowlCard,omitempty"`
	Legal      int           `json:"legal"`    // legal balls bowled
	Delivery   int           `json:"delivery"` // deliveries bowled, wides and no-balls included
	// The over's start, for momentum (absent in overs saved before it).
	Momentum     bool    `json:"momentum,omitempty"`
	StartRuns    int     `json:"startRuns,omitempty"`
	StartWickets int     `json:"startWickets,omitempty"`
	ParRate      float64 `json:"parRate,omitempty"`
	// A close call waiting for a review decision, the ball not yet recorded.
	Pending *ReviewPrompt `json:"pending,omitempty"`
}

// Pending is the decision the innings is waiting for. It is nil when there
// is none: the innings is over, or a paused over is ready to play on.
func (s *InningsState) Pending(batting, bowling Lineup) *Decision {
	switch {
	case s.Done():
		return nil
	case s.pendingReview() != nil:
		p := s.pendingReview()
		return &Decision{Kind: DecisionReview, Over: s.Over, Side: p.Side, Review: p}
	case s.StrikerID == "" || s.NonStrikerID == "":
		return &Decision{Kind: DecisionNextBatter, Over: s.Over, Side: s.BatSide, Options: s.yetToBat(batting)}
	case s.Mid != nil:
		return nil
	}
	return &Decision{Kind: DecisionOver, Over: s.Over, Bowler: s.NextBowler, NextBowlers: s.NextBowlerOptions(bowling)}
}

// NextBowlerOptions lists who the bowling side may name, in this over's
// call, to bowl the over after, in card order: nil in the last over, or
// while an over is under way.
func (s *InningsState) NextBowlerOptions(bowling Lineup) []string {
	bowled := append(append([]string(nil), s.Bowled...), s.NextBowler)
	if s.Done() || s.Mid != nil || len(bowled) >= s.Overs {
		return nil
	}
	return BowlerOptions(bowling, bowled)
}

// yetToBat lists the batters not yet in, in batting order.
func (s *InningsState) yetToBat(batting Lineup) []string {
	var out []string
	for _, id := range batting.BattingOrder {
		if !containsID(s.In, id) {
			out = append(out, id)
		}
	}
	return out
}

// SetNextBatter sends in the next batter; "" sends the next in the order.
func (s *InningsState) SetNextBatter(batting Lineup, id string) error {
	if s.Done() || (s.StrikerID != "" && s.NonStrikerID != "") {
		return errors.New("no batter is needed")
	}
	opts := s.yetToBat(batting)
	if id == "" && len(opts) > 0 {
		id = opts[0]
	}
	if !containsID(opts, id) {
		return fmt.Errorf("%q can't come in to bat", id)
	}
	if s.StrikerID == "" {
		s.StrikerID = id
	} else {
		s.NonStrikerID = id
	}
	s.In = append(s.In, id)
	return nil
}

// CheckCall reports whether Play would accept in at the over decision now
// pending, without playing it: nil, or the error Play would give. It
// changes nothing, so a call can be checked before the other side answers.
func (s *InningsState) CheckCall(batting, bowling Lineup, in OverInput) error {
	switch {
	case s.Done():
		return errors.New("the innings is over")
	case s.StrikerID == "" || s.NonStrikerID == "":
		return errors.New("waiting for the next batter")
	case s.Mid != nil:
		return fmt.Errorf("over %d is under way: its calls are made", s.Over+1)
	}
	o, err := s.overStartFor(batting, bowling)
	if err != nil {
		return err
	}
	if err := s.checkCall(o, in); err != nil {
		return err
	}
	_, err = s.nextBowler(bowling, o.bowled, in.Bowl)
	return err
}

// PlayToEnd plays the rest of the innings with every decision left to the
// captains and game plans.
func (s *InningsState) PlayToEnd(batting, bowling Lineup) ([]BallEvent, error) {
	var events []BallEvent
	for !s.Done() {
		if d := s.Pending(batting, bowling); d != nil && d.Kind == DecisionNextBatter {
			if err := s.SetNextBatter(batting, ""); err != nil {
				return events, err
			}
			continue
		}
		if d := s.Pending(batting, bowling); d != nil && d.Kind == DecisionReview {
			if err := s.SetReview(batting, bowling, s.AutoReview(batting, bowling)); err != nil {
				return events, err
			}
		}
		evs, err := s.Play(batting, bowling, OverInput{})
		events = append(events, evs...)
		if err != nil {
			return events, err
		}
	}
	return events, nil
}

// Play plays on to the next decision: the end of the over, a wicket that
// leaves the batting side a choice of batter, or a close call a side may
// review. A new over takes in, the sides' calls for it; an over resumed
// after a pick or a review takes none.
func (s *InningsState) Play(batting, bowling Lineup, in OverInput) ([]BallEvent, error) {
	switch {
	case s.Done():
		return nil, errors.New("the innings is over")
	case s.pendingReview() != nil:
		return nil, errors.New("waiting for a review decision")
	case s.StrikerID == "" || s.NonStrikerID == "":
		return nil, errors.New("waiting for the next batter")
	case s.Mid != nil && (in.Bat != nil || in.Bowl != nil):
		return nil, fmt.Errorf("over %d is under way: its calls are made", s.Over+1)
	}
	s.ensure(batting, bowling)
	if s.Mid == nil {
		if err := s.startOver(batting, bowling, in); err != nil {
			return nil, err
		}
	}
	return s.playOn(batting, bowling)
}

// overStart is what the calls for the next over are made from.
type overStart struct {
	over                    int
	bowler, striker         *Card
	batCaptain, bowlCaptain *Card
	sit                     situation
	bowled                  []string // the overs' bowlers, this over's included
}

func (s *InningsState) overStartFor(batting, bowling Lineup) (overStart, error) {
	o := overStart{over: s.Over}
	bowlerID := s.NextBowler
	if bowlerID == "" && o.over < len(bowling.BowlingPlan) {
		bowlerID = bowling.BowlingPlan[o.over]
	}
	if bowlerID == "" {
		return o, fmt.Errorf("no bowler named for over %d", o.over+1)
	}
	if o.bowler = CardByID(bowling.Cards, bowlerID); o.bowler == nil {
		return o, fmt.Errorf("bowler %s for over %d is not in the side", bowlerID, o.over+1)
	}
	if o.striker = CardByID(batting.Cards, s.StrikerID); o.striker == nil {
		return o, fmt.Errorf("striker %q is not in the side", s.StrikerID)
	}
	o.bowled = append(append([]string(nil), s.Bowled...), bowlerID)
	o.batCaptain, o.bowlCaptain = CaptainOf(batting), CaptainOf(bowling)
	o.sit = situation{over: o.over, wickets: s.Wickets, runs: s.Runs, target: s.Target}
	if s.SuperOver {
		o.sit.over = OversPerInnings - 1 // treat as a last over
	}
	return o, nil
}

// captainApproach is the batting side's approach with the call left to it:
// a fixed Tactics plan (tests, odds tool), its game plan, then its captain.
func (s *InningsState) captainApproach(batting, bowling Lineup, o overStart) Approach {
	app := batting.Tactics.ApproachFor(o.over)
	if len(batting.Tactics.BatApproach) == 0 {
		if st, ok := planStep(s.BatCall, o.sit, o.bowler, o.striker, bowling, true); ok && !s.SuperOver {
			app = approachOf(st)
		} else if o.batCaptain != nil {
			app = chooseApproach(s.dice.at(s.Seed, s.Innings, o.over, slotBatCall), *o.batCaptain, o.sit, s.Mem.FieldCalls[s.BowlSide], s.BatCall)
		}
	}
	return app
}

// captainField is the bowling side's field with the call left to it.
func (s *InningsState) captainField(bowling Lineup, o overStart) FieldPlan {
	fld := bowling.Tactics.FieldFor(o.over)
	if len(bowling.Tactics.FieldPlan) == 0 {
		if st, ok := planStep(s.BowlCall, o.sit, o.bowler, o.striker, bowling, false); ok && !s.SuperOver {
			fld = fieldOf(st)
		} else if o.bowlCaptain != nil {
			fld = chooseField(s.dice.at(s.Seed, s.Innings, o.over, slotFieldCall), *o.bowlCaptain, o.sit, s.Mem.BatCalls[s.BatSide], s.BowlCall)
		}
	}
	return fld
}

// strokeSide is one side's captain, name and dice slot for masterstrokes.
func (s *InningsState) strokeSide(o overStart, bat bool) (captain *Card, side, kind string, slot int) {
	if bat {
		return o.batCaptain, s.BatSide, "bat", slotBatStroke
	}
	return o.bowlCaptain, s.BowlSide, "bowl", slotBowlStroke
}

// captainStroke is the masterstroke a side's captain plays this over, if
// any. Captains time it themselves and may play it off its condition.
func (s *InningsState) captainStroke(o overStart, bat bool) *Masterstroke {
	captain, side, kind, slot := s.strokeSide(o, bat)
	if s.SuperOver || captain == nil || (s.Mem.Used[side] && !s.Mem.Charged[side]) {
		return nil
	}
	rng := s.dice.at(s.Seed, s.Innings, o.over, slot)
	if m, ok := MasterstrokeByCode(CaptaincyOf(*captain).Masterstroke); ok && m.Side == kind && s.Mem.Charged[side] {
		// A charged move: played soon, and never left unplayed.
		if o.over == s.Overs-1 || rng.Float64() < ChargedPlayBase+float64(effectiveTactics(*captain, 0))/ChargedPlayTacticsDivisor {
			return &m
		}
		return nil
	}
	if m, ok := maybeMasterstroke(rng, *captain, kind, o.sit, o.bowler); ok {
		return &m
	}
	return nil
}

// strokeOption is the masterstroke a side may call this over: its captain's
// move, for this side's role in the innings, either unused with its condition
// met or charged by a full momentum bar.
func (s *InningsState) strokeOption(o overStart, bat bool) *Masterstroke {
	captain, side, kind, _ := s.strokeSide(o, bat)
	if s.SuperOver || captain == nil || (s.Mem.Used[side] && !s.Mem.Charged[side]) {
		return nil
	}
	m, ok := MasterstrokeByCode(CaptaincyOf(*captain).Masterstroke)
	if !ok || m.Side != kind || (!m.triggered(o.sit, o.bowler) && !s.Mem.Charged[side]) {
		return nil
	}
	return &m
}

func validApproach(a Approach) bool {
	return a == ApproachDefend || a == ApproachBalanced || a == ApproachAttack
}

func validField(f FieldPlan) bool {
	return f == FieldDefend || f == FieldBalanced || f == FieldAttack
}

// checkCall refuses calls that aren't real calls, or that a side doesn't
// own. The next bowler is checked by nextBowler.
func (s *InningsState) checkCall(o overStart, in OverInput) error {
	if c := in.Bat; c != nil {
		switch {
		case c.Field != "" || c.NextBowler != "":
			return errors.New("the batting side calls only its approach, masterstroke and card")
		case c.Approach != "" && !validApproach(c.Approach):
			return fmt.Errorf("%q is not an approach", c.Approach)
		case c.Stroke && s.strokeOption(o, true) == nil:
			return errors.New("the batting side's masterstroke can't be played this over")
		}
		if err := s.checkCard(c.Card, s.BatSide, "bat", o.bowler); err != nil {
			return err
		}
	}
	if c := in.Bowl; c != nil {
		switch {
		case c.Approach != "":
			return errors.New("the bowling side calls only its field, next bowler, masterstroke and card")
		case c.Field != "" && !validField(c.Field):
			return fmt.Errorf("%q is not a field", c.Field)
		case c.Stroke && s.strokeOption(o, false) == nil:
			return errors.New("the bowling side's masterstroke can't be played this over")
		}
		if err := s.checkCard(c.Card, s.BowlSide, "bowl", o.bowler); err != nil {
			return err
		}
	}
	return nil
}

// startOver makes the calls for the next over and names its successor's
// bowler. It changes nothing if it returns an error.
func (s *InningsState) startOver(batting, bowling Lineup, in OverInput) error {
	o, err := s.overStartFor(batting, bowling)
	if err != nil {
		return err
	}
	if err := s.checkCall(o, in); err != nil {
		return err
	}
	nextBowler, err := s.nextBowler(bowling, o.bowled, in.Bowl)
	if err != nil {
		return err
	}

	// A side's call stands; what it leaves empty, its captain decides.
	app, fld := s.captainApproach(batting, bowling, o), s.captainField(bowling, o)
	if in.Bat != nil && in.Bat.Approach != "" {
		app = in.Bat.Approach
	}
	if in.Bowl != nil && in.Bowl.Field != "" {
		fld = in.Bowl.Field
	}
	m := &OverInProgress{Approach: app, Field: fld,
		Momentum: !s.SuperOver, StartRuns: s.Runs, StartWickets: s.Wickets, ParRate: s.parRate()}

	// Each side has one use of its masterstroke a match, and one more for
	// each momentum charge. A side that made its call plays its move only if
	// it said so; a captain left to it times its own, and the bowling captain
	// holds back when the batters play one.
	if in.Bat == nil {
		m.BatStroke = s.captainStroke(o, true)
	} else if in.Bat.Stroke {
		m.BatStroke = s.strokeOption(o, true)
	}
	if in.Bowl == nil {
		if m.BatStroke == nil {
			m.BowlStroke = s.captainStroke(o, false)
		}
	} else if in.Bowl.Stroke {
		m.BowlStroke = s.strokeOption(o, false)
	}

	// A side that made its call plays a card only if it named one; a
	// captain left to it picks its own.
	batCard, bowlCard := s.captainCard(o, true), s.captainCard(o, false)
	if in.Bat != nil {
		batCard = in.Bat.Card
	}
	if in.Bowl != nil {
		bowlCard = in.Bowl.Card
	}
	m.BatCard, m.BowlCard = s.playCard(batCard, s.BatSide), s.playCard(bowlCard, s.BowlSide)

	call := OverCall{Over: o.over, Approach: app, Field: fld, BatRead: app == BestApproachVs(fld), FieldRead: fld == BestFieldVs(app)}
	call.Masterstroke, call.MasterstrokeBy, call.BowlStroke = m.strokeNames()
	call.BatCard, call.BowlCard = m.cardCodes()
	s.useStroke(s.BatSide, m.BatStroke, o)
	s.useStroke(s.BowlSide, m.BowlStroke, o)
	s.Calls = append(s.Calls, call)
	s.Mem.BatCalls[s.BatSide] = append(s.Mem.BatCalls[s.BatSide], app)
	s.Mem.FieldCalls[s.BowlSide] = append(s.Mem.FieldCalls[s.BowlSide], fld)
	s.Bowled, s.NextBowler, s.Mid = o.bowled, nextBowler, m
	return nil
}

// cardCodes are the codes of the over's tactic cards ("" for none).
func (m *OverInProgress) cardCodes() (bat, bowl string) {
	if m.BatCard != nil {
		bat = m.BatCard.Code
	}
	if m.BowlCard != nil {
		bowl = m.BowlCard.Code
	}
	return bat, bowl
}

// strokeNames is how an over's masterstrokes are recorded: the batting
// side's if it played one, else the bowling side's; when both sides played
// one, the bowling side's goes in bowlStroke.
func (m *OverInProgress) strokeNames() (name, by, bowlStroke string) {
	switch {
	case m.BatStroke != nil && m.BowlStroke != nil:
		return m.BatStroke.Name, "bat", m.BowlStroke.Name
	case m.BatStroke != nil:
		return m.BatStroke.Name, "bat", ""
	case m.BowlStroke != nil:
		return m.BowlStroke.Name, "bowl", ""
	}
	return "", "", ""
}

// AutoCall is the call a side's captain makes for the next over if the
// call is left to it: side "bat" or "bowl". For the bowling side it assumes
// the batting side's call is left to its captain too. In an over already
// under way it is the call in force.
func (s *InningsState) AutoCall(batting, bowling Lineup, side string) SideCall {
	if s.Done() || (side != "bat" && side != "bowl") {
		return SideCall{}
	}
	s.ensure(batting, bowling)
	if m := s.Mid; m != nil {
		bat, bowl := m.cardCodes()
		if side == "bat" {
			return SideCall{Approach: m.Approach, Stroke: m.BatStroke != nil, Card: bat}
		}
		return SideCall{Field: m.Field, NextBowler: s.NextBowler, Stroke: m.BowlStroke != nil, Card: bowl}
	}
	o, err := s.overStartFor(batting, bowling)
	if err != nil {
		return SideCall{}
	}
	batStroke := s.captainStroke(o, true)
	if side == "bat" {
		return SideCall{Approach: s.captainApproach(batting, bowling, o), Stroke: batStroke != nil, Card: s.captainCard(o, true)}
	}
	next, _ := s.nextBowler(bowling, o.bowled, nil)
	return SideCall{Field: s.captainField(bowling, o), NextBowler: next,
		Stroke: batStroke == nil && s.captainStroke(o, false) != nil, Card: s.captainCard(o, false)}
}

// StrokeOptions are the masterstroke codes each side may call for the next
// over; "" when it has none (the other side's kind, or with no charge: used
// or its condition not met).
func (s *InningsState) StrokeOptions(batting, bowling Lineup) (bat, bowl string) {
	if s.Done() || s.Mid != nil {
		return "", ""
	}
	s.ensure(batting, bowling)
	o, err := s.overStartFor(batting, bowling)
	if err != nil {
		return "", ""
	}
	if m := s.strokeOption(o, true); m != nil {
		bat = m.Code
	}
	if m := s.strokeOption(o, false); m != nil {
		bowl = m.Code
	}
	return bat, bowl
}

// playOn bowls the over in progress until it ends, the innings ends, a
// wicket leaves the batting side a choice of batter, or a side may review a
// close call.
func (s *InningsState) playOn(batting, bowling Lineup) ([]BallEvent, error) {
	m, over := s.Mid, s.Over
	bowler := CardByID(bowling.Cards, s.Bowled[len(s.Bowled)-1])
	striker, non := CardByID(batting.Cards, s.StrikerID), CardByID(batting.Cards, s.NonStrikerID)
	if bowler == nil || striker == nil || non == nil {
		return nil, fmt.Errorf("over %d: a player at the crease or bowling is not in the sides", over+1)
	}
	batCaptain := CaptainOf(batting)
	calm := 50
	if batCaptain != nil {
		calm = CaptaincyOf(*batCaptain).Calm
	}
	cond := CondClear
	if s.Innings >= 1 {
		cond = s.Cond
	}
	keeper := Keeper(bowling.Cards)

	var events []BallEvent
	for m.Legal < BallsPerOver && s.Wickets < s.MaxWickets {
		if s.Target > 0 && s.Runs >= s.Target {
			break
		}
		var ev BallEvent
		if p := m.Pending; p != nil {
			// A close call answered: record it now.
			ev = p.Ball
			s.applyReview(&ev, p, s.reviewDice(p, bowler), *p.Answer, striker, bowler, keeper)
			m.Pending = nil
		} else {
			tc := ballTactics{
				approach: m.Approach, field: m.Field, pressure: s.DotStreak, pitch: s.Pitch, cond: cond,
				freeHit: s.FreeHit, link: Link(striker, non), calm: calm,
				armband:   batCaptain != nil && striker.ID == batCaptain.ID,
				batStroke: m.BatStroke, bowlStroke: m.BowlStroke,
				batCard: m.BatCard, bowlCard: m.BowlCard,
				rival:     bowling.Rivals[bowler.PlayerID+"|"+striker.PlayerID] >= RivalDismissals,
				powerplay: !s.SuperOver && !s.NoPowerplay && PhaseOf(over) == PhasePowerplay,
			}
			delivery := m.Delivery
			ev = resolveBall(s.dice.at(s.Seed, s.Innings, over, delivery), s.Innings, over, m.Legal, s.Seq,
				striker, non, bowler, batting, bowling, s.Wickets, s.Runs, s.Target, s.Faced[striker.ID], s.Reprieve[striker.ID], tc)
			m.Delivery++
			ev.Masterstroke, ev.MasterstrokeBy, ev.BowlStroke = m.strokeNames()
			ev.BatCard, ev.BowlCard = m.cardCodes()
			if p, d, ok := s.closeCall(ev, striker, bowler, delivery); ok {
				ev = p.Ball
				switch {
				case s.ReviewLost[p.Side]: // no review left: the umpire's call stands
					s.applyReview(&ev, p, d, false, striker, bowler, keeper)
				case s.ReviewDecisions:
					// Stop for the side's decision; the ball is recorded on the answer.
					m.Pending = p
					s.StrikerID, s.NonStrikerID = cardID(striker), cardID(non)
					return events, nil
				default:
					captain := CaptainOf(bowling)
					if p.Side == s.BatSide {
						captain = batCaptain
					}
					s.applyReview(&ev, p, d, captainReviews(p, d, captain), striker, bowler, keeper)
				}
			}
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
			m.Legal++
		}
		if striker == nil && !s.Done() && m.Legal < BallsPerOver {
			// Stop for the batting side to pick who comes in.
			s.StrikerID, s.NonStrikerID = "", cardID(non)
			return events, nil
		}
	}
	s.scoreOver(m)
	// Ends change at the end of the over. An empty crease end (a wicket on
	// the last ball, the pick still to come) changes ends too.
	if !s.Done() || (striker != nil && non != nil) {
		striker, non = non, striker
	}
	s.StrikerID, s.NonStrikerID = cardID(striker), cardID(non)
	s.Mid = nil
	s.Over++
	return events, nil
}

// nextBowler is who bowls the over after the one whose bowler ends bowled:
// the bowling side's pick if it made one, otherwise its plan's next bowler
// while that is legal, otherwise the first who legally can. It is "" when
// this is the innings' last over.
func (s *InningsState) nextBowler(bowling Lineup, bowled []string, call *SideCall) (string, error) {
	next := len(bowled)
	picked := ""
	if call != nil {
		picked = call.NextBowler
	}
	if next >= s.Overs {
		if picked != "" {
			return "", fmt.Errorf("over %d is the last of the innings", next)
		}
		return "", nil
	}
	opts := BowlerOptions(bowling, bowled)
	if picked != "" {
		if !containsID(opts, picked) {
			return "", fmt.Errorf("%s can't bowl over %d", picked, next+1)
		}
		return picked, nil
	}
	if next < len(bowling.BowlingPlan) {
		// An unchanged plan was checked when it was set; keep to it.
		if plan := bowling.BowlingPlan[next]; containsID(opts, plan) || samePrefix(bowled, bowling.BowlingPlan) {
			return plan, nil
		}
	}
	if len(opts) == 0 {
		return "", fmt.Errorf("nobody can legally bowl over %d", next+1)
	}
	return opts[0], nil
}

func containsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// samePrefix reports whether every over so far went to the planned bowler.
func samePrefix(bowled, plan []string) bool {
	if len(bowled) > len(plan) {
		return false
	}
	for i, id := range bowled {
		if plan[i] != id {
			return false
		}
	}
	return true
}

// record adds a delivery to the scorecard and returns the batters at the
// crease afterwards (striker is nil after a wicket until the next batter is
// picked, and once the innings has no batter left).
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
	striker = nil
	// With one batter left there is nothing to choose: in they come. With
	// more, the end stays empty until the batting side picks.
	if left := s.yetToBat(batting); s.Wickets < s.MaxWickets && len(left) == 1 {
		striker = CardByID(batting.Cards, left[0])
		s.In = append(s.In, left[0])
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
