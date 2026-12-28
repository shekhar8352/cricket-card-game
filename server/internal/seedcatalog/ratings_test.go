package seedcatalog

import (
	"maps"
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
		if len(n) > 5 {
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

// The mix the owner approved for phase 3 (2026-12): more Indian players,
// fewer Bangladesh ones and no new Legend.
func TestCatalogueMix(t *testing.T) {
	teams, rarities, indian := map[string]int{}, map[engine.Rarity]int{}, map[engine.Rarity]int{}
	ids, names := map[string]bool{}, map[string]bool{}
	traits := map[string]bool{}
	for _, tr := range engine.TraitCatalog {
		traits[tr.Code] = true
	}
	for _, c := range All() {
		for _, tr := range c.Traits {
			if !traits[tr] {
				t.Errorf("%s: no trait is called %q", c.Name, tr)
			}
		}
		if ids[c.PlayerID] || names[c.Name] {
			t.Errorf("%s (%s) is listed twice", c.Name, c.PlayerID)
		}
		ids[c.PlayerID], names[c.Name] = true, true
		teams[c.Country]++
		rarities[c.Rarity]++
		if c.Country == "IND" {
			indian[c.Rarity]++
		}
		if keeps := c.Attrs.Keeping > 50; keeps != (c.Role == engine.RoleWK) {
			t.Errorf("%s: keeping %d doesn't fit role %s", c.Name, c.Attrs.Keeping, c.Role)
		}
	}
	want := map[string]int{"IND": 57, "AUS": 27, "ENG": 26, "SA": 23, "NZ": 22, "WI": 21, "AFG": 19, "SL": 19, "BAN": 8}
	if !maps.Equal(teams, want) {
		t.Errorf("%d cricketers by team %v, want 222: %v", len(ids), teams, want)
	}
	if n := rarities[engine.RarityLegend]; n != 21 {
		t.Errorf("%d Legends, want 21", n)
	}
	for r, n := range rarities {
		if share := 100 * indian[r] / n; share < 22 {
			t.Errorf("%d%% of %s cards are Indian, want at least 22%%", share, r)
		}
	}
	for _, id := range []string{"soumya-sarkar", "nasum-ahmed", "shoriful-islam", "hasan-mahmud", "mahedi-hasan"} {
		if ids[id] {
			t.Errorf("%s is still given out", id)
		}
	}
}
