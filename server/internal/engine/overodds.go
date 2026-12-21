package engine

import "math"

// The odds preview: what the coming over is likely to bring for each
// approach against each field, from the same ball odds as the over game and
// the win chance. Worked out exactly, not sampled. It can't know the other
// side's tactic card, and leaves masterstrokes out, as the win chance does.

// OddsRunsLow and OddsRunsHigh are the ends of the runs shown: the middle
// half of overs with those calls bring runs from one to the other.
const (
	OddsRunsLow  = 0.25
	OddsRunsHigh = 0.75
)

// OverOdds is what one pair of calls is likely to bring in the over.
type OverOdds struct {
	Runs   [2]int `json:"runs"`   // the runs at OddsRunsLow and OddsRunsHigh of overs
	Wicket int    `json:"wicket"` // the chance of at least one wicket, to the nearest 1 in 10 (0-10)
}

// OddsGrid holds the odds for each approach (rows: OverGameApproaches)
// against each field (columns: OverGameFields).
type OddsGrid [3][3]OverOdds

// OverOdds previews the coming over with these tactic cards played in it
// ("" for none). Like OverGameWithCards it needs an over call to be open,
// doesn't check hands, and refuses a card the over's bowler can't take.
func (s *InningsState) OverOdds(batting, bowling Lineup, batCard, bowlCard string) (OddsGrid, error) {
	var g OddsGrid
	bc, wc, err := s.overCards(batting, bowling, batCard, bowlCard)
	if err != nil {
		return g, err
	}
	for i, a := range OverGameApproaches {
		for j, f := range OverGameFields {
			runs, wicket := s.overChances(s.overModel(batting, bowling, a, f, bc, wc))
			g[i][j] = OverOdds{Runs: [2]int{runsAt(runs, OddsRunsLow), runsAt(runs, OddsRunsHigh)}, Wicket: int(math.Floor(wicket*10 + 0.5))}
		}
	}
	return g, nil
}

// runsAt is the most runs scored in the lowest `share` of overs.
func runsAt(chance []float64, share float64) int {
	seen := 0.0
	for r, p := range chance {
		if seen += p; seen >= share {
			return r
		}
	}
	return len(chance) - 1
}

// overChances is the chance of each number of runs (up to overGameRunsCap)
// from the over bm plans, and of at least one wicket in it.
func (s *InningsState) overChances(bm *ballModel) (runs []float64, wicket float64) {
	runs = make([]float64, overGameRunsCap+1)
	s.overEnds(bm, func(_, wickets, r int, p float64) {
		runs[r] += p
		if wickets > 0 {
			wicket += p
		}
	})
	return runs, wicket
}

// overEnds follows the coming over ball by ball, forwards from its start,
// and calls end with every way it can finish: the legal balls bowled, the
// wickets and runs added, and the chance of it. It is overValue walked the
// other way: the over ends early when the side is all out or the target is
// reached, and runs past overGameRunsCap count as that many.
func (s *InningsState) overEnds(bm *ballModel, end func(legal, wickets, runs int, p float64)) {
	const R = overGameRunsCap
	n, wl := min(BallsPerOver, s.ballsLeft()), s.MaxWickets-s.Wickets
	at := make([][R + 1]float64, wl+1) // chance of each (wickets, runs) after j legal balls
	at[0][0] = 1
	for j := 0; j <= n; j++ {
		next := make([][R + 1]float64, wl+1)
		for k := 0; k <= wl; k++ {
			for r := 0; r <= R; r++ {
				p := at[k][r]
				if p == 0 {
					continue
				}
				if j == n || k == wl || (s.Target > 0 && s.Runs+r >= s.Target) {
					end(j, k, r, p)
					continue
				}
				need := 0
				if s.Target > 0 {
					need = s.Target - s.Runs - r
				}
				d := bm.dist(bm.total-(s.LegalBalls+j), k, need)
				// A wide or no-ball adds a run and the ball is bowled again.
				if r < R {
					at[k][r+1] += p * d.extra
				} else if d.extra < 1 {
					p /= 1 - d.extra
				}
				for x := range d.legal {
					for w, q := range d.legal[x] {
						if q > 0 {
							next[min(wl, k+w)][min(R, r+x)] += p * q
						}
					}
				}
			}
		}
		at = next
	}
}
