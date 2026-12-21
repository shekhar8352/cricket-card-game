package engine

import (
	"errors"
	"fmt"
	"slices"
)

// Tactic cards: each side holds a hand for each innings (3 batting cards
// when batting, 3 bowling cards when bowling) and may play at most one per
// over in its over call. A card lasts that over. Hands are visible to both
// sides; cards left at the innings end are lost.

// The bowler a card needs for the over it is played in.
const (
	NeedsSpinBowler = "spin_bowler"
	NeedsPaceBowler = "pace_bowler"
)

// TacticCard is one card: what it does to every ball of the over it is
// played in, and when a squad has it in its pool.
type TacticCard struct {
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Side        string      `json:"side"`            // "bat" or "bowl"
	Needs       string      `json:"needs,omitempty"` // "", NeedsSpinBowler or NeedsPaceBowler
	Unlock      string      `json:"unlock"`          // when a squad has it in its pool, in plain words
	Effect      WeightDelta `json:"effect"`
}

var TacticCards = []TacticCard{
	{"pinch_hitter", "Pinch hitter", "Swing hard this over: more fours and sixes, more risk.", "bat", "",
		"A batter with Power 80+ or Powerplay Hitter.", WeightDelta{Dot: -1, One: -2, Four: 2, Six: 2, Wicket: 4}},
	{"rotate_strike", "Rotate the strike", "Work the ball into the gaps: fewer dots, more singles.", "bat", "",
		"Always.", WeightDelta{Dot: -8, One: 4, Two: 1, Four: -1}},
	{"take_on_spin", "Take on the spinner", "Go after the spinner: more sixes, a little more risk. Only against a spinner.", "bat", NeedsSpinBowler,
		"A Spin Basher or a batter with Vs spin 80+.", WeightDelta{Dot: -1, Four: 1, Six: 2, Wicket: 1}},
	{"dig_in", "Dig in", "Guard the wicket this over: fewer wickets, fewer boundaries.", "bat", "",
		"Always.", WeightDelta{Dot: 1, One: -2, Four: -1, Six: -1, Wicket: -6}},
	{"short_boundary", "Target the short boundary", "Aim for the short side: more sixes, a little more risk.", "bat", "",
		"Always.", WeightDelta{One: -1, Four: -1, Six: 3, Wicket: 1}},
	{"yorker_plan", "Yorker plan", "Full and straight all over: fewer sixes, a chance of a wicket.", "bowl", "",
		"A Yorker King or Death Specialist, or a pace bowler with Death bowling 75+.", WeightDelta{Dot: -1, One: 1, Two: 1, Four: -1, Six: -2, Wicket: 1}},
	{"bouncer_barrage", "Bouncer barrage", "Short balls at the body: more dots and wickets, the odd top-edged six. Needs a pace bowler.", "bowl", NeedsPaceBowler,
		"A pace bowler.", WeightDelta{Dot: 4, One: -1, Four: -1, Six: 1, Wicket: 5}},
	{"slower_balls", "Slower balls", "Take the pace off: fewer boundaries, the odd mistimed catch.", "bowl", "",
		"Always.", WeightDelta{Dot: 2, One: 2, Four: -1, Six: -1, Wicket: 1}},
	{"spin_choke", "Spin choke", "Spin it tight to a ring field: more dots, fewer singles. Needs a spinner.", "bowl", NeedsSpinBowler,
		"A spin bowler.", WeightDelta{Dot: 7, One: -6, Four: -1, Wicket: 1}},
	{"slip_cordon", "Slip cordon", "Catchers behind the bat: more edges carry, and gaps in front run away for four.", "bowl", "",
		"A pace bowler with Movement 75+, or a fielder with Safe Hands.", WeightDelta{Dot: -1, One: -2, Two: -1, Four: 1, Six: -1, Wicket: 5}},
	{"run_saver", "Run-saver field", "Everyone back on the rope: singles and twos come easy, fours don't.", "bowl", "",
		"Always.", WeightDelta{One: 4, Two: 4, Four: -4, Six: -1, Wicket: -1}},
}

// TacticCardByCode looks a card up by its code.
func TacticCardByCode(code string) (TacticCard, bool) {
	for _, c := range TacticCards {
		if c.Code == code {
			return c, true
		}
	}
	return TacticCard{}, false
}

// CardCounter: when Card and Beats are played in the same over, Beats works
// at half strength.
type CardCounter struct {
	Card        string `json:"card"`
	Beats       string `json:"beats"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

var CardCounters = []CardCounter{
	{"yorker_plan", "pinch_hitter", "Yorked", "Yorkers leave a pinch hitter nothing to swing at."},
	{"rotate_strike", "spin_choke", "Choke broken", "Quick singles break a spinner's squeeze."},
	{"spin_choke", "take_on_spin", "Fired in flat", "A spinner firing it in flat gives a batter no room to go after it."},
	{"slip_cordon", "dig_in", "Edged to slip", "A batter who blocks gives edges, and the slips are waiting."},
	{"run_saver", "short_boundary", "Sweeper on the short side", "A fielder on the short boundary takes away the easy six."},
	{"pinch_hitter", "bouncer_barrage", "Hooked away", "A big hitter feeds on short balls."},
	{"dig_in", "slower_balls", "Waited for it", "A patient batter waits for the slower ball and isn't fooled."},
}

// cardCounter is the counter in force between an over's two cards: the
// card it halves (nil if none) and the counter's name.
func cardCounter(bat, bowl *TacticCard) (*TacticCard, string) {
	if bat == nil || bowl == nil {
		return nil, ""
	}
	for _, k := range CardCounters {
		switch {
		case k.Card == bowl.Code && k.Beats == bat.Code:
			return bat, k.Name
		case k.Card == bat.Code && k.Beats == bowl.Code:
			return bowl, k.Name
		}
	}
	return nil, ""
}

// halfDelta is an effect at half strength, each weight halved towards zero.
func halfDelta(d WeightDelta) WeightDelta {
	return WeightDelta{Dot: d.Dot / 2, One: d.One / 2, Two: d.Two / 2, Four: d.Four / 2, Six: d.Six / 2, Wicket: d.Wicket / 2}
}

// playableWith reports whether the card can be played in an over this
// bowler bowls.
func (c TacticCard) playableWith(bowler *Card) bool {
	switch c.Needs {
	case NeedsSpinBowler:
		return bowler != nil && bowler.BowlType == BowlSpin
	case NeedsPaceBowler:
		return bowler != nil && bowler.BowlType == BowlPace
	}
	return true
}

func isBowler(c Card) bool { return c.Role == RoleBOWL || c.Role == RoleAR }

// cardUnlocked is each card's pool rule; a card not listed is always in.
var cardUnlocked = map[string]func(l Lineup) bool{
	"pinch_hitter": func(l Lineup) bool {
		return slices.ContainsFunc(l.Cards, func(c Card) bool { return c.Attrs.Power >= 80 || HasTrait(c, "Powerplay Hitter") })
	},
	"take_on_spin": func(l Lineup) bool {
		return slices.ContainsFunc(l.Cards, func(c Card) bool { return c.Attrs.VsSpin >= 80 || HasTrait(c, "Spin Basher") })
	},
	"yorker_plan": func(l Lineup) bool {
		return slices.ContainsFunc(l.Cards, func(c Card) bool {
			return HasTrait(c, "Yorker King") || HasTrait(c, "Death Specialist") ||
				(isBowler(c) && c.BowlType == BowlPace && c.Attrs.DeathBowling >= 75)
		})
	},
	"bouncer_barrage": func(l Lineup) bool {
		return slices.ContainsFunc(l.Cards, func(c Card) bool { return isBowler(c) && c.BowlType == BowlPace })
	},
	"spin_choke": func(l Lineup) bool {
		return slices.ContainsFunc(l.Cards, func(c Card) bool { return isBowler(c) && c.BowlType == BowlSpin })
	},
	"slip_cordon": func(l Lineup) bool {
		return slices.ContainsFunc(l.Cards, func(c Card) bool {
			return HasTrait(c, "Safe Hands") || (isBowler(c) && c.BowlType == BowlPace && c.Attrs.Movement >= 75)
		})
	},
}

// UnlockedCards is a squad's pool of cards for a role ("bat" or "bowl"),
// in TacticCards order.
func UnlockedCards(l Lineup, side string) []string {
	var pool []string
	for _, c := range TacticCards {
		if c.Side != side {
			continue
		}
		if rule, ok := cardUnlocked[c.Code]; ok && !rule(l) {
			continue
		}
		pool = append(pool, c.Code)
	}
	return pool
}

// captainCardPrefs is the order in which a captain's strongest captaincy
// attribute reaches for a card, by role.
var captainCardPrefs = map[string]map[string][]string{
	"aggression": {"bat": {"pinch_hitter", "short_boundary", "take_on_spin"}, "bowl": {"bouncer_barrage", "slip_cordon", "yorker_plan"}},
	"tactics":    {"bat": {"rotate_strike", "take_on_spin", "dig_in"}, "bowl": {"spin_choke", "slower_balls", "yorker_plan"}},
	"calm":       {"bat": {"dig_in", "rotate_strike"}, "bowl": {"run_saver", "yorker_plan", "slower_balls"}},
	"flair":      {"bat": {"short_boundary", "pinch_hitter"}, "bowl": {"slower_balls", "bouncer_barrage"}},
}

// CaptainCard is the card a captain brings to a hand: the first card of
// its strongest captaincy attribute's list that is in the pool, otherwise
// the pool's first card ("" for an empty pool).
func CaptainCard(cap Card, unlocked []string, side string) string {
	cp := CaptaincyOf(cap)
	best, trait := cp.Aggression, "aggression"
	if cp.Tactics > best {
		best, trait = cp.Tactics, "tactics"
	}
	if cp.Calm > best {
		best, trait = cp.Calm, "calm"
	}
	if cp.Flair > best {
		trait = "flair"
	}
	for _, code := range captainCardPrefs[trait][side] {
		if slices.Contains(unlocked, code) {
			return code
		}
	}
	if len(unlocked) > 0 {
		return unlocked[0]
	}
	return ""
}

// HandSize is the most cards a side holds for an innings.
const HandSize = 3

// dealHands deals both sides' hands for the innings: the captain's card,
// then the rest drawn from the pool. A Super Over has no cards.
func (s *InningsState) dealHands(batting, bowling Lineup) {
	s.Hands = map[string][]string{}
	s.Dealt = true
	if s.SuperOver {
		return
	}
	deal := func(side, role string, l Lineup, slot int) {
		pool := UnlockedCards(l, role)
		var hand []string
		if cap := CaptainOf(l); cap != nil {
			if c := CaptainCard(*cap, pool, role); c != "" {
				hand = append(hand, c)
			}
		}
		var rest []string
		for _, c := range pool {
			if !slices.Contains(hand, c) {
				rest = append(rest, c)
			}
		}
		rng := s.dice.at(s.Seed, s.Innings, 0, slot)
		for _, i := range rng.Perm(len(rest)) {
			if len(hand) >= HandSize {
				break
			}
			hand = append(hand, rest[i])
		}
		s.Hands[side] = hand
	}
	deal(s.BatSide, "bat", batting, slotBatHand)
	deal(s.BowlSide, "bowl", bowling, slotBowlHand)
}

// checkCard refuses a card a side can't play this over.
func (s *InningsState) checkCard(code, side, role string, bowler *Card) error {
	if code == "" {
		return nil
	}
	if s.SuperOver {
		return errors.New("there are no tactic cards in a Super Over")
	}
	c, ok := TacticCardByCode(code)
	switch {
	case !ok:
		return fmt.Errorf("%q is not a tactic card", code)
	case c.Side != role:
		return fmt.Errorf("%s is a card for the %s side", c.Name, map[string]string{"bat": "batting", "bowl": "bowling"}[c.Side])
	case !slices.Contains(s.Hands[side], code):
		return fmt.Errorf("%s is not in the hand", c.Name)
	case !c.playableWith(bowler):
		kind := map[string]string{NeedsSpinBowler: "a spin bowler", NeedsPaceBowler: "a pace bowler"}[c.Needs]
		return fmt.Errorf("%s needs %s, and this over's bowler isn't one", c.Name, kind)
	}
	return nil
}

// CardOptions are the tactic cards each side may play in the coming over,
// in hand order: those it holds that the over's bowler allows. Both are nil
// when no over call is open.
func (s *InningsState) CardOptions(batting, bowling Lineup) (bat, bowl []string) {
	if d := s.Pending(batting, bowling); d == nil || d.Kind != DecisionOver {
		return nil, nil
	}
	o, err := s.overStartFor(batting, bowling)
	if err != nil {
		return nil, nil
	}
	playable := func(side, role string) []string {
		var out []string
		for _, code := range s.Hands[side] {
			if s.checkCard(code, side, role, o.bowler) == nil {
				out = append(out, code)
			}
		}
		return out
	}
	return playable(s.BatSide, "bat"), playable(s.BowlSide, "bowl")
}

// playCard takes a card out of a side's hand and returns it.
func (s *InningsState) playCard(code, side string) *TacticCard {
	if code == "" {
		return nil
	}
	c, ok := TacticCardByCode(code)
	if !ok {
		return nil
	}
	s.Hands[side] = slices.DeleteFunc(slices.Clone(s.Hands[side]), func(h string) bool { return h == code })
	return &c
}

// behindTheRate: in a chase, needing more than a run an over above the
// current rate; batting first, 3+ runs below the pitch's par pace.
func (s *InningsState) behindTheRate(o overStart) bool {
	if o.sit.chasing() {
		return o.sit.requiredVsCurrent() > 1
	}
	par := float64(PitchByCode(s.Pitch).Par) / float64(OversPerInnings)
	return float64(o.sit.runs) < mul(par, float64(o.sit.over))-3
}

// cardMoment is a captain's sense of when a card is worth playing.
func (s *InningsState) cardMoment(c TacticCard, o overStart) bool {
	last := o.over == s.Overs-1
	behind := s.behindTheRate(o)
	switch c.Code {
	case "pinch_hitter":
		return PhaseOf(o.over) == PhasePowerplay || (o.sit.chasing() && behind)
	case "rotate_strike":
		return s.DotStreak >= 2 || PhaseOf(o.over) == PhaseMiddle
	case "take_on_spin":
		return behind
	case "dig_in":
		return s.Wickets >= 3 && !behind
	case "short_boundary":
		return last || behind
	case "yorker_plan":
		return last
	case "bouncer_barrage":
		return o.over >= 3 || (o.striker != nil && o.striker.Attrs.VsPace < MatchupWeakBelow)
	case "slower_balls":
		return behind
	case "spin_choke":
		return !behind
	case "slip_cordon":
		return PhaseOf(o.over) == PhasePowerplay || (o.striker != nil && s.Faced[o.striker.ID] < SetBatterAt)
	case "run_saver":
		return o.sit.chasing() && o.over >= s.Overs-2
	}
	return false
}

// captainCard is the card a side's captain plays this over, "" for none:
// a card whose moment it is, with a chance that grows with Tactics; in the
// innings' last over, its best card left, so none is wasted.
func (s *InningsState) captainCard(o overStart, bat bool) string {
	captain, side, slot := o.bowlCaptain, s.BowlSide, slotBowlCard
	if bat {
		captain, side, slot = o.batCaptain, s.BatSide, slotBatCard
	}
	if s.SuperOver || captain == nil || len(s.Hands[side]) == 0 {
		return ""
	}
	var good, playable []string
	for _, code := range s.Hands[side] {
		c, ok := TacticCardByCode(code)
		if !ok || !c.playableWith(o.bowler) {
			continue
		}
		playable = append(playable, code)
		if s.cardMoment(c, o) {
			good = append(good, code)
		}
	}
	switch {
	case o.over == s.Overs-1 && len(good) > 0:
		return good[0]
	case o.over == s.Overs-1 && len(playable) > 0:
		return playable[0]
	case len(good) == 0:
		return ""
	}
	rng := s.dice.at(s.Seed, s.Innings, o.over, slot)
	if rng.Float64() < CardPlayBase+float64(effectiveTactics(*captain, 0))/CardPlayTacticsDivisor {
		return good[0]
	}
	return ""
}

// A captain plays a card whose moment it is with chance
// CardPlayBase + Tactics/CardPlayTacticsDivisor.
const (
	CardPlayBase           = 0.65
	CardPlayTacticsDivisor = 200.0
)
