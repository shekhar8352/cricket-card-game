package engine

import "testing"

// flatCard is a level 1 card whose every skill, and so its overall, is v.
func flatCard(id, player string, role Role, bowl BowlType, v int) Card {
	return Card{ID: id, PlayerID: player, Role: role, BowlType: bowl, Rarity: RarityGold, Level: 1, Growth: GrowthGap, Attrs: Attributes{
		Technique: v, Power: v, Timing: v, VsPace: v, VsSpin: v, Temperament: v, Running: v,
		Accuracy: v, Variation: v, WicketTaking: v, Movement: v, DeathBowling: v,
		Keeping: v, Stumping: v, Reflexes: v,
	}}
}

// The web's pickValue has the same table: both sides must agree.
func TestPickValue(t *testing.T) {
	for _, c := range []struct {
		pitch Pitch
		role  Role
		bowl  BowlType
		want  int
	}{
		{PitchGreen, RoleBOWL, BowlPace, 17400}, {PitchGreen, RoleBOWL, BowlSpin, 15160},
		{PitchDusty, RoleBOWL, BowlPace, 15440}, {PitchDusty, RoleBOWL, BowlSpin, 17610},
		{PitchGreen, RoleAR, BowlPace, 16800}, {PitchGreen, RoleAR, BowlSpin, 15520},
		{PitchDusty, RoleAR, BowlPace, 15680}, {PitchDusty, RoleAR, BowlSpin, 16920},
		{PitchBalanced, RoleBOWL, BowlPace, 16000}, {PitchBalanced, RoleBOWL, BowlSpin, 16000},
		{PitchGreen, RoleBAT, BowlPace, 16000}, {PitchDusty, RoleBAT, BowlSpin, 16000},
		{PitchFlat, RoleBAT, BowlPace, 16000}, {PitchDusty, RoleWK, BowlPace, 16000},
	} {
		if got := PickValue(flatCard("c", "c", c.role, c.bowl, 80), c.pitch); got != c.want {
			t.Errorf("%s %s on %s: %d, want %d", c.bowl, c.role, c.pitch, got, c.want)
		}
	}
	pace, spin := flatCard("p", "p", RoleBOWL, BowlPace, 80), flatCard("s", "s", RoleBOWL, BowlSpin, 80)
	if PickValue(pace, PitchFlat) != PickValue(spin, PitchFlat) {
		t.Error("a flat pitch favours one type of bowler")
	}
}

func ids(cs []Card) map[string]bool {
	m := map[string]bool{}
	for _, c := range cs {
		m[c.ID] = true
	}
	return m
}

func TestAutoPick(t *testing.T) {
	cards := []Card{
		flatCard("star-old", "star", RoleBAT, BowlPace, 88), flatCard("star-new", "star", RoleBAT, BowlPace, 90),
		flatCard("b2", "b2", RoleBAT, BowlPace, 80), flatCard("b3", "b3", RoleBAT, BowlPace, 70),
		flatCard("wk", "wk", RoleWK, BowlPace, 75), flatCard("ar", "ar", RoleAR, BowlPace, 75),
		flatCard("top", "top", RoleBOWL, BowlPace, 95),
		flatCard("spin", "spin", RoleBOWL, BowlSpin, 88), flatCard("pace", "pace", RoleBOWL, BowlPace, 84),
	}
	for _, c := range []struct {
		pitch   Pitch
		in, out string
	}{{PitchBalanced, "spin", "pace"}, {PitchGreen, "pace", "spin"}, {PitchDusty, "spin", "pace"}, {PitchFlat, "spin", "pace"}} {
		pick, ok := AutoPick(cards, c.pitch)
		got := ids(pick)
		if !ok || len(pick) != 7 {
			t.Fatalf("%s: picked %d cards, ok %v", c.pitch, len(pick), ok)
		}
		if !got[c.in] || got[c.out] {
			t.Errorf("%s: want %s ahead of %s, got %v", c.pitch, c.in, c.out, got)
		}
		if !got["star-new"] || got["star-old"] || !got["b3"] {
			t.Errorf("%s: want the better copy once, got %v", c.pitch, got)
		}
	}
	if _, ok := AutoPick(append(cards[:3:3], cards[4:]...), PitchBalanced); ok {
		t.Error("two different batters made a team")
	}
}
