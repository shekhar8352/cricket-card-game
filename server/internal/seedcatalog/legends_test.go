package seedcatalog

import (
	"slices"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func TestLegendList(t *testing.T) {
	traits := map[string]bool{}
	for _, tr := range engine.TraitCatalog {
		traits[tr.Code] = true
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for _, c := range All() {
		ids[c.PlayerID], names[c.Name] = true, true
		if IsRetired(c.PlayerID) {
			t.Errorf("%s is in the catalogue, but counts as retired", c.Name)
		}
	}
	all := Legends()
	if len(all) != 12 {
		t.Fatalf("%d retired legends, want 12", len(all))
	}
	for _, c := range all {
		if ids[c.PlayerID] || names[c.Name] {
			t.Errorf("%s is listed twice, or can be won in matches", c.Name)
		}
		ids[c.PlayerID], names[c.Name] = true, true
		if !IsRetired(c.PlayerID) {
			t.Errorf("%s doesn't count as retired", c.Name)
		}
		if c.Country == "PAK" {
			t.Errorf("%s: Pakistan players are not added to the game", c.Name)
		}
		if c.Rarity != engine.RarityLegend || c.Level != 1 {
			t.Errorf("%s is a level %d %s card", c.Name, c.Level, c.Rarity)
		}
		for _, tr := range c.Traits {
			if !traits[tr] {
				t.Errorf("%s: no trait is called %q", c.Name, tr)
			}
		}
		if _, ok := captains[c.PlayerID]; !ok || c.Captaincy == nil {
			t.Errorf("%s has no captain ratings of their own", c.Name)
		}
		if keeps := c.Attrs.Keeping > 50; keeps != (c.Role == engine.RoleWK) {
			t.Errorf("%s: keeping %d doesn't fit role %s", c.Name, c.Attrs.Keeping, c.Role)
		}
	}
}

func idsOf(cs []engine.Card) (out []string) {
	for _, c := range cs {
		out = append(out, c.PlayerID)
	}
	return out
}

func TestLegendsOfASeason(t *testing.T) {
	seen := map[string]bool{}
	for n := 1; n <= 4; n++ {
		three := LegendsOf(n)
		if len(three) != 3 {
			t.Fatalf("season %d offers %d legends", n, len(three))
		}
		if r := three[0].Role; r != engine.RoleBAT && r != engine.RoleWK {
			t.Errorf("season %d: the first is a %s", n, r)
		}
		if three[1].Role != engine.RoleAR || three[2].Role != engine.RoleBOWL {
			t.Errorf("season %d: %s and %s, want an all-rounder and a bowler", n, three[1].Role, three[2].Role)
		}
		indian := 0
		for _, c := range three {
			seen[c.PlayerID] = true
			if c.Country == "IND" {
				indian++
			}
		}
		if indian != 1 {
			t.Errorf("season %d has %d Indian legends, want 1", n, indian)
		}
		if again := LegendsOf(n + 4); !slices.Equal(idsOf(again), idsOf(three)) {
			t.Errorf("season %d offers %v, season %d %v", n+4, idsOf(again), n, idsOf(three))
		}
	}
	if len(seen) != 12 {
		t.Errorf("four seasons offer %d different legends, want 12", len(seen))
	}
	if got, want := idsOf(LegendsOf(1)), []string{"sachin-tendulkar", "jacques-kallis", "shane-warne"}; !slices.Equal(got, want) {
		t.Errorf("season 1 offers %v, want %v", got, want)
	}
	for _, n := range []int{0, -1} {
		if got := LegendsOf(n); len(got) != 0 {
			t.Errorf("season %d offers %v", n, idsOf(got))
		}
	}
}

func TestLegendStrength(t *testing.T) {
	top := map[engine.Role]int{}
	for _, c := range All() {
		if c.Rarity == engine.RarityLegend {
			top[c.Role] = max(top[c.Role], engine.Overall(c))
		}
	}
	// Level 1, and the best with any training path at full level.
	want := map[string][2]int{
		"sachin-tendulkar": {86, 92}, "jacques-kallis": {79, 85}, "shane-warne": {87, 92},
		"ab-de-villiers": {86, 92}, "yuvraj-singh": {78, 85}, "muttiah-muralitharan": {88, 93},
		"virender-sehwag": {85, 91}, "andrew-flintoff": {78, 84}, "dale-steyn": {87, 92},
		"kumar-sangakkara": {83, 89}, "kapil-dev": {78, 85}, "glenn-mcgrath": {88, 93},
	}
	for _, c := range Legends() {
		c.Growth = engine.GrowthGap
		base, best := engine.Overall(c), trained(c)
		for _, p := range engine.Paths() {
			if p.Role == c.Role {
				d := c
				d.Path = p.ID
				best = max(best, trained(d))
			}
		}
		if got := [2]int{base, best}; got != want[c.PlayerID] {
			t.Errorf("%s rates %v, want %v", c.Name, got, want[c.PlayerID])
		}
		if base > top[c.Role]+1 {
			t.Errorf("%s rates %d, today's best %s Legend %d", c.Name, base, c.Role, top[c.Role])
		}
		if best > 94 {
			t.Errorf("%s reaches %d, want 94 at most", c.Name, best)
		}
	}
}
