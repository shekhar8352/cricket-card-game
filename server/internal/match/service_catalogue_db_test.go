package match

import (
	"slices"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
)

// A cricketer taken off the catalogue is never offered again, but cards of them
// that players own keep working: in a team, in a match under way, and in training.
func TestRetiredCricketerCardsKeepWorking(t *testing.T) {
	s, ctx := testService(t)
	const id = "retired-test"
	dbExec(t, s, `INSERT INTO players (id, name, country, role, bat_hand, bowl_type, base_rarity, attrs, traits)
		SELECT $1, 'Retired Test', country, role, bat_hand, bowl_type, base_rarity, attrs, traits FROM players WHERE id = 'virat-kohli'
		ON CONFLICT (id) DO NOTHING`, id)
	offered, err := s.Store.Players(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(offered, func(c engine.Card) bool { return c.PlayerID == id }) {
		t.Error("a retired cricketer is still offered")
	}

	u := newPlayer(t, s, ctx)
	retired := engine.Card{PlayerID: id, Rarity: engine.RarityLegend}
	first, second := give(t, s, ctx, u, retired, 1), give(t, s, ctx, u, retired, 1)
	for _, c := range mustCards(t, s, ctx, u) {
		if c.ID.String() == first && (c.Player.Name != "Retired Test" || engine.Overall(c.Player) < 80) {
			t.Errorf("the card loads as %s, rated %d", c.Player.Name, engine.Overall(c.Player))
		}
	}

	m := botMatchAtCall(t, s, ctx, u) // the best team, so it includes the retired Legend
	_, cs := savedCards(t, s, ctx, m.ID, u.ID.String())
	if !slices.ContainsFunc(cs, func(c engine.Card) bool { return c.PlayerID == id }) {
		t.Fatal("the retired cricketer isn't in the team")
	}
	if err := s.Store.Seed(ctx); err != nil { // the server restarts mid-match
		t.Fatal(err)
	}
	playOut(t, s, ctx, u, m, nil)

	checkTraining(t, s, ctx, u, first, "", second)
}

// Retired legends have a row, so that a player can own a card of one, but
// nothing that draws from the catalogue can give or field them.
func TestRetiredLegendsAreNeverOffered(t *testing.T) {
	s, ctx := testService(t)
	offered, err := s.Store.Players(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(offered) != len(seedcatalog.All()) {
		t.Errorf("%d cricketers are offered, want %d", len(offered), len(seedcatalog.All()))
	}
	for _, c := range offered {
		if seedcatalog.IsRetired(c.PlayerID) {
			t.Errorf("%s is offered", c.Name)
		}
	}
	u := newPlayer(t, s, ctx)
	for _, l := range seedcatalog.Legends() {
		id := give(t, s, ctx, u, l, 1)
		for _, c := range mustCards(t, s, ctx, u) {
			if c.ID.String() != id {
				continue
			}
			got := c.ToEngine()
			l.Growth = got.Growth
			if got.Name != l.Name || got.Rarity != engine.RarityLegend || engine.Overall(got) != engine.Overall(l) || *got.Captaincy != *l.Captaincy {
				t.Errorf("%s's card loads as %s, %s, rated %d", l.Name, got.Name, got.Rarity, engine.Overall(got))
			}
		}
	}
}
