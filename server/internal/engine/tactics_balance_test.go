package engine

import "testing"

// TestCardBalance: no card is best in every situation (design 4). Each
// card's gain in a state is the over game's safe-mix value with it minus
// without it, for the side playing it, the other side playing no card.
func TestCardBalance(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	best := map[string]int{}
	positive := map[string]int{}
	states := 0
	for _, c := range reasonStates {
		for _, bowlerType := range []BowlType{BowlPace, BowlSpin} {
			st, bat, bowl := reasonState(t, c[0], c[1], c[2], c[3])
			for _, card := range bowl.Cards {
				if isBowler(card) && card.BowlType == bowlerType {
					st.NextBowler = card.ID
					break
				}
			}
			bowler := CardByID(bowl.Cards, st.NextBowler)
			base, err := st.OverGame(bat, bowl)
			if err != nil {
				t.Fatal(err)
			}
			_, _, v0 := SafeMix(base)
			states++
			for _, role := range []string{"bat", "bowl"} {
				top, topGain := "", -1.0
				for _, card := range TacticCards {
					if card.Side != role || !card.playableWith(bowler) {
						continue
					}
					bc, wc := card.Code, ""
					if role == "bowl" {
						bc, wc = "", card.Code
					}
					v, err := st.OverGameWithCards(bat, bowl, bc, wc)
					if err != nil {
						t.Fatal(err)
					}
					_, _, v1 := SafeMix(v)
					gain := v1 - v0
					if role == "bowl" {
						gain = -gain
					}
					if gain > 0 {
						positive[card.Code]++
					}
					if gain > topGain {
						top, topGain = card.Code, gain
					}
				}
				best[top]++
			}
		}
	}
	for _, card := range TacticCards {
		t.Logf("%-16s best in %2d of %d states, helps in %2d", card.Code, best[card.Code], states, positive[card.Code])
		switch {
		case best[card.Code] == 0:
			t.Errorf("%s is never the best %s card", card.Name, card.Side)
		case best[card.Code] == states:
			t.Errorf("%s is the best %s card in every state", card.Name, card.Side)
		}
		if positive[card.Code] == 0 {
			t.Errorf("%s never helps the side that plays it", card.Name)
		}
	}
}
