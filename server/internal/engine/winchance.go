package engine

import "math"

// Win chance. An exact table over (legal balls left, wickets left, runs
// needed), in the style of WASP, built from this engine's own odds for each
// ball: the batters still to come against the bowlers still to bowl, both
// sides on balanced plans. No sampling, so the same state always gives the
// same number. Before the chase, the batting side's likely final totals are
// set against the table for the side that will chase them.

const (
	// WinChanceSettledLow and WinChanceSettledHigh: below or above these
	// the result is as good as settled.
	WinChanceSettledLow  = 0.02
	WinChanceSettledHigh = 0.98
	// WinChanceShownMin and WinChanceShownMax: the shown percent stays
	// between these until the result is certain.
	WinChanceShownMin = 1
	WinChanceShownMax = 99
	// setShare is the share of balls faced by a set batter (4+ balls faced),
	// measured on the engine (0.56 over 6,000 innings). The table can't
	// follow each batter, so a batter not yet set is a blend.
	setShare = 0.56
)

// WinChanceMethod says how the number is worked out, for "How it works".
const WinChanceMethod = "Worked out exactly, not sampled. For every mix of balls left, wickets left and runs " +
	"needed, the table holds the chance of winning from there, using this game's own odds for each ball: " +
	"the batters still to come against the bowlers still to bowl, both sides on balanced plans. It is " +
	"rebuilt as the match goes on. Before the chase, the batting side's likely final scores are set " +
	"against that table for the side chasing. A tie counts as half a win. Masterstrokes and " +
	"tactic cards are never counted. The chase's conditions, such as dew, count from the start of the chase."

// Settled reports whether a win chance leaves the result as good as decided.
func Settled(p float64) bool {
	return p < WinChanceSettledLow || p > WinChanceSettledHigh
}

// ShownPercent is a win chance as a whole percent, rounded half up and held
// between 1 and 99 unless the result is final.
func ShownPercent(p float64, final bool) int {
	v := int(math.Floor(p*100 + 0.5 + 1e-9))
	lo, hi := WinChanceShownMin, WinChanceShownMax
	if final {
		lo, hi = 0, 100
	}
	return max(lo, min(hi, v))
}

// WinChance is the batting side's chance of winning the match from st.
func WinChance(st *InningsState, batting, bowling Lineup) float64 {
	return NewWinModel(st, batting, bowling).At(st.LegalBalls, st.Wickets, st.Runs)
}

// WinModel holds the batting side's win chance for every state its innings
// can reach from the stop it was built at (an over's call, a next-batter
// pick, a paused over), so the number after each ball until the next stop
// is a lookup. Build a new one at each stop: it knows who was in and who
// was set when it was built, not after.
type WinModel struct {
	legal, wickets, runs int // where the innings stood when the model was built
	ballsLeft, wktsLeft  int
	overs, maxWickets    int
	target               int
	chase                *ChaseTable // chasing: this side's chase
	first                []float64   // batting first: chance by (balls left, wickets left, runs added)
	width                int         // runs added the first-innings table covers
}

// NewWinModel builds the model for the batting side at st.
func NewWinModel(st *InningsState, batting, bowling Lineup) *WinModel {
	m := &WinModel{
		legal: st.LegalBalls, wickets: st.Wickets, runs: st.Runs, ballsLeft: st.ballsLeft(),
		wktsLeft: st.MaxWickets - st.Wickets, overs: st.Overs, maxWickets: st.MaxWickets, target: st.Target,
	}
	if st.Target > 0 {
		m.chase = newChaseTable(batting, bowling, st, max(1, st.Target-st.Runs))
		return m
	}

	// Batting first: each final total, set against the other side's chase.
	chase, err := NewInnings(InningsSetup{
		Seed: st.Seed, Innings: st.Innings + 1, BatSide: st.BowlSide, BowlSide: st.BatSide, Target: 1,
		Pitch: st.Pitch, Cond: CondClear, Overs: st.Overs, MaxWickets: st.MaxWickets, SuperOver: st.SuperOver,
	}, bowling, batting)
	if err != nil {
		return m // no table: the model answers an even chance
	}
	// Room for a six every ball and a few extras; any more is past the
	// point where the chase has any chance, so it counts as this much.
	m.width = m.ballsLeft*6 + 12
	tb := newChaseTable(bowling, batting, chase, st.Runs+m.width)
	bm := newBallModel(batting, bowling, st)
	m.first = make([]float64, (m.ballsLeft+1)*(m.wktsLeft+1)*m.width)
	for b := 0; b <= m.ballsLeft; b++ {
		for w := 0; w <= m.wktsLeft; w++ {
			row := m.first[m.at(b, w, 0) : m.at(b, w, 0)+m.width]
			if b == 0 || w == 0 {
				for a := range row {
					row[a] = 1 - tb.P(chase.ballsLeft(), chase.MaxWickets, st.Runs+a+1)
				}
				continue
			}
			d := bm.dist(b, m.wktsLeft-w, 0)
			for a := m.width - 1; a >= 0; a-- {
				var v float64
				// A wide or no-ball adds a run and the ball is bowled again.
				if a+1 < m.width {
					v = d.extra * row[a+1]
				}
				for runs := range d.legal {
					for wk, q := range d.legal[runs] {
						if q > 0 {
							v += q * m.first[m.at(b-1, w-wk, min(m.width-1, a+runs))]
						}
					}
				}
				row[a] = v
			}
		}
	}
	return m
}

func (m *WinModel) at(b, w, a int) int {
	return (b*(m.wktsLeft+1)+w)*m.width + a
}

// At is the batting side's win chance once the innings has reached
// legalBalls legal balls, wickets down and runs, a state reached from the
// model's stop.
func (m *WinModel) At(legalBalls, wickets, runs int) float64 {
	ballsLeft := max(0, m.overs*BallsPerOver-legalBalls)
	if m.chase != nil {
		return m.chase.P(ballsLeft, m.maxWickets-wickets, m.target-runs)
	}
	if m.first == nil {
		return 0.5
	}
	b := max(0, min(m.ballsLeft, ballsLeft))
	w := max(0, min(m.wktsLeft, m.maxWickets-wickets))
	a := max(0, min(m.width-1, runs-m.runs))
	return m.first[m.at(b, w, a)]
}

// AfterEach is the win chance after each of balls, played from the
// model's stop (a Play's events).
func (m *WinModel) AfterEach(balls []BallEvent) []float64 {
	out := make([]float64, len(balls))
	legal := m.legal
	for i, ev := range balls {
		if ev.Legal {
			legal++
		}
		out[i] = m.At(legal, ev.Wickets, ev.Score)
	}
	return out
}

func (s *InningsState) ballsLeft() int {
	return max(0, s.Overs*BallsPerOver-s.LegalBalls)
}

// ChaseTable is the chasing side's chance of winning from every state of
// the rest of a chase.
type ChaseTable struct {
	balls, wickets, runs int
	p                    []float64
}

// NewChaseTable builds the table for the chase in st, covering everything
// from where it stands now.
func NewChaseTable(batting, bowling Lineup, st *InningsState) *ChaseTable {
	return newChaseTable(batting, bowling, st, max(1, st.Target-st.Runs))
}

func (t *ChaseTable) at(b, w, r int) int {
	return (b*(t.wickets+1)+w)*(t.runs+1) + r
}

// P is the chasing side's chance with ballsLeft legal balls, wicketsLeft
// wickets and runsNeeded to win: reaching the target, plus half the chance
// of a tie. Runs needed beyond the table count as no chance.
func (t *ChaseTable) P(ballsLeft, wicketsLeft, runsNeeded int) float64 {
	switch {
	case runsNeeded <= 0:
		return 1
	case runsNeeded > t.runs:
		return 0
	}
	b := max(0, min(t.balls, ballsLeft))
	w := max(0, min(t.wickets, wicketsLeft))
	return t.p[t.at(b, w, runsNeeded)]
}

func newChaseTable(batting, bowling Lineup, st *InningsState, maxRuns int) *ChaseTable {
	m := newBallModel(batting, bowling, st)
	t := &ChaseTable{balls: st.ballsLeft(), wickets: st.MaxWickets - st.Wickets, runs: maxRuns}
	t.p = make([]float64, (t.balls+1)*(t.wickets+1)*(t.runs+1))
	for b := 0; b <= t.balls; b++ {
		for w := 0; w <= t.wickets; w++ {
			for r := 0; r <= t.runs; r++ {
				var p float64
				switch {
				case r == 0:
					p = 1
				case b == 0 || w == 0:
					if r == 1 {
						p = 0.5 // scores level: a tie
					}
				default:
					d := m.dist(b, t.wickets-w, r)
					p = d.extra * t.p[t.at(b, w, r-1)]
					for runs := range d.legal {
						for wk, q := range d.legal[runs] {
							if q > 0 {
								p += q * t.p[t.at(b-1, w-wk, max(0, r-runs))]
							}
						}
					}
					// A spare ball or wicket is never worth less than none.
					// On balanced plans the engine's batters only open up in
					// the last over or a tight chase, and the batters after k
					// wickets are an estimate, so the raw table can dip by a
					// point or two; a dot ball must not raise the chance.
					p = max(p, t.p[t.at(b-1, w, r)], t.p[t.at(b, w-1, r)])
				}
				t.p[t.at(b, w, r)] = p
			}
		}
	}
	return t
}

// ballDist is how a delivery can end for the batting side.
type ballDist struct {
	extra float64       // a wide or no-ball: one run, and the ball is bowled again
	legal [7][2]float64 // a legal ball: runs scored (0-6) and whether a wicket fell
}

func (d *ballDist) mix(o ballDist, k float64) {
	d.extra += k * o.extra
	for r := range d.legal {
		for w := range d.legal[r] {
			d.legal[r][w] += k * o.legal[r][w]
		}
	}
}

// ballModel gives the chance of each result of the next ball in any state
// of the rest of an innings.
type ballModel struct {
	bowling                Lineup
	innings, wicketsDown   int
	total                  int // legal balls in the innings
	chasing                bool
	pitch                  Pitch
	cond                   Conditions
	superOver, noPowerplay bool
	order                  []*Card // batters not out: at the crease, then the rest in order
	bowlers                []*Card // the bowler of each over, as far as can be told
	keeper, captain        *Card
	calm                   int
	faced, drops           map[string]int
	rivals                 map[string]int
	cache                  map[int]*ballDist
	// planOver is an over played on planApp and planFld instead of balanced
	// plans (the over game); -1 for none.
	planOver              int
	planApp               Approach
	planFld               FieldPlan
	planBatCard, planBowl *TacticCard // tactic cards in the planned over (the over game's card preview)
}

func newBallModel(batting, bowling Lineup, st *InningsState) *ballModel {
	m := &ballModel{
		bowling: bowling, innings: st.Innings, wicketsDown: st.Wickets, total: st.Overs * BallsPerOver,
		chasing: st.Target > 0, pitch: st.Pitch, cond: CondClear, superOver: st.SuperOver, noPowerplay: st.NoPowerplay,
		keeper: Keeper(bowling.Cards), captain: CaptainOf(batting), calm: 50,
		faced: st.Faced, drops: st.Reprieve, rivals: bowling.Rivals, cache: map[int]*ballDist{},
		planOver: -1,
	}
	if st.Innings >= 1 {
		m.cond = st.Cond
	}
	if m.captain != nil {
		m.calm = CaptaincyOf(*m.captain).Calm
	}
	for _, id := range []string{st.StrikerID, st.NonStrikerID} {
		if c := CardByID(batting.Cards, id); c != nil {
			m.order = append(m.order, c)
		}
	}
	for _, id := range st.yetToBat(batting) {
		if c := CardByID(batting.Cards, id); c != nil {
			m.order = append(m.order, c)
		}
	}
	for _, id := range st.projectedBowlers(bowling) {
		m.bowlers = append(m.bowlers, CardByID(bowling.Cards, id))
	}
	return m
}

// projectedBowlers is who bowls each over: those bowled, the one named
// next, then the plan as the captain would follow it.
func (s *InningsState) projectedBowlers(bowling Lineup) []string {
	bw := append([]string(nil), s.Bowled...)
	next := s.NextBowler
	for len(bw) < s.Overs {
		if next == "" {
			o := len(bw)
			switch opts := BowlerOptions(bowling, bw); {
			case o < len(bowling.BowlingPlan):
				next = bowling.BowlingPlan[o]
			case len(opts) > 0:
				next = opts[0]
			case o > 0:
				next = bw[o-1]
			default:
				return bw
			}
		}
		bw = append(bw, next)
		next, _ = s.nextBowler(bowling, bw, nil)
	}
	return bw
}

// dist is the next ball with ballsLeft legal balls left, k more wickets
// down than now and (in a chase) runsNeeded to win.
func (m *ballModel) dist(ballsLeft, k, runsNeeded int) ballDist {
	bowled := m.total - ballsLeft
	over, ball := bowled/BallsPerOver, bowled%BallsPerOver
	// The chase's urgency changes the odds only through these two values
	// (see ComputeBall), so they key the cache.
	agg, tight := 0, 0
	target := 0
	if m.chasing {
		target = runsNeeded
		left := max(1, (OversPerInnings-over)*BallsPerOver-ball)
		rrr := float64(runsNeeded) / (float64(left) / 6.0)
		if rrr > 12 {
			tight = 1
		}
		if rrr > 10 {
			agg = int(math.Min(8, (rrr-10)*1.2))
		}
	}
	key := ((over*(MaxWickets+8)+k)*9+agg)*2 + tight
	if d := m.cache[key]; d != nil {
		return *d
	}
	var d ballDist
	if k < len(m.order) && over < len(m.bowlers) && m.bowlers[over] != nil {
		a := m.order[k]
		var b *Card
		if k+1 < len(m.order) {
			b = m.order[k+1]
		}
		app, fld := ApproachBalanced, FieldBalanced
		var batCard, bowlCard *TacticCard
		if over == m.planOver {
			app, fld, batCard, bowlCard = m.planApp, m.planFld, m.planBatCard, m.planBowl
		}
		in := BallInput{
			Bowler: m.bowlers[over], Keeper: m.keeper, Innings: m.innings, Over: over, Ball: ball,
			Wickets: m.wicketsDown + k, Target: target, Approach: app, Field: fld,
			Pitch: m.pitch, Conditions: m.cond, Link: Link(a, b), CaptainCalm: m.calm,
			Powerplay: !m.superOver && !m.noPowerplay && PhaseOf(over) == PhasePowerplay,
			BatCard:   batCard, BowlCard: bowlCard,
		}
		if b == nil {
			d = m.batter(in, a, k)
		} else {
			d.mix(m.batter(in, a, k), 0.5)
			d.mix(m.batter(in, b, k), 0.5)
		}
	} else {
		d.legal[0][0] = 1 // nobody left to bat or bowl: nothing more happens
	}
	m.cache[key] = &d
	return d
}

// batter is a ball to one striker: as set if they are, otherwise a blend.
func (m *ballModel) batter(in BallInput, striker *Card, k int) ballDist {
	in.Striker = striker
	in.Armband = m.captain != nil && striker.ID == m.captain.ID
	in.Rival = m.rivals[in.Bowler.PlayerID+"|"+striker.PlayerID] >= RivalDismissals
	if k == 0 {
		in.Drops = m.drops[striker.ID]
		if f := m.faced[striker.ID]; f >= SetBatterAt {
			in.Faced = f
			return ballOutcomes(in, m.bowling)
		}
	}
	share := setShare
	if in.Over == m.planOver {
		share = setShareThisOver(m.faced[striker.ID], k)
	}
	var d ballDist
	in.Faced = SetBatterAt
	d.mix(ballOutcomes(in, m.bowling), share)
	in.Faced = 0
	d.mix(ballOutcomes(in, m.bowling), 1-share)
	return d
}

// setShareThisOver is, for the over game's one over, the share of a batter
// not yet set's balls that come once they are: they face about half the
// over, and a batter who came in during it (k > 0) starts from none.
func setShareThisOver(faced, k int) float64 {
	if k > 0 {
		faced = 0
	}
	half := BallsPerOver / 2
	return float64(max(0, half-(SetBatterAt-faced))) / float64(half)
}

func pct(n int) float64 {
	return float64(max(0, min(100, n))) / 100
}

// ballOutcomes follows a delivery from its odds to what happens, as the
// simulation does: byes, quick runners, boundary saves, run-outs and
// dropped catches, each fielder equally likely to be the one involved.
func ballOutcomes(in BallInput, bowling Lineup) ballDist {
	bc := ComputeBall(in)
	odds := bc.Odds()
	var d ballDist
	d.extra = odds[OutcomeWide] + odds[OutcomeNoBall]

	// Byes off a ball the batter misses.
	keep := 55
	if in.Keeper != nil {
		keep = Effective(*in.Keeper).Keeping
	}
	byeChance := (100 - keep) / 5
	if in.Bowler.BowlType == BowlPace && bc.bAttr.Movement > 75 {
		byeChance += 3
	}
	q := pct(byeChance)
	missed := (odds[OutcomeDot] + odds[OutcomeOne]) * q
	d.legal[1][0] += missed * 0.8
	for r := 2; r <= 4; r++ {
		d.legal[r][0] += missed * 0.2 / 3
	}

	// The fielders who can stop a shot or run a batter out.
	var fielders []Card
	for _, c := range bowling.Cards {
		if c.ID != in.Bowler.ID && (in.Keeper == nil || c.ID != in.Keeper.ID) {
			fielders = append(fielders, c)
		}
	}
	if len(fielders) == 0 && in.Keeper != nil {
		fielders = []Card{*in.Keeper}
	}
	var saveFour, saveTwo float64
	var runOut [4]float64
	running := Effective(*in.Striker).Running
	for _, f := range fielders {
		a := Effective(f)
		saveFour += pct((a.GroundField - 60) / 5)
		saveTwo += pct((a.GroundField - 65) / 6)
		for runs := 1; runs <= 3; runs++ {
			risk := 1 + (a.Throwing+a.GroundField)/80 - running/40
			if runs == 3 {
				risk += 4
			}
			if bc.TightChase {
				risk += 2
			}
			if HasTrait(f, "Rocket Arm") {
				risk = int(float64(risk) * 1.15)
			}
			risk = max(1, risk)
			p := float64(risk) * (1 - float64(in.Link*Chemistry.RunOutCutPerLink)/100)
			runOut[runs] += math.Max(0, math.Min(100, p)) / 100
		}
	}
	if n := float64(len(fielders)); n > 0 {
		saveFour, saveTwo = saveFour/n, saveTwo/n
		for runs := range runOut {
			runOut[runs] /= n
		}
	}
	if in.Powerplay {
		saveFour = 0 // no sweepers out to stop it
	}

	// A shot worth runs: a ground save, then the run-out check.
	shot := func(runs int, aerial bool, p float64) {
		switch {
		case !aerial && runs == 4:
			d.legal[2][0] += p * saveFour / 2
			d.legal[3][0] += p * saveFour / 2
			p *= 1 - saveFour
		case !aerial && runs == 2:
			d.legal[1][0] += p * saveTwo
			p *= 1 - saveTwo
		}
		if runs >= 1 && runs <= 3 {
			d.legal[runs-1][1] += p * runOut[runs]
			p *= 1 - runOut[runs]
		}
		d.legal[runs][0] += p
	}
	sa := bc.sAttr
	up1 := pct(max(0, (sa.Running-78)*2) + in.Link*Chemistry.RunUpgradePerLink)
	up2 := pct(max(0, (sa.Running-82)*2))
	d.legal[0][0] += odds[OutcomeDot] * (1 - q)
	one := odds[OutcomeOne] * (1 - q)
	shot(2, false, one*up1)
	shot(1, false, one*(1-up1))
	shot(3, false, odds[OutcomeTwo]*up2)
	shot(2, false, odds[OutcomeTwo]*(1-up2))
	shot(3, false, odds[OutcomeThree])
	shot(4, true, odds[OutcomeFour]*0.25)
	shot(4, false, odds[OutcomeFour]*0.75)
	shot(6, true, odds[OutcomeSix])

	// A wicket ball is a chance; a dropped one is a single or a dot.
	held := catchOdds(in, bc, fielders)
	w := odds[OutcomeWicket]
	d.legal[0][1] += w * held
	d.legal[1][0] += w * (1 - held) * 0.45
	d.legal[0][0] += w * (1 - held) * 0.55
	return d
}

// catchOdds is the chance a wicket ball is taken, over the ways it can come.
func catchOdds(in BallInput, bc BallCalc, fielders []Card) float64 {
	seam := PitchByCode(in.Pitch).ExtraSeamEdges + ConditionsByCode(in.Conditions).SeamEdges
	drop := ConditionsByCode(in.Conditions).CatchDrop
	conv := func(rate int) float64 { return pct(16 + (rate*4)/5 - drop) }
	total, held := 0.0, 0.0
	for _, k := range dismissalWeights(in.Bowler.BowlType, bc.bAttr.Movement, bc.TightChase || in.Approach == ApproachAttack, seam) {
		p := 1.0
		switch k.k {
		case DismissCaughtWK:
			if wk := in.Keeper; wk != nil {
				a := Effective(*wk)
				rate := (a.Keeping*60 + a.Reflexes*40) / 100
				if in.Bowler.BowlType == BowlPace {
					rate = (a.Keeping*40 + a.Reflexes*60) / 100
				}
				p = conv(rate)
			}
		case DismissStumped:
			if wk := in.Keeper; wk != nil {
				p = conv(Effective(*wk).Stumping)
			}
		case DismissCaughtBowl:
			p = conv(Effective(*in.Bowler).Catching)
		case DismissCaught:
			if len(fielders) > 0 {
				p = 0
				for _, f := range fielders {
					p += conv(Effective(f).Catching)
				}
				p /= float64(len(fielders))
			}
		}
		total += float64(k.w)
		held += float64(k.w) * p
	}
	if total == 0 {
		return 1
	}
	return held / total
}
