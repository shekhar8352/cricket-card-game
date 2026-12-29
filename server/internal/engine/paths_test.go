package engine

import (
	"encoding/json"
	"slices"
	"testing"
)

// levelSkills are the skills that levels raise for each role.
var levelSkills = map[Role][]string{
	RoleBAT:  {"technique", "power", "timing", "vs_pace", "vs_spin", "temperament", "running"},
	RoleWK:   {"technique", "power", "timing", "temperament", "keeping", "stumping", "reflexes"},
	RoleAR:   {"technique", "power", "accuracy", "variation", "wicket_taking"},
	RoleBOWL: {"accuracy", "variation", "wicket_taking", "movement", "death_bowling"},
}

// skillMap reads skills by their JSON names.
func skillMap(t *testing.T, a Attributes) map[string]int {
	t.Helper()
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]int{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// allSkills is a card with every skill at v.
func allSkills(t *testing.T, role Role, r Rarity, level, v int) Card {
	t.Helper()
	m := skillMap(t, Attributes{})
	for k := range m {
		m[k] = v
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	c := Card{Role: role, Rarity: r, Level: level, Growth: GrowthGap}
	if err := json.Unmarshal(b, &c.Attrs); err != nil {
		t.Fatal(err)
	}
	return c
}

// The numbers were measured so that every path wins about as often as balanced
// growth. Measure again before changing one.
func TestPathTable(t *testing.T) {
	want := []struct {
		role        Role
		id          string
		skills      []string
		main, other int
	}{
		{RoleBAT, "power", []string{"power", "timing"}, 72, 27},
		{RoleBAT, "technician", []string{"technique", "temperament"}, 72, 27},
		{RoleBAT, "pace", []string{"vs_pace"}, 90, 38},
		{RoleBAT, "spin", []string{"vs_spin"}, 90, 38},
		{RoleWK, "power", []string{"power", "timing"}, 72, 27},
		{RoleWK, "technician", []string{"technique", "temperament"}, 72, 27},
		{RoleWK, "gloves", []string{"keeping", "stumping", "reflexes"}, 72, 16},
		{RoleAR, "batting", []string{"technique", "power"}, 72, 26},
		{RoleAR, "bowling", []string{"accuracy", "variation", "wicket_taking"}, 55, 18},
		{RoleBOWL, "wicket", []string{"wicket_taking", "movement"}, 72, 26},
		{RoleBOWL, "control", []string{"accuracy", "variation"}, 48, 24},
		{RoleBOWL, "death", []string{"death_bowling"}, 80, 38},
	}
	got := Paths()
	if len(got) != len(want) {
		t.Fatalf("%d paths, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Role != w.role || g.ID != w.id || !slices.Equal(g.Skills, w.skills) || g.Main != w.main || g.Other != w.other {
			t.Errorf("path %d is %+v, want %+v", i, g, w)
		}
		if g.Name == "" || g.Blurb == "" {
			t.Errorf("%s %s has no name or description", g.Role, g.ID)
		}
		if f, ok := PathFor(w.role, w.id); !ok || f.ID != w.id || f.Role != w.role {
			t.Errorf("PathFor(%s, %s) = %+v, %v", w.role, w.id, f, ok)
		}
	}
}

// Every path raises its main skills by its main share, the role's other skills
// by the other share, and nothing else.
func TestPathSharesReachEverySkill(t *testing.T) {
	for _, p := range Paths() {
		c := allSkills(t, p.Role, RarityLegend, 6, 60)
		c.Path = p.ID
		for k, v := range skillMap(t, Effective(c)) {
			want := 60
			switch {
			case slices.Contains(p.Skills, k):
				want = GrownBy(60, 6, 10, p.Main)
			case slices.Contains(levelSkills[p.Role], k):
				want = GrownBy(60, 6, 10, p.Other)
			}
			if v != want {
				t.Errorf("%s %s: %s is %d, want %d", p.Role, p.ID, k, v, want)
			}
		}
	}
}

func TestNoPathGrowsAsBefore(t *testing.T) {
	for role, skills := range levelSkills {
		for _, r := range []Rarity{RarityBronze, RaritySilver, RarityGold, RarityLegend} {
			for level := 1; level <= LevelCap(r); level++ {
				for k, v := range skillMap(t, Effective(allSkills(t, role, r, level, 71))) {
					want := 71
					if slices.Contains(skills, k) {
						want = Grown(71, level, LevelCap(r))
					}
					if v != want {
						t.Errorf("%s %s level %d: %s is %d, want %d", r, role, level, k, v, want)
					}
				}
			}
		}
	}
}

func TestPathRaisesMainSkills(t *testing.T) {
	c := allSkills(t, RoleBAT, RarityLegend, 10, 79)
	if a := Effective(c); a.VsSpin != 87 || a.Technique != 87 {
		t.Errorf("no path: vs spin %d, technique %d, want 87 and 87", a.VsSpin, a.Technique)
	}
	c.Path = "spin"
	if a := Effective(c); a.VsSpin != 97 || a.Technique != 87 {
		t.Errorf("spin path: vs spin %d, technique %d, want 97 and 87", a.VsSpin, a.Technique)
	}
	c.Level = 1
	if a := Effective(c); a != c.Attrs {
		t.Errorf("a level 1 card grew: %+v", a)
	}
}

func TestUnknownPathIsBalanced(t *testing.T) {
	c := allSkills(t, RoleBOWL, RarityGold, 9, 70)
	want := Effective(c)
	for _, id := range []string{"gloves", "nonsense"} {
		if _, ok := PathFor(RoleBOWL, id); ok {
			t.Errorf("a bowler can take the path %q", id)
		}
		c.Path = id
		if got := Effective(c); got != want {
			t.Errorf("path %q: %+v, want %+v", id, got, want)
		}
	}
}

func TestOldGrowthIgnoresPath(t *testing.T) {
	c := allSkills(t, RoleBOWL, RarityLegend, 8, 70)
	c.Growth = 0
	want := Effective(c)
	c.Path = "death"
	if got := Effective(c); got != want {
		t.Errorf("a card on the old growth used its path: %+v, want %+v", got, want)
	}
}

// Changing what Paths returns must not change the rules.
func TestPathsReturnsACopy(t *testing.T) {
	p := Paths()
	p[0].Main, p[0].Skills[0] = 1, "x"
	if q := Paths()[0]; q.Main == 1 || q.Skills[0] == "x" {
		t.Errorf("the path table was changed from outside: %+v", q)
	}
}

// Matches save their cards, so a card without a path must be saved as before.
func TestPathIsSavedOnlyWhenChosen(t *testing.T) {
	b, _ := json.Marshal(Card{Growth: GrowthGap})
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	if _, ok := m["path"]; ok {
		t.Error("a card without a path saves one")
	}
	b, _ = json.Marshal(Card{Path: "death"})
	var c Card
	if err := json.Unmarshal(b, &c); err != nil || c.Path != "death" {
		t.Errorf("path after saving is %q (%v), want death", c.Path, err)
	}
}
