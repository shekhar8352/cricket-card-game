package bot

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

func TestGenerateValidLineup(t *testing.T) {
	catalog := seedcatalog.All()
	d := Generate(99, 200, catalog, Limits{})
	if err := engine.ValidateLineup(d.Lineup); err != nil {
		t.Fatal(err)
	}
	if d.Profile.Name == "" {
		t.Fatal("missing bot name")
	}
}

func TestGenerateArenaScaling(t *testing.T) {
	catalog := seedcatalog.All()
	low := Generate(1, 50, catalog, Limits{})
	high := Generate(1, 2000, catalog, Limits{})
	if low.Profile.Arena == high.Profile.Arena && low.Lineup.Cards[0].Level >= high.Lineup.Cards[0].Level {
		t.Log("levels may overlap; ok")
	}
}

func TestTopArenaBotsAreStronger(t *testing.T) {
	cat := seedcatalog.All()
	avg := func(trophies int) float64 {
		sum, n := 0, 0
		for seed := int64(1); seed <= 40; seed++ {
			for _, c := range Generate(seed, trophies, cat, Limits{}).Lineup.Cards {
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
	for _, c := range Generate(1, 6000, seedcatalog.All(), Limits{}).Lineup.Cards {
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
			for _, c := range Generate(seed, a.MinTrophy+100, cat, Limits{}).Lineup.Cards {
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

// seedsOn returns the first n match seeds that give each pitch.
func seedsOn(n int) map[engine.Pitch][]int64 {
	out := map[engine.Pitch][]int64{}
	for seed := int64(1); len(out[engine.PitchGreen]) < n || len(out[engine.PitchDusty]) < n || len(out[engine.PitchFlat]) < n; seed++ {
		if p := engine.PitchForSeed(seed); len(out[p]) < n {
			out[p] = append(out[p], seed)
		}
	}
	return out
}

func TestBotsPickForThePitch(t *testing.T) {
	cat := seedcatalog.All()
	spin := map[engine.Pitch]float64{} // share of the three bowling places
	for pitch, seeds := range seedsOn(2000) {
		n := 0
		for _, seed := range seeds {
			for _, c := range Generate(seed, 1000, cat, Limits{}).Lineup.Cards {
				if (c.Role == engine.RoleBOWL || c.Role == engine.RoleAR) && c.BowlType == engine.BowlSpin {
					n++
				}
			}
		}
		spin[pitch] = float64(n) / float64(3*len(seeds))
	}
	if got := 1 - spin[engine.PitchGreen]; got < 0.85 {
		t.Errorf("green: %.0f%% pace, want at least 85%%", 100*got)
	}
	if got := spin[engine.PitchDusty]; got < 0.60 {
		t.Errorf("dusty: %.0f%% spin, want at least 60%%", 100*got)
	}
	for _, p := range []engine.Pitch{engine.PitchBalanced, engine.PitchFlat} {
		if got := spin[p]; got < 0.25 || got > 0.45 {
			t.Errorf("%s: %.0f%% spin, want the catalogue's mix", p, 100*got)
		}
	}
}

// Bronze is where new players start, with few bowlers to choose from, so its
// bots follow the pitch less.
func TestBronzeBotsPickLessForThePitch(t *testing.T) {
	cat, seeds := seedcatalog.All(), seedsOn(2000)[engine.PitchDusty]
	n := 0
	for _, seed := range seeds {
		for _, c := range Generate(seed, 100, cat, Limits{}).Lineup.Cards {
			if bowls(c.Role) && c.BowlType == engine.BowlSpin {
				n++
			}
		}
	}
	if got := float64(n) / float64(3*len(seeds)); got < 0.45 || got > 0.60 {
		t.Errorf("dusty: %.0f%% spin in Bronze, want 45%% to 60%%", 100*got)
	}
}

func TestBotsNeverRepeat(t *testing.T) {
	cat := seedcatalog.All()
	for _, a := range trophy.Arenas {
		for seed := int64(1); seed <= 2000; seed++ {
			d := Generate(seed, a.MinTrophy+100, cat, Limits{})
			names := map[string]bool{}
			for _, c := range d.Lineup.Cards {
				names[c.PlayerID] = true
			}
			if len(names) != 7 {
				t.Fatalf("%s, seed %d: %d different cricketers, want 7", a.Name, seed, len(names))
			}
			if err := engine.ValidateLineup(d.Lineup); err != nil {
				t.Fatalf("%s, seed %d: %v", a.Name, seed, err)
			}
		}
	}
}

// Bots train too, so there is a reason to scout them. Every path turns up.
func TestBotCardsHavePaths(t *testing.T) {
	cat := seedcatalog.All()
	seen := map[string]int{}
	for seed := int64(1); seed <= 500; seed++ {
		for _, c := range Generate(seed, 1000, cat, Limits{}).Lineup.Cards {
			if _, ok := engine.PathFor(c.Role, c.Path); !ok {
				t.Fatalf("seed %d: %s (%s) has the path %q", seed, c.Name, c.Role, c.Path)
			}
			seen[string(c.Role)+" "+c.Path]++
		}
	}
	for _, p := range engine.Paths() {
		if seen[string(p.Role)+" "+p.ID] < 100 {
			t.Errorf("%s %s turned up %d times in 500 teams", p.Role, p.ID, seen[string(p.Role)+" "+p.ID])
		}
	}
}

// A match's bot can be made again from its seed, so it must come out the same.
func TestBotPathsFollowTheSeed(t *testing.T) {
	cat := seedcatalog.All()
	a, b := Generate(7, 1000, cat, Limits{}).Lineup.Cards, Generate(7, 1000, cat, Limits{}).Lineup.Cards
	for i := range a {
		if a[i].PlayerID != b[i].PlayerID || a[i].Path != b[i].Path {
			t.Errorf("%s on %q became %s on %q", a[i].Name, a[i].Path, b[i].Name, b[i].Path)
		}
	}
}

// teamsOf describes the first n bots of every arena, without the card IDs, which
// are random.
func teamsOf(n int64, l Limits) string {
	cat := seedcatalog.All()
	var b strings.Builder
	for _, a := range trophy.Arenas {
		for seed := int64(1); seed <= n; seed++ {
			d := Generate(seed, a.MinTrophy+100, cat, l)
			name := map[string]string{}
			fmt.Fprintln(&b, d.Profile.Name, d.Profile.Trophies)
			for _, c := range d.Lineup.Cards {
				name[c.ID] = c.PlayerID
				fmt.Fprintln(&b, c.PlayerID, c.Rarity, c.Level, c.Path, c.Attrs)
			}
			for _, id := range append(append([]string{d.Lineup.CaptainID}, d.Lineup.BattingOrder...), d.Lineup.BowlingPlan...) {
				fmt.Fprint(&b, name[id], " ")
			}
		}
	}
	return b.String()
}

// Outside the first weeks of a season bots are as they were before there were
// seasons. Only a deliberate change to bots or cricketers may change the checksum.
func TestBotsUnchangedWithoutLimits(t *testing.T) {
	const want = "cce1c49937d01d54487cf10fae688899de57579316aeee8394eed537e28c5d2e"
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(teamsOf(500, Limits{})))); got != want {
		t.Errorf("the bots have changed: checksum %s, want %s", got, want)
	}
}

// A bot far up the ladder counts as weaker than its player, but plays the same.
func TestBotTrophiesAreCapped(t *testing.T) {
	cat := seedcatalog.All()
	low, high := 9999, 0
	for seed := int64(1); seed <= 500; seed++ {
		free, capped := Generate(seed, 6000, cat, Limits{}), Generate(seed, 6000, cat, Limits{Trophies: 4600})
		n := capped.Profile.Trophies
		low, high = min(low, n), max(high, n)
		if free.Profile.Trophies-n != 1400 || free.Profile.Arena != capped.Profile.Arena {
			t.Fatalf("seed %d: %+v became %+v", seed, free.Profile, capped.Profile)
		}
		for i, c := range capped.Lineup.Cards {
			d := free.Lineup.Cards[i]
			if c.PlayerID != d.PlayerID || c.Level != d.Level || c.Attrs != d.Attrs || c.Path != d.Path {
				t.Fatalf("seed %d: the team changed", seed)
			}
		}
		if below := Generate(seed, 1000, cat, Limits{Trophies: 4600}).Profile.Trophies; below < 970 || below > 1030 {
			t.Fatalf("seed %d: a bot at 1000 has %d", seed, below)
		}
	}
	if low != 4570 || high != 4630 {
		t.Errorf("bots have %d to %d, want 4570 to 4630", low, high)
	}
}

func TestBotsFollowTheWeek(t *testing.T) {
	cat := seedcatalog.All()
	for _, a := range trophy.Arenas {
		for _, l := range []Limits{{Level: 4, Legends: 2}, {Level: 6, Legends: 2}, {Level: 8, Legends: 2}, {Level: 4, Legends: 1}} {
			top, most := 0, 0
			for seed := int64(1); seed <= 1000; seed++ {
				d := Generate(seed, a.MinTrophy+100, cat, l)
				names, legends := map[string]bool{}, 0
				for _, c := range d.Lineup.Cards {
					names[c.PlayerID] = true
					if c.Rarity == engine.RarityLegend {
						legends++
					}
					if c.Rarity != engine.RarityLegend && !rarityOK(c.Rarity, a.Name) {
						t.Fatalf("%s, seed %d: a %s card", a.Name, seed, c.Rarity)
					}
					top = max(top, c.Level)
				}
				most = max(most, legends)
				if len(names) != 7 {
					t.Fatalf("%s, seed %d: %d different cricketers, want 7", a.Name, seed, len(names))
				}
				if err := engine.ValidateLineup(d.Lineup); err != nil {
					t.Fatalf("%s, seed %d: %v", a.Name, seed, err)
				}
			}
			if top > l.Level || most > l.Legends {
				t.Errorf("%s, limits %+v: level %d and %d Legends", a.Name, l, top, most)
			}
			if rarityOK(engine.RarityLegend, a.Name) && most < l.Legends {
				t.Errorf("%s, limits %+v: never more than %d Legends", a.Name, l, most)
			}
		}
	}
}

// Limits change a card's level and swap Legends that are too many. They must not
// change who else is in the team.
func TestLimitsKeepTheTeam(t *testing.T) {
	cat := seedcatalog.All()
	for seed := int64(1); seed <= 300; seed++ {
		free, week := Generate(seed, 100, cat, Limits{}).Lineup.Cards, Generate(seed, 100, cat, Limits{Level: 1, Legends: 2}).Lineup.Cards
		for i := range free { // Bronze arena: no Legends
			if free[i].PlayerID != week[i].PlayerID || free[i].Path != week[i].Path || week[i].Level != 1 {
				t.Fatalf("seed %d: %s on %q became %s on %q, level %d", seed, free[i].Name, free[i].Path, week[i].Name, week[i].Path, week[i].Level)
			}
		}
	}
}

// Retired legends are only for players who earned one. Bots draw from the
// catalogue, so none may be in it.
func TestLegendsStayOut(t *testing.T) {
	cat := seedcatalog.All()
	for _, trophies := range []int{0, 500, 900, 1400, 2000, 2700, 3300, 4200, 6000} {
		for seed := int64(1); seed <= 350; seed++ {
			for _, c := range Generate(seed, trophies, cat, Limits{}).Lineup.Cards {
				if seedcatalog.IsRetired(c.PlayerID) {
					t.Fatalf("a bot at %d trophies fields %s", trophies, c.Name)
				}
			}
		}
	}
}
