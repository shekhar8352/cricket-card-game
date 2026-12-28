package match

import (
	"reflect"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// ratedCard is a level 1 card whose every skill, and so its overall, is v.
func ratedCard(id, player string, role engine.Role, v int) engine.Card {
	return engine.Card{ID: id, PlayerID: player, Name: "Mr " + player, Role: role, BowlType: engine.BowlPace,
		Rarity: engine.RarityGold, Level: 1, Growth: engine.GrowthGap, Attrs: engine.Attributes{
			Technique: v, Power: v, Timing: v, VsPace: v, VsSpin: v, Temperament: v, Running: v,
			Accuracy: v, Variation: v, WicketTaking: v, Movement: v, DeathBowling: v,
			Keeping: v, Stumping: v, Reflexes: v,
		}}
}

// ownedForRepair is a legal seven (b1 b2 b3 wk ar p1 p2) and spare cards.
func ownedForRepair() []engine.Card {
	return []engine.Card{
		ratedCard("b1", "B1", engine.RoleBAT, 80), ratedCard("b2", "B2", engine.RoleBAT, 75), ratedCard("b3", "B3", engine.RoleBAT, 70),
		ratedCard("wk", "WK", engine.RoleWK, 75), ratedCard("ar", "AR", engine.RoleAR, 75),
		ratedCard("p1", "P1", engine.RoleBOWL, 80), ratedCard("p2", "P2", engine.RoleBOWL, 75),
		// spares
		ratedCard("b1-better", "B1", engine.RoleBAT, 85), ratedCard("b1-equal", "B1", engine.RoleBAT, 80),
		ratedCard("b4", "B4", engine.RoleBAT, 60), ratedCard("b5", "B5", engine.RoleBAT, 65),
		ratedCard("wk2", "WK2", engine.RoleWK, 60), ratedCard("ar2", "AR2", engine.RoleAR, 60),
		ratedCard("p1-better", "P1", engine.RoleBOWL, 90), ratedCard("p3", "P3", engine.RoleBOWL, 60),
	}
}

func savedSeven() LineupReq {
	return LineupReq{
		CardIDs:      []string{"b1", "b2", "b3", "wk", "ar", "p1", "p2"},
		BattingOrder: []string{"b2", "b1", "ar", "wk", "b3", "p2", "p1"},
		BowlingPlan:  []string{"p1", "p2", "ar", "p1", "p2"},
		CaptainID:    "b1", BatPlan: "captain", BowlPlan: "captain",
	}
}

// with swaps card ids throughout a saved team.
func (r LineupReq) with(from, to string) LineupReq {
	swap := func(ids []string) []string {
		out := append([]string(nil), ids...)
		for i := range out {
			if out[i] == from {
				out[i] = to
			}
		}
		return out
	}
	r.CardIDs, r.BattingOrder, r.BowlingPlan = swap(r.CardIDs), swap(r.BattingOrder), swap(r.BowlingPlan)
	if r.CaptainID == from {
		r.CaptainID = to
	}
	return r
}

func TestSavedTeamRepair(t *testing.T) {
	seven := savedSeven()
	captain := func(r LineupReq, id string) LineupReq { r.CaptainID = id; return r }
	for _, c := range []struct {
		name  string
		saved LineupReq
		want  LineupReq
		swaps []Swap
	}{
		{"the better copy stays, and the gap goes to the best unused batter in the same places",
			seven.with("b2", "b1-better"), captain(seven.with("b2", "b1-better").with("b1", "b2"), "b1-better"), []Swap{{"b1", "b2"}}},
		{"of equal copies the first stays",
			seven.with("b2", "b1-equal"), seven, []Swap{{"b1-equal", "b2"}}},
		{"another captain keeps the armband",
			captain(seven.with("b3", "b1-better"), "wk"), captain(seven.with("b3", "b1-better").with("b1", "b3"), "wk"), []Swap{{"b1", "b3"}}},
		{"a repeated bowler keeps a legal bowling order",
			seven.with("p2", "p1-better"), seven.with("p2", "p1-better").with("p1", "p2"), []Swap{{"p1", "p2"}}},
		{"three copies leave two gaps",
			seven.with("b2", "b1-better").with("b3", "b1-equal"),
			captain(seven.with("b2", "b1-better").with("b1", "b2"), "b1-better"), []Swap{{"b1", "b2"}, {"b1-equal", "b3"}}},
		{"a missing bowler, passing over a better copy of one already in",
			seven.with("p2", "gone"), seven, []Swap{{"", "p2"}}},
		{"a missing all-rounder", seven.with("ar", "gone"), seven, []Swap{{"", "ar"}}},
		{"a missing keeper", seven.with("wk", "gone"), seven, []Swap{{"", "wk"}}},
		{"a missing batter and a missing keeper", seven.with("wk", "gone").with("b3", "gone2"), seven, []Swap{{"", "b3"}, {"", "wk"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := c.saved.with("", "")
			got, swaps, ok := repairTeam(c.saved, ownedForRepair())
			if !ok {
				t.Fatal("not repaired")
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("team %+v\nwant %+v", got, c.want)
			}
			if !reflect.DeepEqual(swaps, c.swaps) {
				t.Errorf("swaps %+v, want %+v", swaps, c.swaps)
			}
			if !reflect.DeepEqual(c.saved, before) {
				t.Error("the saved team was changed in place")
			}
			checkLegal(t, got, ownedForRepair())
		})
	}
}

// checkLegal checks that a team can be locked: every card owned, the engine's
// rules met and seven different cricketers.
func checkLegal(t *testing.T, r LineupReq, owned []engine.Card) {
	t.Helper()
	var cs []engine.Card
	names := map[string]bool{}
	for _, id := range r.CardIDs {
		c := engine.CardByID(owned, id)
		if c == nil {
			t.Fatalf("card %s isn't owned", id)
		}
		cs = append(cs, *c)
		names[c.PlayerID] = true
	}
	if err := engine.ValidateLineup(engine.Lineup{Cards: cs, BattingOrder: r.BattingOrder, BowlingPlan: r.BowlingPlan, CaptainID: r.CaptainID}); err != nil {
		t.Errorf("illegal team: %v", err)
	}
	if len(names) != 7 {
		t.Errorf("%d different cricketers, want 7", len(names))
	}
}

func TestSavedTeamMissingCaptain(t *testing.T) {
	got, swaps, ok := repairTeam(savedSeven().with("b1", "gone"), ownedForRepair())
	if !ok || !reflect.DeepEqual(swaps, []Swap{{"", "b1-better"}}) {
		t.Fatalf("ok %v, swaps %+v", ok, swaps)
	}
	var cs []engine.Card
	for _, id := range got.CardIDs {
		cs = append(cs, *engine.CardByID(ownedForRepair(), id))
	}
	if want := engine.CaptainOf(engine.Lineup{Cards: cs}).ID; got.CaptainID != want {
		t.Errorf("captain %s, want the best captain %s", got.CaptainID, want)
	}
}

func TestSavedTeamUntouched(t *testing.T) {
	got, swaps, ok := repairTeam(savedSeven(), ownedForRepair())
	if !ok || len(swaps) != 0 || !reflect.DeepEqual(got, savedSeven()) {
		t.Errorf("a legal team came back as %+v with swaps %+v, ok %v", got, swaps, ok)
	}
}

func TestSavedTeamBeyondRepair(t *testing.T) {
	owned := ownedForRepair()[:9] // no spare batter but copies of B1
	if _, _, ok := repairTeam(savedSeven().with("b2", "b1-better"), append(owned[:1:1], owned[2:]...)); ok {
		t.Error("repaired without a third different batter")
	}
	if _, _, ok := repairTeam(LineupReq{}, ownedForRepair()); ok {
		t.Error("repaired a team that was never saved")
	}
}

func TestOneOfEach(t *testing.T) {
	seven := ownedForRepair()[:7]
	if err := oneOfEach(seven); err != nil {
		t.Errorf("seven different cricketers: %v", err)
	}
	seven[1] = ratedCard("b1-better", "B1", engine.RoleBAT, 85)
	err := oneOfEach(seven)
	if want := "Mr B1 is in your team twice. Pick each cricketer once."; err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestKeepsATeam(t *testing.T) {
	owned := append(ownedForRepair()[:7], ratedCard("b1-copy", "B1", engine.RoleBAT, 60), ratedCard("p3", "P3", engine.RoleBOWL, 60))
	for _, c := range []struct {
		what string
		gone []string
		ok   bool
	}{
		{"nothing", nil, true},
		{"a second copy", []string{"b1-copy"}, true},
		{"the better copy", []string{"b1"}, true},
		{"a spare bowler", []string{"p1"}, true},
		{"both copies", []string{"b1", "b1-copy"}, false},
		{"the third different batter", []string{"b3"}, false},
		{"the only keeper", []string{"wk"}, false},
		{"two of three bowlers", []string{"p1", "p3"}, false},
	} {
		gone := map[string]bool{}
		for _, id := range c.gone {
			gone[id] = true
		}
		if err := keepsATeam(owned, gone); (err == nil) != c.ok {
			t.Errorf("using up %s: %v", c.what, err)
		}
	}
	// Already short of a keeper: other cards can still be used, but no more batters.
	short := append(append([]engine.Card{}, owned[:3]...), owned[4:]...)
	if err := keepsATeam(short, map[string]bool{"p3": true}); err != nil {
		t.Errorf("short of a keeper, using a spare bowler: %v", err)
	}
	if keepsATeam(short, map[string]bool{"b3": true}) == nil {
		t.Error("short of a keeper, the third batter could be used up")
	}
}
