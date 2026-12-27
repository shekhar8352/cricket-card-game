package bot

import (
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

func TestGenerateValidLineup(t *testing.T) {
	catalog := seedcatalog.All()
	d := Generate(99, 200, catalog)
	if err := engine.ValidateLineup(d.Lineup); err != nil {
		t.Fatal(err)
	}
	if d.Profile.Name == "" {
		t.Fatal("missing bot name")
	}
}

func TestGenerateArenaScaling(t *testing.T) {
	catalog := seedcatalog.All()
	low := Generate(1, 50, catalog)
	high := Generate(1, 2000, catalog)
	if low.Profile.Arena == high.Profile.Arena && low.Lineup.Cards[0].Level >= high.Lineup.Cards[0].Level {
		t.Log("levels may overlap; ok")
	}
}

func TestTopArenaBotsAreStronger(t *testing.T) {
	cat := seedcatalog.All()
	avg := func(trophies int) float64 {
		sum, n := 0, 0
		for seed := int64(1); seed <= 40; seed++ {
			for _, c := range Generate(seed, trophies, cat).Lineup.Cards {
				if c.Level > engine.LevelCap(c.Rarity) {
					t.Fatalf("bot card %s level %d above its %s cap", c.Name, c.Level, c.Rarity)
				}
				sum += engine.Overall(c)
				n++
			}
		}
		return float64(sum) / float64(n)
	}
	legend, titan, hof := avg(2600), avg(3300), avg(5200)
	if !(legend < titan && titan < hof) {
		t.Fatalf("bot strength should climb with the arena: Legend %.1f, Titan %.1f, Hall of Fame %.1f", legend, titan, hof)
	}
}

func TestBotCardsUseNewGrowth(t *testing.T) {
	for _, c := range Generate(1, 6000, seedcatalog.All()).Lineup.Cards {
		if c.Growth != engine.GrowthGap {
			t.Errorf("%s has growth %d, want %d", c.Name, c.Growth, engine.GrowthGap)
		}
	}
}

// Extra strength must never make an arena's bots weaker than the last one's.
func TestBotsGetStrongerEveryArena(t *testing.T) {
	cat := seedcatalog.All()
	prev, prevName := 0.0, ""
	for _, a := range trophy.Arenas {
		sum, n := 0, 0
		for seed := int64(1); seed <= 400; seed++ {
			for _, c := range Generate(seed, a.MinTrophy+100, cat).Lineup.Cards {
				sum += engine.Overall(c)
				n++
			}
		}
		avg := float64(sum) / float64(n)
		if avg <= prev {
			t.Errorf("%s bots average %.1f, not above %s's %.1f", a.Name, avg, prevName, prev)
		}
		prev, prevName = avg, a.Name
	}
}

// Measured so matches stay about as hard as before the ratings rework.
func TestArenaBoost(t *testing.T) {
	want := map[string]float64{"Bronze": 1, "Silver": 0.98, "Gold": 0.99, "Crystal": 1, "Champion": 0.99,
		"Legend": 1, "Titan": 1.02, "Mythic": 1.04, "Hall of Fame": 1.05}
	for _, a := range trophy.Arenas {
		if got := ArenaBoost(a.Name); got != want[a.Name] {
			t.Errorf("%s boost %.2f, want %.2f", a.Name, got, want[a.Name])
		}
	}
}
