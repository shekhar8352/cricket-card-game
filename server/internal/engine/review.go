package engine

import (
	"errors"
	"math/rand"
	"strings"
)

// Reviews: close lbw and caught-behind calls can be sent upstairs. Every
// lbw and caught-behind wicket is a close call the batting side may review
// (given out on the field); a share of dot balls are appeals turned down
// that the bowling side may review (given not out). The umpire is
// sometimes wrong, and a cue hints at the truth, also sometimes wrongly.
// Each side has one review an innings: an overturn keeps it, a failed
// review loses it. A Super Over and a free hit have no reviews.
//
// The umpire's call is the ball as the model resolved it; the truth and the
// cue are drawn apart from the ball's luck (dice slot slotReview+delivery),
// so a review never changes any other ball, and a paused review keeps no
// secret: the truth is drawn again when the side answers.

// ReviewRules are the numbers behind reviews.
type ReviewRules struct {
	CloseDotShare     float64 `json:"closeDotShare"`     // share of eligible dots that draw an appeal
	UmpireWrongOut    float64 `json:"umpireWrongOut"`    // a batter given out was not out
	UmpireWrongNotOut float64 `json:"umpireWrongNotOut"` // a batter given not out was out
	CueRight          float64 `json:"cueRight"`          // the cue points to the truth
}

// ReviewRule: a review that follows the cue succeeds about 40% of the time.
var ReviewRule = ReviewRules{CloseDotShare: 0.10, UmpireWrongOut: 0.22, UmpireWrongNotOut: 0.22, CueRight: 0.70}

// A captain reviews a call its cue says the umpire got wrong with chance
// ReviewBase + Tactics/ReviewTacticsDivisor, and never one the cue agrees
// with. On a dot, the appeal is for lbw with chance AppealLBWSpin against a
// spinner and AppealLBWPace against a pace bowler, otherwise caught behind.
const (
	ReviewBase           = 0.5
	ReviewTacticsDivisor = 200.0
	AppealLBWSpin        = 0.6
	AppealLBWPace        = 0.4
)

// Cues: what the replay seems to show before the side decides.
const (
	CueOutsideLeg    = "outside_leg"    // lbw, pointing to not out
	CueInsideEdge    = "inside_edge"    // lbw, pointing to not out
	CueHittingStumps = "hitting_stumps" // lbw, pointing to out
	CueFaintEdge     = "faint_edge"     // caught behind, pointing to out
	CueNoEdge        = "no_edge"        // caught behind, pointing to not out
)

func cuePointsOut(cue string) bool { return cue == CueHittingStumps || cue == CueFaintEdge }

func cuesFor(kind DismissalType, out bool) []string {
	switch {
	case kind == DismissLBW && out:
		return []string{CueHittingStumps}
	case kind == DismissLBW:
		return []string{CueOutsideLeg, CueInsideEdge}
	case out:
		return []string{CueFaintEdge}
	}
	return []string{CueNoEdge}
}

// ReviewPrompt is a close call waiting for the side that may review it.
type ReviewPrompt struct {
	Ball       BallEvent     `json:"ball"` // the umpire's ball, not yet recorded
	Side       string        `json:"side"` // the side that may review
	Kind       DismissalType `json:"kind"` // lbw or caught_behind
	OnFieldOut bool          `json:"onFieldOut"`
	Cue        string        `json:"cue"`
	Delivery   int           `json:"delivery"`         // the over's delivery index, for the review's dice
	Answer     *bool         `json:"answer,omitempty"` // the side's choice, once made
}

// ReviewRecord is on every close-call ball.
type ReviewRecord struct {
	Kind       DismissalType `json:"kind"`
	OnFieldOut bool          `json:"onFieldOut"`
	Cue        string        `json:"cue"`
	By         string        `json:"by"` // the side that could review the call
	Reviewed   bool          `json:"reviewed"`
	Overturned bool          `json:"overturned"`
}

// reviewDraw is one close call's dice, drawn in a fixed order.
type reviewDraw struct {
	close    bool
	kind     DismissalType
	truthOut bool
	cue      string
	choice   float64
}

func drawReview(rng *rand.Rand, onFieldOut bool, kind DismissalType, bowlType BowlType) reviewDraw {
	r := ReviewRule
	var d reviewDraw
	d.close = rng.Float64() < r.CloseDotShare
	lbw := AppealLBWPace
	if bowlType == BowlSpin {
		lbw = AppealLBWSpin
	}
	appeal := rng.Float64()
	d.kind = kind
	if !onFieldOut {
		d.kind = DismissCaughtWK
		if appeal < lbw {
			d.kind = DismissLBW
		}
	}
	wrong := r.UmpireWrongNotOut
	if onFieldOut {
		wrong = r.UmpireWrongOut
	}
	d.truthOut = onFieldOut != (rng.Float64() < wrong)
	pointsOut := d.truthOut == (rng.Float64() < r.CueRight)
	codes := cuesFor(d.kind, pointsOut)
	d.cue = codes[min(len(codes)-1, int(rng.Float64()*float64(len(codes))))]
	d.choice = rng.Float64()
	return d
}

// appealShot is where an lbw or caught-behind ball goes, out or not.
func appealShot(kind DismissalType) Shot {
	if kind == DismissCaughtWK {
		return Shot{Zone: ZoneWicketKeep, Angle: -5, Aerial: true, Distance: 0.18}
	}
	return Shot{Zone: ZonePitch, Distance: 0.08}
}

// closeCall is the close call on a ball as the umpire gave it, if any. The
// prompt's ball is the ball being judged: a close dot takes the appeal's
// words and shot in place of the dot's own.
func (s *InningsState) closeCall(ev BallEvent, striker, bowler *Card, delivery int) (*ReviewPrompt, reviewDraw, bool) {
	if s.SuperOver || ev.FreeHit {
		return nil, reviewDraw{}, false
	}
	rng := s.dice.at(s.Seed, s.Innings, s.Over, slotReview+delivery)
	switch {
	case ev.Dismissal != nil && (ev.Dismissal.Type == DismissLBW || ev.Dismissal.Type == DismissCaughtWK):
		d := drawReview(rng, true, ev.Dismissal.Type, bowler.BowlType)
		ev.Score, ev.Wickets = s.Runs, s.Wickets+1
		return &ReviewPrompt{Ball: ev, Side: s.BatSide, Kind: d.kind, OnFieldOut: true, Cue: d.cue, Delivery: delivery}, d, true
	case ev.Legal && ev.Outcome == OutcomeDot && ev.Dismissal == nil && ev.Chance == nil:
		d := drawReview(rng, false, "", bowler.BowlType)
		if !d.close {
			return nil, d, false
		}
		ev.Shot, ev.Commentary = appealShot(d.kind), commentAppeal(striker, bowler, d.kind, ev.Seq)
		ev.Score, ev.Wickets = s.Runs, s.Wickets
		return &ReviewPrompt{Ball: ev, Side: s.BowlSide, Kind: d.kind, Cue: d.cue, Delivery: delivery}, d, true
	}
	return nil, reviewDraw{}, false
}

// reviewDice draws a paused call's dice again.
func (s *InningsState) reviewDice(p *ReviewPrompt, bowler *Card) reviewDraw {
	rng := s.dice.at(s.Seed, s.Innings, s.Over, slotReview+p.Delivery)
	kind := DismissalType("")
	if p.OnFieldOut {
		kind = p.Kind
	}
	return drawReview(rng, p.OnFieldOut, kind, bowler.BowlType)
}

// captainReviews is the reviewing side's captain's choice.
func captainReviews(p *ReviewPrompt, d reviewDraw, captain *Card) bool {
	if captain == nil || cuePointsOut(p.Cue) == p.OnFieldOut {
		return false
	}
	return d.choice < ReviewBase+float64(effectiveTactics(*captain, 0))/ReviewTacticsDivisor
}

func (s *InningsState) pendingReview() *ReviewPrompt {
	if s.Mid == nil || s.Mid.Pending == nil || s.Mid.Pending.Answer != nil {
		return nil
	}
	return s.Mid.Pending
}

// SetReview answers the review waiting: send it upstairs or not. The ball
// is recorded when play goes on.
func (s *InningsState) SetReview(batting, bowling Lineup, review bool) error {
	p := s.pendingReview()
	if p == nil || s.Done() {
		return errors.New("no review is waiting")
	}
	p.Answer = &review
	return nil
}

// AutoReview is what the reviewing side's captain would do with the review
// waiting (false when none is).
func (s *InningsState) AutoReview(batting, bowling Lineup) bool {
	p := s.pendingReview()
	if p == nil {
		return false
	}
	s.ensure(batting, bowling) // a state loaded from JSON has no dice yet
	bowler := CardByID(bowling.Cards, p.Ball.BowlerID)
	if bowler == nil {
		return false
	}
	captain := CaptainOf(bowling)
	if p.Side == s.BatSide {
		captain = CaptainOf(batting)
	}
	return captainReviews(p, s.reviewDice(p, bowler), captain)
}

// applyReview settles a close call on the prompt's ball: it records the
// call, and a review's result, overturning the umpire if the review was
// right.
func (s *InningsState) applyReview(ev *BallEvent, p *ReviewPrompt, d reviewDraw, reviewed bool, striker, bowler, keeper *Card) {
	r := &ReviewRecord{Kind: p.Kind, OnFieldOut: p.OnFieldOut, Cue: p.Cue, By: p.Side, Reviewed: reviewed}
	ev.Review = r
	if !reviewed {
		return
	}
	r.Overturned = d.truthOut != p.OnFieldOut
	switch {
	case r.Overturned && p.OnFieldOut: // given out, not out: a dot
		ev.Outcome, ev.Runs, ev.Dismissal, ev.Chance = OutcomeDot, 0, nil, nil
	case r.Overturned: // given not out, out
		dm := &Dismissal{Type: p.Kind, BowlerID: bowler.ID}
		var fielder *Card
		if p.Kind == DismissCaughtWK && keeper != nil {
			fielder = keeper
			dm.FielderID = keeper.ID
			ev.Chance = &Chance{Type: ChanceCaughtBehind, FielderID: keeper.ID, Converted: true}
		}
		dm.Text = dismissalText(p.Kind, bowler, fielder)
		ev.Outcome, ev.Runs, ev.Dismissal = OutcomeWicket, 0, dm
	default:
		s.ReviewLost[p.Side] = true
	}
	if c := ev.Commentary; c != "" && !strings.ContainsAny(c[len(c)-1:], ".!?") {
		ev.Commentary += "." // a caught-behind line ends with the scorecard text
	}
	ev.Commentary += " " + commentReview(striker, r, ev.Seq)
}
