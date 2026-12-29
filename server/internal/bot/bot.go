package bot

import (
	"fmt"
	"math/rand"
	"sort"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

type Profile struct {
	Name     string `json:"name"`
	Trophies int    `json:"trophies"`
	Arena    string `json:"arena"`
}

type Deck struct {
	Profile Profile
	Lineup  engine.Lineup
}

// pitchRedraws is how often a bot draws again when the pitch is against a
// bowler's type. It doesn't always find one that suits, so bots still vary.
// Bronze bots draw again once: new players have few bowlers to choose from.
func pitchRedraws(arena string) int {
	if arena == "Bronze" {
		return 1
	}
	return 3
}

func bowls(r engine.Role) bool { return r == engine.RoleBOWL || r == engine.RoleAR }

// Limits keep bots near what players can have during a season. Zero means no
// limit.
type Limits struct {
	Level   int // the highest level of any card
	Legends int // the most Legends in a team
	// Trophies is the most a bot counts as having, give or take the usual 30. Its
	// team still follows the player's total.
	Trophies int
}

// Generate makes a bot and its team for the match with this seed.
func Generate(seed int64, userTrophies int, catalog []engine.Card, limits Limits) Deck {
	rng := rand.New(rand.NewSource(seed))
	arena := trophy.ArenaFor(userTrophies)
	offset := userTrophies
	if limits.Trophies > 0 {
		offset = min(offset, limits.Trophies)
	}
	offset += rng.Intn(61) - 30
	if offset < 0 {
		offset = 0
	}
	p := Profile{
		Name:     botName(rng),
		Trophies: offset,
		Arena:    arena.Name,
	}

	pitch := engine.PitchForSeed(seed)
	byRole := map[engine.Role][]engine.Card{}
	for _, c := range catalog {
		if rarityOK(c.Rarity, arena.Name) {
			byRole[c.Role] = append(byRole[c.Role], c)
		}
	}
	need := []engine.Role{engine.RoleBAT, engine.RoleBAT, engine.RoleBAT, engine.RoleWK, engine.RoleAR, engine.RoleBOWL, engine.RoleBOWL}
	var picked []engine.Card
	used := map[string]bool{}
	legends := 0
	for _, role := range need {
		pool := byRole[role]
		if len(pool) == 0 {
			for _, c := range catalog {
				if c.Role == role && !used[c.PlayerID] {
					pool = append(pool, c)
				}
			}
		}
		if len(pool) == 0 {
			continue
		}
		c := pool[rng.Intn(len(pool))]
		for used[c.PlayerID] && len(pool) > 1 {
			c = pool[rng.Intn(len(pool))]
		}
		// Bots pick bowlers for the pitch, as players can. The redraw ignores
		// ratings, so it changes the kind of bowler, not how good they are.
		for i := 0; i < pitchRedraws(arena.Name) && bowls(role) && engine.WrongBowling(pitch, c.BowlType); i++ {
			if d := pool[rng.Intn(len(pool))]; !used[d.PlayerID] {
				c = d
			}
		}
		if c.Rarity == engine.RarityLegend && limits.Legends > 0 && legends == limits.Legends {
			var others []engine.Card
			for _, d := range pool {
				if d.Rarity != engine.RarityLegend && !used[d.PlayerID] {
					others = append(others, d)
				}
			}
			if len(others) > 0 {
				c = others[rng.Intn(len(others))]
			}
		}
		if c.Rarity == engine.RarityLegend {
			legends++
		}
		used[c.PlayerID] = true
		c.ID = uuid.NewString()
		c.Growth = engine.GrowthGap
		c.Level = min(levelForArena(arena.Name, rng), engine.LevelCap(c.Rarity)) // same caps as players' cards
		if limits.Level > 0 {
			c.Level = min(c.Level, limits.Level)
		}
		// ±5% strength jitter, on top of the arena's strength boost.
		jitter := ArenaBoost(arena.Name) + (rng.Float64()*0.10 - 0.05)
		c.Attrs = scaleAttrs(c.Attrs, jitter)
		picked = append(picked, c)
	}
	givePaths(seed, picked)

	lu := engine.Lineup{
		UserID:       "bot",
		Cards:        picked,
		BattingOrder: engine.DefaultBattingOrder(picked),
		BowlingPlan:  bowlingPlan(picked, rng),
		TossPref:     "", // the captain calls it
	}
	// Captain: one of the three best captains in the side, drawn last so the
	// cards a seed produces don't change.
	lu.CaptainID = pickBotCaptain(rng, picked)
	return Deck{Profile: p, Lineup: lu}
}

// givePaths puts each card on a random training path of its role. It draws from
// its own source, so the players and levels a seed gives don't depend on paths.
func givePaths(seed int64, cards []engine.Card) {
	rng := rand.New(rand.NewSource(seed ^ 0x70617468)) // "path"
	all := engine.Paths()
	for i := range cards {
		var ids []string
		for _, p := range all {
			if p.Role == cards[i].Role {
				ids = append(ids, p.ID)
			}
		}
		if len(ids) > 0 {
			cards[i].Path = ids[rng.Intn(len(ids))]
		}
	}
}

func bowlingPlan(cards []engine.Card, rng *rand.Rand) []string {
	var bowls []engine.Card
	var ar *engine.Card
	var wk *engine.Card
	for i := range cards {
		c := cards[i]
		switch c.Role {
		case engine.RoleBOWL:
			bowls = append(bowls, c)
		case engine.RoleAR:
			cc := c
			ar = &cc
		case engine.RoleWK:
			cc := c
			wk = &cc
		}
	}
	if len(bowls) < 2 || ar == nil {
		return engine.DefaultBowlingPlan(cards)
	}
	sort.Slice(bowls, func(i, j int) bool {
		return engine.BowlerSkill(bowls[i]) > engine.BowlerSkill(bowls[j])
	})
	death := bowls[0]
	other := bowls[1]
	if engine.Effective(bowls[1]).DeathBowling > engine.Effective(bowls[0]).DeathBowling || engine.HasTrait(bowls[1], "Death Specialist") {
		death, other = bowls[1], bowls[0]
	}
	// prefer spin in middle if keeper can stump
	spinMiddle := wk != nil && engine.Effective(*wk).Stumping >= 78 &&
		(other.BowlType == engine.BowlSpin || death.BowlType == engine.BowlSpin)
	if spinMiddle && other.BowlType == engine.BowlSpin {
		return []string{death.ID, other.ID, death.ID, ar.ID, other.ID}
	}
	if rng.Intn(2) == 0 {
		return []string{death.ID, other.ID, death.ID, ar.ID, other.ID}
	}
	return []string{other.ID, death.ID, other.ID, ar.ID, death.ID}
}

// ArenaBoost scales bot attributes by arena. The values are measured: they keep
// each arena about as hard as it was before the 2026-12 ratings rework. Above
// Legend, card levels are at their caps, so the boost is what makes bots harder.
func ArenaBoost(arena string) float64 {
	switch arena {
	case "Silver":
		return 0.98
	case "Gold", "Champion":
		return 0.99
	case "Titan":
		return 1.02
	case "Mythic":
		return 1.04
	case "Hall of Fame":
		return 1.05
	}
	return 1
}

// Boost scales a cricketer's skills to a bot's arena, without the random jitter.
func Boost(a engine.Attributes, arena string) engine.Attributes {
	return scaleAttrs(a, ArenaBoost(arena))
}

func rarityOK(r engine.Rarity, arena string) bool {
	switch arena {
	case "Titan", "Mythic", "Hall of Fame":
		return r == engine.RarityGold || r == engine.RarityLegend
	case "Bronze":
		return r == engine.RarityBronze || r == engine.RaritySilver
	case "Silver":
		return r != engine.RarityLegend
	case "Gold":
		return true
	default:
		return r == engine.RaritySilver || r == engine.RarityGold || r == engine.RarityLegend
	}
}

func levelForArena(arena string, rng *rand.Rand) int {
	switch arena {
	case "Bronze":
		return 1 + rng.Intn(2)
	case "Silver":
		return 2 + rng.Intn(3)
	case "Gold":
		return 3 + rng.Intn(3)
	case "Crystal":
		return 4 + rng.Intn(4)
	case "Champion":
		return 5 + rng.Intn(4)
	case "Legend":
		return 6 + rng.Intn(5)
	case "Titan":
		return 7 + rng.Intn(5)
	default: // Mythic, Hall of Fame
		return 8 + rng.Intn(5)
	}
}

func scaleAttrs(a engine.Attributes, j float64) engine.Attributes {
	scale := func(v int) int {
		n := int(float64(v) * j)
		if n < 1 {
			return 1
		}
		if n > 99 {
			return 99
		}
		return n
	}
	a.Technique = scale(a.Technique)
	a.Power = scale(a.Power)
	a.Timing = scale(a.Timing)
	a.Accuracy = scale(a.Accuracy)
	a.Variation = scale(a.Variation)
	a.WicketTaking = scale(a.WicketTaking)
	return a
}

func botName(rng *rand.Rand) string {
	first := []string{"Ravi", "Alex", "Sam", "Imran", "Chris", "Dev", "Kai", "Omar", "Ben", "Arjun"}
	last := []string{"Sevens", "Strikers", "Knights", "Stars", "Wolves", "Titans", "Riders", "Kings"}
	return fmt.Sprintf("%s %s", first[rng.Intn(len(first))], last[rng.Intn(len(last))])
}

func pickBotCaptain(rng *rand.Rand, cards []engine.Card) string {
	cs := append([]engine.Card(nil), cards...)
	sort.Slice(cs, func(i, j int) bool { return engine.CaptainScore(cs[i]) > engine.CaptainScore(cs[j]) })
	n := 3
	if len(cs) < n {
		n = len(cs)
	}
	if n == 0 {
		return ""
	}
	return cs[rng.Intn(n)].ID
}
