package seedcatalog

import (
	"math/rand"
	"sort"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func tier(all []engine.Card, off int, prefix string) engine.Lineup {
	by := map[engine.Role][]engine.Card{}
	for _, c := range all {
		Enrich(&c)
		by[c.Role] = append(by[c.Role], c)
	}
	for _, l := range by {
		sort.Slice(l, func(i, j int) bool { return engine.Overall(l[i]) > engine.Overall(l[j]) })
	}
	pick := func(r engine.Role, n int) []engine.Card {
		o := off * len(by[r]) / 100
		return by[r][o : o+n]
	}
	var cards []engine.Card
	cards = append(cards, pick(engine.RoleBAT, 3)...)
	cards = append(cards, pick(engine.RoleWK, 1)...)
	cards = append(cards, pick(engine.RoleAR, 1)...)
	// one pacer one spinner
	var pace, spin *engine.Card
	o := off * len(by[engine.RoleBOWL]) / 100
	for i := o; i < len(by[engine.RoleBOWL]) && (pace == nil || spin == nil); i++ {
		c := by[engine.RoleBOWL][i]
		if c.BowlType == engine.BowlPace && pace == nil {
			pace = &c
		} else if c.BowlType == engine.BowlSpin && spin == nil {
			spin = &c
		}
	}
	cards = append(cards, *pace, *spin)
	for i := range cards {
		cards[i].ID = prefix + cards[i].ID + string(rune('a'+i))
		cards[i].Level = 1
	}
	return engine.Lineup{UserID: prefix, Cards: cards, BattingOrder: engine.DefaultBattingOrder(cards), BowlingPlan: engine.DefaultBowlingPlan(cards), CaptainID: cards[0].ID}
}

func avg(l engine.Lineup) float64 {
	s := 0
	for _, c := range l.Cards {
		s += engine.Overall(c)
	}
	return float64(s) / 7
}

// Ratings must decide most matches between real teams: the side with the
// better cards should win clearly more often as the gap grows, while upsets
// still happen. Tiers are real catalog players picked by percentile per role.
// The bands are centred on Phase 3's flatter skill curve (SkillCurveScale 17,
// where calls decide more matches). With the 222 cricketers of 2026-12-28 it
// measured 62.1, 71.0 and 83.0%.
func TestRatingGapDecidesMatches(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	all := All()
	top := tier(all, 0, "t")
	for _, c := range []struct {
		pct      int
		min, max float64
	}{{5, 0.52, 0.68}, {15, 0.60, 0.76}, {30, 0.72, 0.88}} {
		low := tier(all, c.pct, "l")
		n, w := 2000, 0
		for i := 0; i < n; i++ {
			h, a := top, low
			if i%2 == 1 {
				h, a = low, top
			}
			r, err := engine.Simulate(int64(90000+i), h, a, engine.TossResult{})
			if err != nil {
				t.Fatal(err)
			}
			if r.Winner != "tie" && (r.Winner == "home") == (i%2 == 0) {
				w++
			}
		}
		rate := float64(w) / float64(n)
		t.Logf("team %.1f vs %.1f (gap %.1f): stronger side wins %.1f%%", avg(top), avg(low), avg(top)-avg(low), rate*100)
		if rate < c.min || rate > c.max {
			t.Errorf("gap %.1f: stronger side won %.1f%%, want %.0f-%.0f%%", avg(top)-avg(low), rate*100, c.min*100, c.max*100)
		}
	}
}

// No card passes 94, whatever path it takes and whatever level it reaches.
func TestNoPathPasses94(t *testing.T) {
	for _, c := range All() {
		c.Growth = engine.GrowthGap
		for _, p := range engine.Paths() {
			if p.Role != c.Role {
				continue
			}
			c.Path = p.ID
			for c.Level = 1; c.Level <= engine.LevelCap(c.Rarity); c.Level++ {
				if o := engine.Overall(c); o > 94 {
					t.Errorf("%s on the %s path rates %d at level %d, want at most 94", c.Name, p.Name, o, c.Level)
				}
			}
		}
	}
}

// A path must be a real choice: none may be plainly better or worse than even
// growth. Two copies of the same fully trained team play each other, one with
// the path, so only the path differs. The goal is 48 to 52%; the bands here are
// wider because the sample is small enough for every test run.
func TestPathsAreEven(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	byRole := map[engine.Role][]engine.Card{}
	for _, c := range All() {
		if c.Rarity == engine.RarityBronze {
			continue
		}
		Enrich(&c)
		c.Growth, c.Level = engine.GrowthGap, engine.LevelCap(c.Rarity)
		byRole[c.Role] = append(byRole[c.Role], c)
	}
	team := func(rng *rand.Rand) []engine.Card {
		var cards []engine.Card
		used := map[string]bool{}
		for _, r := range []engine.Role{engine.RoleBAT, engine.RoleBAT, engine.RoleBAT, engine.RoleWK, engine.RoleAR, engine.RoleBOWL, engine.RoleBOWL} {
			c := byRole[r][rng.Intn(len(byRole[r]))]
			for used[c.PlayerID] {
				c = byRole[r][rng.Intn(len(byRole[r]))]
			}
			used[c.PlayerID] = true
			cards = append(cards, c)
		}
		return cards
	}
	lineup := func(cards []engine.Card, user string, p engine.PathDef) engine.Lineup {
		cs := append([]engine.Card(nil), cards...)
		for i := range cs {
			cs[i].ID = user + cs[i].PlayerID
			if cs[i].Role == p.Role {
				cs[i].Path = p.ID
			}
		}
		l := engine.Lineup{UserID: user, Cards: cs, BattingOrder: engine.DefaultBattingOrder(cs), BowlingPlan: engine.DefaultBowlingPlan(cs)}
		l.CaptainID = engine.CaptainOf(l).ID
		return l
	}
	for _, p := range engine.Paths() {
		t.Run(string(p.Role)+" "+p.ID, func(t *testing.T) {
			t.Parallel()
			const n = 4000
			won := 0.0
			for i := 0; i < n; i++ {
				// Each team and pitch is played twice, with the sides swapped.
				cards := team(rand.New(rand.NewSource(int64(i / 2))))
				h, a, side := lineup(cards, "p", p), lineup(cards, "e", engine.PathDef{}), "home"
				if i%2 == 1 {
					h, a, side = a, h, "away"
				}
				r, err := engine.Simulate(int64(500000+i/2), h, a, engine.TossResult{})
				if err != nil {
					t.Fatal(err)
				}
				switch r.Winner {
				case side:
					won++
				case "tie":
					won += 0.5
				}
			}
			rate := 100 * won / n
			t.Logf("wins %.1f%% against even growth", rate)
			if rate < 47 || rate > 53 {
				t.Errorf("the %s path wins %.1f%% against even growth, want 47 to 53%%", p.Name, rate)
			}
		})
	}
}
