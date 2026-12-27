package engine

import "testing"

func TestGrown(t *testing.T) {
	for _, c := range []struct{ v, level, cap, want int }{
		{80, 1, 10, 80}, {80, 5, 10, 83}, {80, 10, 10, 88},
		{91, 10, 10, 94}, {70, 5, 5, 82},
		{70, 9, 5, 82}, // above the limit counts as the limit
		{99, 10, 10, 99}, {80, 0, 10, 80},
	} {
		if got := Grown(c.v, c.level, c.cap); got != c.want {
			t.Errorf("Grown(%d, %d, %d) = %d, want %d", c.v, c.level, c.cap, got, c.want)
		}
	}
}

// Matches save their cards' base skills and level, so a card without a growth
// mark must keep the strength it was played with.
func TestOldCardsKeepOldGrowth(t *testing.T) {
	c := Card{Role: RoleBOWL, Rarity: RarityLegend, Level: 5, Attrs: Attributes{Accuracy: 80}}
	if got := Effective(c).Accuracy; got != 88 {
		t.Errorf("saved match card: accuracy %d, want 88 (old rule)", got)
	}
	c.Growth = GrowthGap
	if got := Effective(c).Accuracy; got != 83 {
		t.Errorf("new card: accuracy %d, want 83", got)
	}
}

// Only the skills that matter for a role grow, under either rule.
func TestGrowthLeavesOtherSkillsAlone(t *testing.T) {
	c := Card{Role: RoleBOWL, Rarity: RarityLegend, Level: 10, Growth: GrowthGap, Attrs: Attributes{Accuracy: 80, Technique: 30}}
	if got := Effective(c).Technique; got != 30 {
		t.Errorf("a bowler's technique grew to %d, want 30", got)
	}
}
