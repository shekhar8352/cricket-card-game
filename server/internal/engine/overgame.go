package engine

import (
	"errors"
	"fmt"
)

// The over game: before each over both sides call at once, so the over is a
// small zero-sum game. OverGame scores every approach against every field
// exactly (no sampling), and SafeMix finds the mix of calls neither side
// can exploit. Used to check that every call has a purpose, and by the odds
// preview and the bots.

// OverGameValues is the batting side's win chance after the coming over,
// for each approach (rows: defend, balanced, attack) against each field
// (columns: defend, balanced, attack), with balanced plans afterwards.
// Masterstrokes are not counted.
type OverGameValues [3][3]float64

// OverGameApproaches and OverGameFields are the rows and columns of OverGameValues.
var (
	OverGameApproaches = [3]Approach{ApproachDefend, ApproachBalanced, ApproachAttack}
	OverGameFields     = [3]FieldPlan{FieldDefend, FieldBalanced, FieldAttack}
)

// overGameRunsCap is the most runs an over is followed for; anything above
// counts as this many (six sixes and a dozen extras).
const overGameRunsCap = 6*BallsPerOver + 12

// OverGame scores the coming over. It needs an over call to be open.
func (s *InningsState) OverGame(batting, bowling Lineup) (OverGameValues, error) {
	return s.OverGameWithCards(batting, bowling, "", "")
}

// OverGameWithCards scores the coming over with these tactic cards played
// in it ("" for none). Hands aren't checked, so any card can be previewed;
// a card the over's bowler can't take is refused.
func (s *InningsState) OverGameWithCards(batting, bowling Lineup, batCard, bowlCard string) (OverGameValues, error) {
	var v OverGameValues
	bc, wc, err := s.overCards(batting, bowling, batCard, bowlCard)
	if err != nil {
		return v, err
	}
	wm := NewWinModel(s, batting, bowling)
	for i, a := range OverGameApproaches {
		for j, f := range OverGameFields {
			v[i][j] = s.overValue(s.overModel(batting, bowling, a, f, bc, wc), wm)
		}
	}
	return v, nil
}

// overCards looks up the cards to play in the coming over, whose call must
// be open. A card the over's bowler can't take is refused.
func (s *InningsState) overCards(batting, bowling Lineup, batCard, bowlCard string) (bat, bowl *TacticCard, err error) {
	if d := s.Pending(batting, bowling); d == nil || d.Kind != DecisionOver {
		return nil, nil, errors.New("no over call is open")
	}
	s.ensure(batting, bowling)
	bowler := CardByID(bowling.Cards, s.NextBowler)
	card := func(code, side string) (*TacticCard, error) {
		if code == "" {
			return nil, nil
		}
		c, ok := TacticCardByCode(code)
		switch {
		case !ok || c.Side != side:
			return nil, fmt.Errorf("%q is not a %s card", code, side)
		case !c.playableWith(bowler):
			return nil, fmt.Errorf("%s can't be played with this over's bowler", c.Name)
		}
		return &c, nil
	}
	if bat, err = card(batCard, "bat"); err != nil {
		return nil, nil, err
	}
	if bowl, err = card(bowlCard, "bowl"); err != nil {
		return nil, nil, err
	}
	return bat, bowl, nil
}

// overModel is the ball odds with the coming over played on these calls
// and cards.
func (s *InningsState) overModel(batting, bowling Lineup, a Approach, f FieldPlan, bat, bowl *TacticCard) *ballModel {
	bm := newBallModel(batting, bowling, s)
	bm.planOver, bm.planApp, bm.planFld, bm.planBatCard, bm.planBowl = s.Over, a, f, bat, bowl
	return bm
}

// overValue follows the coming over ball by ball, backwards from its end:
// value(j, k, r) is the win chance with j legal balls of the over bowled, k
// wickets and r runs added. The over ends early when the side is all out or
// the target is reached; each end is valued by the win model.
func (s *InningsState) overValue(bm *ballModel, wm *WinModel) float64 {
	n := min(BallsPerOver, s.ballsLeft())
	wl := s.MaxWickets - s.Wickets
	const R = overGameRunsCap
	idx := func(j, k, r int) int { return (j*(wl+1)+k)*(R+1) + r }
	val := make([]float64, (n+1)*(wl+1)*(R+1))
	chasing := s.Target > 0
	for j := n; j >= 0; j-- {
		for k := 0; k <= wl; k++ {
			for r := R; r >= 0; r-- {
				if j == n || k == wl || (chasing && s.Runs+r >= s.Target) {
					val[idx(j, k, r)] = wm.At(s.LegalBalls+j, s.Wickets+k, s.Runs+r)
					continue
				}
				need := 0
				if chasing {
					need = s.Target - s.Runs - r
				}
				d := bm.dist(bm.total-(s.LegalBalls+j), k, need)
				var v float64
				for runs := range d.legal {
					for wk, q := range d.legal[runs] {
						if q > 0 {
							v += q * val[idx(j+1, min(wl, k+wk), min(R, r+runs))]
						}
					}
				}
				// A wide or no-ball adds a run and the ball is bowled again.
				if r < R {
					v += d.extra * val[idx(j, k, r+1)]
				} else if d.extra < 1 {
					v /= 1 - d.extra
				}
				val[idx(j, k, r)] = v
			}
		}
	}
	return val[idx(0, 0, 0)]
}

// SafeMix is the over game's safe mix: the batting side's mix of approaches
// that gets the most win chance whatever the field, the bowling side's mix
// of fields that gives away the least whatever the approach, and the win
// chance they hold each other to. Worked out by regret matching (the "plus"
// form, alternating updates, later rounds counting more) from an even start,
// so it is the same every time.
func SafeMix(v OverGameValues) (bat, bowl [3]float64, value float64) {
	const rounds = 20000
	var batRegret, bowlRegret, batSum, bowlSum [3]float64
	strategy := func(regret [3]float64) [3]float64 {
		var p [3]float64
		total := 0.0
		for _, r := range regret {
			total += max(0, r)
		}
		for i := range p {
			if total > 0 {
				p[i] = max(0, regret[i]) / total
			} else {
				p[i] = 1.0 / 3
			}
		}
		return p
	}
	for t := 1; t <= rounds; t++ {
		// The batting side updates against the bowling side's current mix ...
		ps := strategy(bowlRegret)
		var rowVal [3]float64
		pb := strategy(batRegret)
		mean := 0.0
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				rowVal[i] += v[i][j] * ps[j]
			}
			mean += pb[i] * rowVal[i]
		}
		for i := range batRegret {
			batRegret[i] = max(0, batRegret[i]+rowVal[i]-mean)
			batSum[i] += float64(t) * pb[i]
		}
		// ... then the bowling side against the batting side's new mix.
		pb = strategy(batRegret)
		var colVal [3]float64
		mean = 0
		for j := 0; j < 3; j++ {
			for i := 0; i < 3; i++ {
				colVal[j] += v[i][j] * pb[i]
			}
			mean += ps[j] * colVal[j]
		}
		for j := range bowlRegret {
			bowlRegret[j] = max(0, bowlRegret[j]+mean-colVal[j])
			bowlSum[j] += float64(t) * ps[j]
		}
	}
	norm := func(sum [3]float64) [3]float64 {
		total := sum[0] + sum[1] + sum[2]
		for i := range sum {
			sum[i] /= total
		}
		return sum
	}
	bat, bowl = norm(batSum), norm(bowlSum)
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			value += bat[i] * v[i][j] * bowl[j]
		}
	}
	return bat, bowl, value
}
