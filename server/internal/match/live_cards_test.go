package match

import (
	"slices"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// cardOption is a card side may play at the open over call, or "".
func cardOption(l *LiveState, side string) string {
	bat, bowl := l.lineups()
	b, w := l.Inn.CardOptions(bat, bowl)
	if side == l.Inn.BowlSide {
		b = w
	}
	if len(b) == 0 {
		return ""
	}
	return b[0]
}

func sideCall(l *LiveState, side, card string) *engine.SideCall {
	if side == l.Inn.BatSide {
		return &engine.SideCall{Approach: engine.ApproachBalanced, Card: card}
	}
	return &engine.SideCall{Field: engine.FieldBalanced, Card: card}
}

// A card named on a player's call is played: it is on the reveal and on
// every ball of the over, and it has left the hand. Not naming one plays none.
func TestLiveCardCall(t *testing.T) {
	for _, name := range []bool{true, false} {
		home, away := testSides(10)
		l, _, err := NewLive(10, home, away, "")
		if err != nil {
			t.Fatal(err)
		}
		cards := map[string]string{}
		answers := map[string]Answer{}
		for _, side := range l.Pending.Sides {
			code := ""
			if name {
				if code = cardOption(l, side); code == "" {
					t.Fatalf("%s has no card to play in the first over", side)
				}
			}
			cards[side] = code
			answers[side] = Answer{Side: side, Source: "player", Call: sideCall(l, side, code)}
		}
		bat, bowl := l.Inn.BatSide, l.Inn.BowlSide
		step, err := l.Resolve(l.Pending.Seq, answers)
		if err != nil {
			t.Fatal(err)
		}
		if len(step.Reveals) != 1 || step.Reveals[0].Call.BatCard != cards[bat] || step.Reveals[0].Call.BowlCard != cards[bowl] {
			t.Fatalf("reveals %+v, want cards %v", step.Reveals, cards)
		}
		if len(step.Balls) == 0 {
			t.Fatal("no balls played")
		}
		for _, b := range step.Balls {
			if b.BatCard != cards[bat] || b.BowlCard != cards[bowl] {
				t.Fatalf("ball %d.%d has cards %q / %q, want %v", b.Over, b.Ball, b.BatCard, b.BowlCard, cards)
			}
		}
		for side, code := range cards {
			want := engine.HandSize
			if name {
				want--
			}
			if hand := l.Inn.Hands[side]; len(hand) != want || (name && slices.Contains(hand, code)) {
				t.Fatalf("%s holds %v after playing %q", side, hand, code)
			}
		}
	}
}

// A bad card is refused without touching the match, and the same decision
// can then be answered properly.
func TestLiveCardRefusals(t *testing.T) {
	home, away := testSides(9)
	l, _, err := NewLive(9, home, away, "")
	if err != nil {
		t.Fatal(err)
	}
	bat, bowl := l.Inn.BatSide, l.Inn.BowlSide
	_, bowlL := l.lineups()
	wrongType := "take_on_spin"
	if engine.CardByID(bowlL.Cards, l.Pending.Bowler).BowlType == engine.BowlSpin {
		t.Fatal("this test needs a pace bowler to open")
	}
	l.Inn.Hands[bat] = []string{"dig_in", wrongType}
	bad := map[string]Answer{
		"not in the hand":     {Side: bat, Source: "player", Call: &engine.SideCall{Card: "short_boundary"}},
		"wrong bowler type":   {Side: bat, Source: "player", Call: &engine.SideCall{Card: wrongType}},
		"the other side's":    {Side: bat, Source: "player", Call: &engine.SideCall{Card: l.Inn.Hands[bowl][0]}},
		"not a card":          {Side: bat, Source: "player", Call: &engine.SideCall{Card: "googly"}},
		"a batting side card": {Side: bowl, Source: "player", Call: &engine.SideCall{Card: "dig_in"}},
	}
	seq, before := l.Pending.Seq, liveJSON(t, l)
	for name, a := range bad {
		if err := l.Check(seq, a); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if liveJSON(t, l) != before {
			t.Fatalf("%s: a refused card changed the state", name)
		}
	}
	good := map[string]Answer{
		bat:  {Side: bat, Source: "player", Call: &engine.SideCall{Card: "dig_in"}},
		bowl: {Side: bowl, Source: "captain"},
	}
	if _, err := l.Resolve(seq, good); err != nil {
		t.Fatalf("a good card after the refusals: %v", err)
	}
	// Played once, gone: the same card is refused at that side's next call.
	for l.Pending != nil && l.Pending.Kind != engine.DecisionOver {
		answers := map[string]Answer{}
		for _, side := range l.Pending.Sides {
			answers[side] = captainAnswer(l, side)
		}
		if _, err := l.Resolve(l.Pending.Seq, answers); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Check(l.Pending.Seq, Answer{Side: bat, Source: "player", Call: &engine.SideCall{Card: "dig_in"}}); err == nil {
		t.Error("a card already played was accepted again")
	}
}

// The bot plays its hand too, in the overs it read as well.
func TestBotPlaysCards(t *testing.T) {
	t.Parallel()
	const n = 30
	matches, readOvers := 0, 0
	for seed := int64(1); seed <= n; seed++ {
		home, away := testSides(seed)
		played := 0
		run := playLive(t, seed, home, away, "away", captainAnswer, false, nil)
		for _, r := range run.reveals {
			card := r.Call.BowlCard
			if side := run.result.Innings[r.Innings].BattingSide; side == "away" {
				card = r.Call.BatCard
			}
			if card != "" {
				played++
				if r.BotRead {
					readOvers++
				}
			}
		}
		if played > 0 {
			matches++
		}
	}
	if float64(matches) < 0.95*n {
		t.Errorf("the bot played a card in %d of %d matches, want 95%%", matches, n)
	}
	if readOvers == 0 {
		t.Error("the bot never played a card in an over it read")
	}
}
