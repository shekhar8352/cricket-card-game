package seedcatalog

import (
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// trained is a cricketer's overall rating at the card's highest level.
func trained(c engine.Card) int {
	c.Growth, c.Level = engine.GrowthGap, engine.LevelCap(c.Rarity)
	return engine.Overall(c)
}

func TestNoCardAbove94(t *testing.T) {
	for _, c := range All() {
		if o := trained(c); o > 94 {
			t.Errorf("%s reaches %d fully trained, want 94 at most", c.Name, o)
		}
	}
}

// Fully trained cards of one role and rarity must not bunch on one rating.
func TestRatingsSpread(t *testing.T) {
	type group struct {
		role   engine.Role
		rarity engine.Rarity
		rating int
	}
	names := map[group][]string{}
	for _, c := range All() {
		g := group{c.Role, c.Rarity, trained(c)}
		names[g] = append(names[g], c.Name)
	}
	for g, n := range names {
		if len(n) > 4 {
			t.Errorf("%d %s %s cards are all %d fully trained: %v", len(n), g.rarity, g.role, g.rating, n)
		}
	}
}

func TestNoPakistanPlayers(t *testing.T) {
	for _, c := range All() {
		if c.Country == "PAK" {
			t.Errorf("%s: Pakistan players are not added to the game", c.Name)
		}
	}
}
