package engine

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestTacticCardsTable(t *testing.T) {
	sides := map[string]int{}
	seen := map[string]bool{}
	for _, c := range TacticCards {
		if seen[c.Code] {
			t.Errorf("card %s listed twice", c.Code)
		}
		seen[c.Code] = true
		sides[c.Side]++
		if c.Name == "" || c.Description == "" || c.Unlock == "" {
			t.Errorf("card %s needs a name, a description and its pool rule", c.Code)
		}
		if c.Needs != "" && c.Needs != NeedsSpinBowler && c.Needs != NeedsPaceBowler {
			t.Errorf("card %s needs %q, not a bowler type", c.Code, c.Needs)
		}
	}
	if sides["bat"] != 5 || sides["bowl"] != 6 {
		t.Errorf("cards by side %v, want 5 bat and 6 bowl", sides)
	}
	for _, k := range CardCounters {
		a, okA := TacticCardByCode(k.Card)
		b, okB := TacticCardByCode(k.Beats)
		if !okA || !okB || a.Side == b.Side {
			t.Errorf("counter %s beats %s: want two cards of opposite sides", k.Card, k.Beats)
		}
		if k.Name == "" || k.Description == "" {
			t.Errorf("counter %s beats %s needs a name and a description", k.Card, k.Beats)
		}
	}
}

func handOf(s *InningsState, side string) []string { return s.Hands[side] }

func TestHandsDealt(t *testing.T) {
	bat, bowl := ReferenceSeven("h"), ReferenceSeven("a")
	for seed := int64(1); seed <= 40; seed++ {
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for side, l := range map[string]Lineup{"home": bat, "away": bowl} {
			role := "bat"
			if side == "away" {
				role = "bowl"
			}
			hand, pool := handOf(s, side), UnlockedCards(l, role)
			if len(hand) != 3 {
				t.Fatalf("seed %d: %s hand %v, want 3 cards", seed, side, hand)
			}
			if want := CaptainCard(*CaptainOf(l), pool, role); hand[0] != want {
				t.Errorf("seed %d: %s hand starts %s, want the captain's card %s", seed, side, hand[0], want)
			}
			for i, code := range hand {
				c, ok := TacticCardByCode(code)
				if !ok || c.Side != role || !slices.Contains(pool, code) || slices.Contains(hand[:i], code) {
					t.Errorf("seed %d: %s hand %v: %s is not a fresh %s card from the pool %v", seed, side, hand, code, role, pool)
				}
			}
		}
		again := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		if !reflect.DeepEqual(again.Hands, s.Hands) {
			t.Errorf("seed %d: hands %v then %v from the same seed", seed, s.Hands, again.Hands)
		}
	}

	noSpin := ReferenceSeven("a")
	for i := range noSpin.Cards {
		noSpin.Cards[i].BowlType = BowlPace
	}
	if slices.Contains(UnlockedCards(noSpin, "bowl"), "spin_choke") {
		t.Error("a side with no spinner has Spin choke in its pool")
	}
	if !slices.Contains(UnlockedCards(bowl, "bowl"), "spin_choke") {
		t.Error("a side with a spinner lacks Spin choke")
	}

	so := firstInningsSetup(1)
	so.SuperOver, so.Overs, so.MaxWickets = true, 1, 2
	if s := mustInnings(t, so, bat, bowl); len(s.Hands["home"])+len(s.Hands["away"]) != 0 {
		t.Errorf("Super Over hands %v, want none", s.Hands)
	}
}

func TestCardPlayedOnceAndRecorded(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(3), bat, bowl)
	s.Hands["home"] = []string{"rotate_strike", "dig_in"}
	evs := playOver(t, s, bat, bowl, OverInput{Bat: &SideCall{Approach: ApproachBalanced, Card: "rotate_strike"}})
	if got := s.Hands["home"]; !reflect.DeepEqual(got, []string{"dig_in"}) {
		t.Errorf("hand after playing Rotate the strike %v, want [dig_in]", got)
	}
	if s.Calls[0].BatCard != "rotate_strike" || s.Calls[0].BowlCard != "" {
		t.Errorf("over call cards %q/%q, want rotate_strike/none", s.Calls[0].BatCard, s.Calls[0].BowlCard)
	}
	for _, ev := range evs {
		if ev.BatCard != "rotate_strike" || ev.BowlCard != "" {
			t.Errorf("ball %d.%d cards %q/%q, want rotate_strike/none", ev.Over, ev.Ball, ev.BatCard, ev.BowlCard)
		}
	}
	next := playOver(t, s, bat, bowl, OverInput{Bat: &SideCall{}})
	for _, ev := range next {
		if ev.BatCard != "" {
			t.Errorf("ball %d.%d of the next over still carries %q", ev.Over, ev.Ball, ev.BatCard)
		}
	}
}

func TestCheckCallRefusesBadCards(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	fresh := func(bowler string) *InningsState {
		s := mustInnings(t, firstInningsSetup(5), bat, bowl)
		s.Hands["home"] = []string{"take_on_spin", "dig_in"}
		s.Hands["away"] = []string{"spin_choke", "bouncer_barrage"}
		s.NextBowler = bowler
		return s
	}
	cases := []struct {
		name, bowler string
		in           OverInput
	}{
		{"not in the hand", "ap1", OverInput{Bat: &SideCall{Card: "pinch_hitter"}}},
		{"not a card", "ap1", OverInput{Bat: &SideCall{Card: "googly"}}},
		{"the other side's kind", "ap1", OverInput{Bat: &SideCall{Card: "spin_choke"}}},
		{"take on the spinner against pace", "ap1", OverInput{Bat: &SideCall{Card: "take_on_spin"}}},
		{"spin choke with a pacer", "ap1", OverInput{Bowl: &SideCall{Card: "spin_choke"}}},
		{"bouncers from a spinner", "as1", OverInput{Bowl: &SideCall{Card: "bouncer_barrage"}}},
	}
	for _, c := range cases {
		s := fresh(c.bowler)
		before := stateJSON(t, s)
		if err := s.CheckCall(bat, bowl, c.in); err == nil {
			t.Errorf("%s: CheckCall accepted it", c.name)
		}
		if _, err := s.Play(bat, bowl, c.in); err == nil {
			t.Errorf("%s: Play accepted it", c.name)
		}
		if after := stateJSON(t, s); after != before {
			t.Errorf("%s: a refused call changed the state", c.name)
		}
	}

	// A played card is gone.
	s := fresh("as1")
	playOver(t, s, bat, bowl, OverInput{Bat: &SideCall{Card: "take_on_spin"}})
	if err := s.CheckCall(bat, bowl, OverInput{Bat: &SideCall{Card: "take_on_spin"}}); err == nil {
		t.Error("a card already played was accepted again")
	}

	// No cards in a Super Over.
	so := firstInningsSetup(5)
	so.SuperOver, so.Overs, so.MaxWickets = true, 1, 2
	sup := mustInnings(t, so, bat, bowl)
	if err := sup.CheckCall(bat, bowl, OverInput{Bat: &SideCall{Card: "dig_in"}}); err == nil {
		t.Error("a Super Over accepted a tactic card")
	}
}

func TestCardCounterHalves(t *testing.T) {
	ph, _ := TacticCardByCode("pinch_hitter")
	yp, _ := TacticCardByCode("yorker_plan")
	at := func(bat, bowl *TacticCard) BallCalc {
		in, _ := neutralBall(2)
		in.BatCard, in.BowlCard = bat, bowl
		return ComputeBall(in)
	}
	none, yorkers, both := at(nil, nil), at(nil, &yp), at(&ph, &yp)
	diff := func(a, b BallCalc) WeightDelta {
		wa, wb := a.Weights(), b.Weights()
		return WeightDelta{
			Dot: wa[OutcomeDot] - wb[OutcomeDot], One: wa[OutcomeOne] - wb[OutcomeOne], Two: wa[OutcomeTwo] - wb[OutcomeTwo],
			Four: wa[OutcomeFour] - wb[OutcomeFour], Six: wa[OutcomeSix] - wb[OutcomeSix], Wicket: wa[OutcomeWicket] - wb[OutcomeWicket],
		}
	}
	if got := diff(yorkers, none); got != yp.Effect {
		t.Errorf("Yorker plan alone moves the ball by %+v, want its effect %+v", got, yp.Effect)
	}
	if got, want := diff(both, yorkers), halfDelta(ph.Effect); got != want {
		t.Errorf("Pinch hitter into Yorker plan moves the ball by %+v, want half its effect %+v", got, want)
	}
	if both.CardCountered == "" || yorkers.CardCountered != "" {
		t.Errorf("counter named %q with both cards and %q with one, want a name only with both", both.CardCountered, yorkers.CardCountered)
	}
}

func TestCardsLeaveOtherLuckAlone(t *testing.T) {
	saved := TacticCards
	TacticCards = append(slices.Clone(saved), TacticCard{Code: "test_blank", Name: "Blank", Side: "bat"})
	defer func() { TacticCards = saved }()
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	play := func(card string) []BallEvent {
		s := mustInnings(t, firstInningsSetup(11), bat, bowl)
		s.Hands["home"] = []string{"test_blank"}
		var all []BallEvent
		for over := 0; !s.Done(); over++ {
			call := &SideCall{}
			if over == 1 {
				call.Card = card
			}
			all = append(all, playOver(t, s, bat, bowl, OverInput{Bat: call, Bowl: &SideCall{}})...)
		}
		for i := range all {
			all[i].BatCard = ""
		}
		return all
	}
	if a, b := play("test_blank"), play(""); !reflect.DeepEqual(a, b) {
		t.Error("playing a card with no effect changed the match: a card must draw no ball luck")
	}
}

func TestPre3bStateResumes(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(7), bat, bowl)
	var raw map[string]any
	if err := json.Unmarshal([]byte(stateJSON(t, s)), &raw); err != nil {
		t.Fatal(err)
	}
	delete(raw, "hands")
	delete(raw, "dealt")
	b, _ := json.Marshal(raw)
	var old InningsState
	if err := json.Unmarshal(b, &old); err != nil {
		t.Fatal(err)
	}
	if err := old.CheckCall(bat, bowl, OverInput{Bat: &SideCall{Card: "dig_in"}}); err == nil {
		t.Error("a pre-3b state accepted a card it was never dealt")
	}
	evs, err := old.PlayToEnd(bat, bowl)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.BatCard != "" || ev.BowlCard != "" {
			t.Fatalf("a pre-3b state played a card: %+v", ev)
		}
	}
	if len(old.Hands["home"])+len(old.Hands["away"]) != 0 {
		t.Errorf("a pre-3b state was dealt hands mid-innings: %v", old.Hands)
	}
}

// checkCaptainCards plays an innings to its end with every call left to
// the captains and checks the cards they played against the hands dealt.
func checkCaptainCards(t *testing.T, st *InningsState, bat, bowl Lineup, played map[string]int, innings map[string]int) {
	t.Helper()
	dealt := map[string][]string{}
	for side, h := range st.Hands {
		dealt[side] = slices.Clone(h)
	}
	balls, err := st.PlayToEnd(bat, bowl)
	if err != nil {
		t.Fatal(err)
	}
	bowlerOf := map[int]*Card{}
	for _, ev := range balls {
		bowlerOf[ev.Over] = CardByID(bowl.Cards, ev.BowlerID)
	}
	used := map[string][]string{}
	for _, c := range st.Calls {
		for side, code := range map[string]string{st.BatSide: c.BatCard, st.BowlSide: c.BowlCard} {
			if code == "" {
				continue
			}
			card, _ := TacticCardByCode(code)
			if !slices.Contains(dealt[side], code) || slices.Contains(used[side], code) {
				t.Errorf("over %d: %s played %s, not in its hand %v or already played %v", c.Over+1, side, code, dealt[side], used[side])
			}
			if !card.playableWith(bowlerOf[c.Over]) {
				t.Errorf("over %d: %s played %s against a bowler it needs another type of", c.Over+1, side, code)
			}
			used[side] = append(used[side], code)
		}
	}
	for side := range dealt {
		innings[side]++
		if len(used[side]) > 0 {
			played[side]++
		}
	}
}

func TestCaptainPlaysItsHand(t *testing.T) {
	home, away := makeXI("h", 0), makeXI("a", 0)
	played, innings := map[string]int{}, map[string]int{}
	for seed := int64(1); seed <= 200; seed++ {
		fi, st, err := StartFirstInnings(seed, home, away, TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		bat, bowl := sideLineup(home, away, fi.FirstSide), sideLineup(home, away, fi.SecondSide)
		first := map[string]int{}
		checkCaptainCards(t, st, bat, bowl, played, first)
		for k, v := range first {
			innings[k] += v
		}
		balls, _ := st.PlayToEnd(bat, bowl) // already done: no balls
		fi.Close(st, bat, bowl, balls)
		st2, err := StartSecondInnings(seed, home, away, fi, "", "")
		if err != nil {
			t.Fatal(err)
		}
		checkCaptainCards(t, st2, bowl, bat, played, innings)
	}
	total, withCard := 0, 0
	for side, n := range innings {
		total += n
		withCard += played[side]
	}
	if share := float64(withCard) / float64(total); share < 0.95 {
		t.Errorf("captains played a card in %.1f%% of their innings, want 95%%+", 100*share)
	}
}

func TestOverGameWithCards(t *testing.T) {
	st, bat, bowl := reasonState(t, 0, 2, 5, 0) // last pair in: a wicket ends the innings
	plain, err := st.OverGame(bat, bowl)
	if err != nil {
		t.Fatal(err)
	}
	none, err := st.OverGameWithCards(bat, bowl, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if none != plain {
		t.Errorf("no cards gives %v, OverGame %v", none, plain)
	}
	dig, _ := st.OverGameWithCards(bat, bowl, "dig_in", "")
	if dig[0][2] <= plain[0][2] {
		t.Errorf("Dig in: Play safe into Attack worth %.4f, without it %.4f; want more (fewer wickets)", dig[0][2], plain[0][2])
	}
	// The counter, where Pinch hitter clearly helps: the last over of a
	// chase that is behind the rate.
	st, bat, bowl = reasonState(t, 1, 4, 1, -1)
	plain, _ = st.OverGame(bat, bowl)
	ph, _ := st.OverGameWithCards(bat, bowl, "pinch_hitter", "")
	yp, _ := st.OverGameWithCards(bat, bowl, "", "yorker_plan")
	both, _ := st.OverGameWithCards(bat, bowl, "pinch_hitter", "yorker_plan")
	alone, halved := ph[1][1]-plain[1][1], both[1][1]-yp[1][1]
	if alone == 0 || math.Signbit(alone) != math.Signbit(halved) || math.Abs(halved) >= math.Abs(alone) {
		t.Errorf("Pinch hitter moves Balanced vs Balanced by %+.4f alone and %+.4f into Yorker plan: want the same way, smaller", alone, halved)
	}
	if _, err := st.OverGameWithCards(bat, bowl, "googly", ""); err == nil {
		t.Error("an unknown card was scored")
	}
}

// CardOptions is what each side may play in the coming over: its hand,
// less the cards the over's bowler can't take.
func TestCardOptions(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(5), bat, bowl)
	s.Hands["home"] = []string{"take_on_spin", "dig_in", "short_boundary"}
	s.Hands["away"] = []string{"spin_choke", "bouncer_barrage", "run_saver"}
	for _, c := range []struct {
		bowler    string
		bat, bowl []string
	}{
		{"ap1", []string{"dig_in", "short_boundary"}, []string{"bouncer_barrage", "run_saver"}},
		{"as1", []string{"take_on_spin", "dig_in", "short_boundary"}, []string{"spin_choke", "run_saver"}},
	} {
		s.NextBowler = c.bowler
		before := stateJSON(t, s)
		gotBat, gotBowl := s.CardOptions(bat, bowl)
		if !reflect.DeepEqual(gotBat, c.bat) || !reflect.DeepEqual(gotBowl, c.bowl) {
			t.Errorf("%s to bowl: options %v / %v, want %v / %v", c.bowler, gotBat, gotBowl, c.bat, c.bowl)
		}
		if stateJSON(t, s) != before {
			t.Errorf("%s to bowl: CardOptions changed the state", c.bowler)
		}
		for side, codes := range map[string][]string{"bat": gotBat, "bowl": gotBowl} {
			for _, code := range codes {
				in := OverInput{Bat: &SideCall{Card: code}}
				if side == "bowl" {
					in = OverInput{Bowl: &SideCall{Card: code}}
				}
				if err := s.CheckCall(bat, bowl, in); err != nil {
					t.Errorf("%s to bowl: offered %s, then refused it: %v", c.bowler, code, err)
				}
			}
		}
	}

	// A played card is gone from the next over's options.
	s.NextBowler = "as1"
	playOver(t, s, bat, bowl, OverInput{Bat: &SideCall{Card: "take_on_spin"}, Bowl: &SideCall{}})
	s.NextBowler = "as1"
	if got, _ := s.CardOptions(bat, bowl); slices.Contains(got, "take_on_spin") {
		t.Errorf("a played card is still offered: %v", got)
	}

	// None while an over is under way, or once the innings is over.
	s.Mid = &OverInProgress{}
	if b, w := s.CardOptions(bat, bowl); b != nil || w != nil {
		t.Errorf("mid-over options %v / %v, want none", b, w)
	}
	s.Mid, s.Over = nil, s.Overs
	if b, w := s.CardOptions(bat, bowl); b != nil || w != nil {
		t.Errorf("options after the innings %v / %v, want none", b, w)
	}
}

// A refusal names everything the side may call, its card included.
func TestCallRefusalNamesCards(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(5), bat, bowl)
	for want, in := range map[string]OverInput{
		"the batting side calls only its approach, masterstroke and card":           {Bat: &SideCall{Field: FieldAttack}},
		"the bowling side calls only its field, next bowler, masterstroke and card": {Bowl: &SideCall{Approach: ApproachAttack}},
	} {
		if err := s.CheckCall(bat, bowl, in); err == nil || err.Error() != want {
			t.Errorf("refusal %v, want %q", err, want)
		}
	}
}
