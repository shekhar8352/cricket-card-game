package cards

import (
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func TestPerformanceXP(t *testing.T) {
	cases := map[float64]int{3.0: 2, 5.0: 2, 6.0: 5, 7.0: 8, 8.5: 13, 10.0: 17}
	for rating, want := range cases {
		if got := PerformanceXP(rating); got != want {
			t.Errorf("PerformanceXP(%.1f) = %d, want %d", rating, got, want)
		}
	}
}

func TestApplyXP(t *testing.T) {
	// Level 1 needs 80, level 2 needs 160: 250 XP -> level 3 with 10 over.
	if l, x, w := ApplyXP(1, 0, engine.RarityGold, 250, 10); l != 3 || x != 10 || w != 0 {
		t.Errorf("got level %d xp %d wasted %d", l, x, w)
	}
	// Bronze caps at 5: anything beyond is reported as wasted, not kept.
	if l, x, w := ApplyXP(4, 300, engine.RarityBronze, 100, 10); l != 5 || x != 0 || w != 80 {
		t.Errorf("cap: got level %d xp %d wasted %d, want 5/0/80", l, x, w)
	}
	if l, x, w := ApplyXP(5, 0, engine.RarityBronze, 40, 10); l != 5 || x != 0 || w != 40 {
		t.Errorf("at cap: got level %d xp %d wasted %d", l, x, w)
	}
}

// A season holds levels down in its first weeks. XP beyond the week's limit
// stays on the card and counts later; only XP the card can never use is wasted.
func TestXPPastTheWeekIsSaved(t *testing.T) {
	for _, c := range []struct {
		name            string
		level, xp       int
		rarity          engine.Rarity
		gain, limit     int
		l, saved, waste int
	}{
		{"held at 4", 3, 0, engine.RarityGold, 1000, 4, 4, 760, 0},
		{"the next week, with nothing gained", 4, 760, engine.RarityGold, 0, 6, 6, 40, 0},
		{"more than it can ever use", 1, 0, engine.RarityBronze, 900, 4, 4, 320, 100},
		{"already full", 4, 320, engine.RarityBronze, 50, 4, 4, 320, 50},
		{"its own maximum is lower than the limit", 4, 320, engine.RarityBronze, 0, 8, 5, 0, 0},
		{"above the limit already", 7, 100, engine.RarityGold, 50, 4, 7, 150, 0},
	} {
		if l, x, w := ApplyXP(c.level, c.xp, c.rarity, c.gain, c.limit); l != c.l || x != c.saved || w != c.waste {
			t.Errorf("%s: level %d, %d XP, %d wasted, want %d, %d, %d", c.name, l, x, w, c.l, c.saved, c.waste)
		}
	}
}

// Taking XP in under a limit and lifting it later ends where no limit would.
func TestLimitOnlyDelays(t *testing.T) {
	for _, r := range []engine.Rarity{engine.RarityBronze, engine.RaritySilver, engine.RarityGold, engine.RarityLegend} {
		for gain := 0; gain <= 4000; gain += 37 {
			l, x, w := ApplyXP(1, 0, r, gain, 10)
			hl, hx, hw := ApplyXP(1, 0, r, gain, 4)
			for _, limit := range []int{6, 8, 10} {
				var more int
				hl, hx, more = ApplyXP(hl, hx, r, 0, limit)
				hw += more
			}
			if hl != l || hx != x || hw != w {
				t.Fatalf("%s with %d XP: level %d, %d XP, %d wasted week by week, but %d, %d, %d at once", r, gain, hl, hx, hw, l, x, w)
			}
		}
	}
}

// Losing must never pay more XP than winning, or losing on purpose pays off:
// the worst possible win against the best possible loss, seven cards each.
func TestWinAlwaysBeatsLoss(t *testing.T) {
	win, loss := WinTrainingXP+7*PerformanceXP(3.0), 7*(PerformanceXP(10.0)+LossXP())
	if win <= loss {
		t.Errorf("the worst win pays %d XP, the best loss %d", win, loss)
	}
}

func TestXPToCap(t *testing.T) {
	for _, c := range []struct {
		level, xp int
		rarity    engine.Rarity
		want      int
	}{
		{1, 0, engine.RarityGold, 2880}, {1, 0, engine.RarityLegend, 3600},
		{4, 300, engine.RarityBronze, 20}, {5, 0, engine.RarityBronze, 0},
	} {
		got := XPToCap(c.level, c.xp, c.rarity)
		if got != c.want {
			t.Errorf("XPToCap(%d, %d, %s) = %d, want %d", c.level, c.xp, c.rarity, got, c.want)
		}
		// Exactly that much XP fills the card and wastes nothing.
		if l, _, wasted := ApplyXP(c.level, c.xp, c.rarity, got, 10); l != engine.LevelCap(c.rarity) || wasted != 0 {
			t.Errorf("%s level %d + %d XP: level %d with %d wasted", c.rarity, c.level, got, l, wasted)
		}
	}
}
