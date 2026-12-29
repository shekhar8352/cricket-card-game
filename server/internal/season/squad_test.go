package season

import (
	"fmt"
	"maps"
	"math/bits"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

const (
	bat  = engine.RoleBAT
	wk   = engine.RoleWK
	ar   = engine.RoleAR
	bowl = engine.RoleBOWL

	legend = engine.RarityLegend
	gold   = engine.RarityGold
	silver = engine.RaritySilver
	bronze = engine.RarityBronze
)

// card is a level 1 card whose every skill, and so its rating, is v.
func card(player string, role engine.Role, r engine.Rarity, v int) engine.Card {
	return engine.Card{ID: "id-" + player, PlayerID: player, Name: player, Role: role, Rarity: r, Level: 1, Growth: engine.GrowthGap,
		Attrs: engine.Attributes{
			Technique: v, Power: v, Timing: v, VsPace: v, VsSpin: v, Temperament: v, Running: v,
			Accuracy: v, Variation: v, WicketTaking: v, Movement: v, DeathBowling: v,
			Keeping: v, Stumping: v, Reflexes: v,
		}}
}

func trained(c engine.Card, level int) engine.Card {
	c.Level = level
	return c
}

// fullRoles are the roles of a full 14.
var fullRoles = []engine.Role{bat, bat, bat, bat, bat, wk, wk, ar, ar, ar, bowl, bowl, bowl, bowl}

// squad is 14 cards in those roles with these rarities, best first.
func squad(legends, golds, silvers int) []engine.Card {
	var out []engine.Card
	for i, role := range fullRoles {
		r := bronze
		switch {
		case i < legends:
			r = legend
		case i < legends+golds:
			r = gold
		case i < legends+golds+silvers:
			r = silver
		}
		out = append(out, card(fmt.Sprintf("p%02d", i), role, r, 80-i))
	}
	return out
}

func idsOf(cs []engine.Card) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.ID
	}
	return out
}

func pickCards(cs []engine.Card, ids []string) []engine.Card {
	var out []engine.Card
	for _, id := range ids {
		if c := engine.CardByID(cs, id); c != nil {
			out = append(out, *c)
		}
	}
	return out
}

func TestCheckPlaces(t *testing.T) {
	good := squad(2, 6, 4)
	if err := Check(good, idsOf(good)); err != nil {
		t.Errorf("2 Legend, 6 Gold, 4 Silver, 2 Bronze: %v", err)
	}
	twice := squad(2, 6, 4)
	twice[1].PlayerID, twice[1].Name = twice[0].PlayerID, twice[0].Name
	sixBats := append(squad(2, 6, 4)[:13], card("extra", bat, bronze, 60))
	noKeeper := slices.DeleteFunc(squad(0, 0, 0), func(c engine.Card) bool { return c.Role == wk })
	for _, x := range []struct {
		name  string
		cards []engine.Card
		want  string
	}{
		{"a third Legend", squad(3, 5, 4), "at most 2 Legend cards"},
		{"a ninth above Silver", squad(2, 7, 3), "at most 8 Legend and Gold cards"},
		{"a thirteenth above Bronze", squad(2, 6, 5), "at most 12 Legend, Gold and Silver cards"},
		{"a sixth batter", sixBats, "at most 5 batters"},
		{"one cricketer twice", twice, "p00 is in your 14 twice"},
		{"no keeper", noKeeper, "at least 1 keeper"},
	} {
		err := Check(x.cards, idsOf(x.cards))
		if err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s: %v, want %q", x.name, err, x.want)
		}
	}
	if Check(good, append(idsOf(good)[:13], "someone-else")) == nil {
		t.Error("a card the player doesn't own was accepted")
	}
	if ids := idsOf(good); Check(good, append(ids[:13:13], ids[0])) == nil {
		t.Error("the same card listed twice was accepted")
	}
}

// The two lists of roles are read side by side.
func TestRolesAreInTheSameOrder(t *testing.T) {
	total := 0
	for i, p := range RolePlaces {
		if p.Role != engine.TeamShape[i].Role {
			t.Errorf("place %d is a %s here and a %s in a team", i, p.Role, engine.TeamShape[i].Role)
		}
		total += p.Count
	}
	if total != Size || RarityPlaces[len(RarityPlaces)-1].Total != Size {
		t.Errorf("the roles have %d places, want %d", total, Size)
	}
}

func TestLowerRarityFillsHigherPlace(t *testing.T) {
	all := squad(0, 0, 0)
	if err := Check(all, idsOf(all)); err != nil {
		t.Errorf("14 Bronze cards: %v", err)
	}
}

func TestRoomForACard(t *testing.T) {
	owned := squad(2, 6, 4)
	owned[4].Name = "Rohit Sharma"
	chosen := idsOf(slices.Delete(slices.Clone(owned), 4, 5))
	if err := Check(owned, chosen); err == nil || err.Error() != "You still have room for Rohit Sharma" {
		t.Errorf("13 chosen and one that fits: %v", err)
	}

	// A second copy of a chosen cricketer has no place to go to.
	copied := owned[0]
	copied.ID = "id-copy"
	owned[4] = copied
	if err := Check(owned, chosen); err != nil {
		t.Errorf("13 chosen and a second copy: %v", err)
	}

	// Nor has a Gold card once the Legend and Gold places are full.
	owned[4] = card("another", bat, gold, 90)
	if err := Check(owned, chosen); err == nil {
		t.Error("7 Legend and Gold cards chosen, but an eighth was not asked for")
	}
	owned = append(squad(2, 6, 3)[:13], card("spare", bowl, gold, 90))
	if err := Check(owned, idsOf(owned[:13])); err != nil {
		t.Errorf("a ninth Legend or Gold card can't fit: %v", err)
	}
}

func TestStarterPackKeepsAll(t *testing.T) {
	var owned []engine.Card
	for i, r := range []engine.Role{bat, bat, bat, wk, ar, bowl, bowl, bat, bowl, ar} {
		owned = append(owned, card(fmt.Sprintf("s%d", i), r, []engine.Rarity{bronze, silver}[i%2], 60+i))
	}
	if err := Check(owned, idsOf(owned)); err != nil {
		t.Errorf("all 10 starter cards: %v", err)
	}
	if Check(owned, idsOf(owned[:9])) == nil {
		t.Error("9 of 10 starter cards were accepted")
	}
	chosen, _, ok := AutoPick(owned, nil)
	if !ok || len(chosen) != 10 {
		t.Errorf("auto-pick keeps %d of 10 (%v)", len(chosen), ok)
	}
}

func TestKept(t *testing.T) {
	s := squad(2, 6, 4) // 0-4 batters, 5-6 keepers, 7-9 all-rounders, 10-13 bowlers
	id := func(i int) string { return s[i].ID }
	for _, x := range []struct {
		name   string
		kept   []string
		barred map[string]bool
		want   string // "" passes
	}{
		{"a batter and a bowler", []string{id(0), id(10)}, nil, ""},
		{"a keeper and an all-rounder", []string{id(7), id(5)}, nil, ""},
		{"none", nil, nil, ""},
		{"one", []string{id(3)}, nil, ""},
		{"barred, but not chosen to stay", []string{id(3)}, map[string]bool{id(0): true}, ""},
		{"two batters", []string{id(0), id(1)}, nil, "one batter or keeper"},
		{"a batter and a keeper", []string{id(0), id(5)}, nil, "one batter or keeper"},
		{"two bowlers", []string{id(10), id(7)}, nil, "one bowler or all-rounder"},
		{"kept last season", []string{id(0), id(10)}, map[string]bool{id(10): true}, "p10 stayed trained last season"},
		{"not among the 14", []string{"id-other"}, nil, "one of your 14"},
	} {
		err := CheckKept(s, x.kept, x.barred)
		if (x.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s: %v, want %q", x.name, err, x.want)
		}
	}
}

// randomCards is a collection with copies, trained cards and gaps in it.
func randomCards(rng *rand.Rand, n int) []engine.Card {
	shape := []engine.Role{bat, bat, bat, wk, ar, bowl, bowl}
	// Different mixes, so that each rarity limit gets in the way sometimes.
	rarities := [][]engine.Rarity{
		{legend, legend, gold, gold, gold, gold, silver, bronze},
		{legend, gold, silver, silver, silver, silver, silver, bronze},
		{legend, gold, silver, bronze},
	}[rng.Intn(3)]
	cricketers := 6 + 6*rng.Intn(2) // of each role; fewer means more copies
	var out []engine.Card
	for i := range n {
		role := fullRoles[rng.Intn(len(fullRoles))]
		if i < len(shape) {
			role = shape[i]
		}
		player := fmt.Sprintf("%s%d", role, rng.Intn(cricketers))
		// The rating belongs to the cricketer, so copies agree on it.
		c := card(player, role, rarities[rng.Intn(len(rarities))], 60+len(player)+int(player[len(player)-1])*7%23)
		c.ID = fmt.Sprintf("c%02d", i)
		c.Level = 1 + rng.Intn(engine.LevelCap(c.Rarity))
		out = append(out, c)
	}
	return out
}

func baseRating(c engine.Card) int {
	c.Level = 1
	return engine.Overall(c)
}

// The website works out the same ratings (web/src/lib/season.test.ts): both
// sides must agree.
func TestRatingAtLevelOne(t *testing.T) {
	attrs := engine.Attributes{
		Technique: 50, Power: 57, Timing: 64, VsPace: 71, VsSpin: 78, Temperament: 85, Running: 92,
		Accuracy: 54, Variation: 61, WicketTaking: 68, Movement: 75, DeathBowling: 82,
		Catching: 89, GroundField: 51, Throwing: 58, Keeping: 65, Stumping: 72, Reflexes: 79,
	}
	for role, want := range map[engine.Role]int{bat: 66, wk: 66, ar: 61, bowl: 66} {
		c := engine.Card{Role: role, Rarity: gold, Level: 9, Growth: engine.GrowthGap, Attrs: attrs}
		if got := baseOverall(c); got != want {
			t.Errorf("a %s rates %d at level 1, want %d", role, got, want)
		}
	}
}

// value puts the rating first; how far a card can train only settles ties.
func value(c engine.Card) int { return 1000*baseRating(c) + engine.LevelCap(c.Rarity) }

// legalSquads lists every legal set of these cards as bits, by trying them all.
func legalSquads(cs []engine.Card) []uint {
	var out []uint
sets:
	for set := uint(1); set < 1<<len(cs); set++ {
		if n := bits.OnesCount(set); n < 7 || n > 14 {
			continue
		}
		roles, rarities, seen := map[engine.Role]int{}, map[engine.Rarity]int{}, map[string]bool{}
		for i, c := range cs {
			if set>>i&1 == 0 {
				continue
			}
			if seen[c.PlayerID] {
				continue sets
			}
			seen[c.PlayerID] = true
			roles[c.Role]++
			rarities[c.Rarity]++
		}
		if roles[bat] < 3 || roles[bat] > 5 || roles[wk] < 1 || roles[wk] > 2 || roles[ar] < 1 || roles[ar] > 3 || roles[bowl] < 2 || roles[bowl] > 4 {
			continue
		}
		if l, g, s := rarities[legend], rarities[gold], rarities[silver]; l > 2 || l+g > 8 || l+g+s > 12 {
			continue
		}
		out = append(out, set)
	}
	return out
}

func TestAutoPickIsLegalAndBest(t *testing.T) {
	legal := 0
	for seed := range int64(200) {
		rng := rand.New(rand.NewSource(seed))
		cs := randomCards(rng, 8+rng.Intn(9))
		barred := map[string]bool{cs[rng.Intn(len(cs))].ID: true, cs[rng.Intn(len(cs))].ID: true}
		sets := legalSquads(cs)
		chosen, kept, ok := AutoPick(cs, barred)
		if ok != (len(sets) > 0) {
			t.Fatalf("seed %d: ok is %v, but there are %d legal squads", seed, ok, len(sets))
		}
		if short := Short(cs); (len(short) == 0) != ok {
			t.Fatalf("seed %d: ok is %v, but Short says %v", seed, ok, short)
		}
		if !ok {
			continue
		}
		legal++
		if err := Check(cs, chosen); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if err := CheckKept(pickCards(cs, chosen), kept, barred); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}

		// The best rated card that may stay trained, then the best of the other
		// kind that fits beside it, each in at least one legal squad.
		order := slices.Clone(cs)
		slices.SortFunc(order, func(a, b engine.Card) int {
			if d := engine.Overall(b) - engine.Overall(a); d != 0 {
				return d
			}
			return strings.Compare(a.ID, b.ID)
		})
		batting := func(c engine.Card) bool { return c.Role == bat || c.Role == wk }
		var want []string
		var must uint
		done := map[bool]bool{}
		for _, c := range order {
			bit := uint(1) << slices.IndexFunc(cs, func(x engine.Card) bool { return x.ID == c.ID })
			if barred[c.ID] || done[batting(c)] || !slices.ContainsFunc(sets, func(s uint) bool { return s&(must|bit) == must|bit }) {
				continue
			}
			must |= bit
			done[batting(c)] = true
			want = append(want, c.ID)
		}
		if got := slices.Sorted(slices.Values(kept)); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
			t.Fatalf("seed %d: keeps %v trained, want %v", seed, got, want)
		}

		most, best := 0, 0
		for _, s := range sets {
			if s&must != must {
				continue
			}
			n, sum := bits.OnesCount(s), 0
			for i, c := range cs {
				if s>>i&1 == 1 {
					sum += value(c)
				}
			}
			if n > most || n == most && sum > best {
				most, best = n, sum
			}
		}
		sum := 0
		for _, c := range pickCards(cs, chosen) {
			sum += value(c)
		}
		if len(chosen) != most || sum != best {
			t.Fatalf("seed %d: %d cards worth %d in all, but %d worth %d is possible", seed, len(chosen), sum, most, best)
		}
	}
	if legal < 80 || legal > 190 {
		t.Errorf("%d of 200 collections have a legal squad: too few of one kind to test both", legal)
	}
}

// A full set of each rarity, better cards first: the pick must stop at every
// limit. Random collections rarely get as far as the one for Silver.
func TestAutoPickStopsAtEveryLimit(t *testing.T) {
	var owned []engine.Card
	for i, r := range []engine.Rarity{legend, gold, silver, bronze} {
		for j, role := range fullRoles {
			owned = append(owned, card(fmt.Sprintf("%s%d", r, j), role, r, 90-5*i))
		}
	}
	for _, x := range []struct {
		name  string
		cards []engine.Card
		want  map[engine.Rarity]int
	}{
		{"everything", owned, map[engine.Rarity]int{legend: 2, gold: 6, silver: 4, bronze: 2}},
		{"no Legend", owned[14:], map[engine.Rarity]int{gold: 8, silver: 4, bronze: 2}},
		{"Silver and Bronze", owned[28:], map[engine.Rarity]int{silver: 12, bronze: 2}},
	} {
		chosen, _, _ := AutoPick(x.cards, nil)
		got := map[engine.Rarity]int{}
		for _, c := range pickCards(x.cards, chosen) {
			got[c.Rarity]++
		}
		if !maps.Equal(got, x.want) {
			t.Errorf("%s: picks %v, want %v", x.name, got, x.want)
		}
		if err := Check(x.cards, chosen); err != nil {
			t.Errorf("%s: %v", x.name, err)
		}
	}
}

func TestAutoPickDoesNotDependOnOrder(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	cs := randomCards(rng, 60)
	chosen, kept, ok := AutoPick(cs, nil)
	if !ok {
		t.Fatal("no legal squad")
	}
	for range 20 {
		rng.Shuffle(len(cs), func(i, j int) { cs[i], cs[j] = cs[j], cs[i] })
		c, k, _ := AutoPick(cs, nil)
		if !slices.Equal(c, chosen) || !slices.Equal(k, kept) {
			t.Fatalf("the same cards in another order give %v keeping %v, not %v keeping %v", c, k, chosen, kept)
		}
	}
}

// Of two copies alike in rarity, the one that has earned a captain's reputation
// is worth more to the player.
func TestAutoPickKeepsTheCaptainsCopy(t *testing.T) {
	owned := squad(0, 0, 0)
	captain := owned[3]
	captain.ID, captain.CaptainRep = "zz-captain", 40
	owned = append(owned, captain)
	chosen, _, _ := AutoPick(owned, map[string]bool{"id-p03": true, "zz-captain": true})
	if !slices.Contains(chosen, "zz-captain") {
		t.Errorf("chose %v, without the captain's copy", chosen)
	}
}

// The Fully Trained badge can't be earned again, so of two copies alike in rarity
// the one that has it stays: ahead of a captain's reputation, and even if the
// other copy has the higher level and could have stayed trained.
func TestAutoPickKeepsTheBadgeCopy(t *testing.T) {
	for _, x := range []struct {
		name         string
		rep, level   int
		barred       bool
		staysTrained bool
	}{
		{"alike", 0, 1, false, true},
		{"the other is a captain", 40, 1, false, true},
		{"the other has more levels", 0, 5, false, true},
		{"the other has more levels, and the badge copy stayed trained last season", 0, 5, true, false},
	} {
		owned := squad(0, 0, 0)
		owned[0].CaptainRep, owned[0].Level = x.rep, x.level // the best batter, ID id-p00
		badge := owned[0]
		badge.ID, badge.CaptainRep, badge.Level, badge.FullyTrained = "zz-badge", 0, 1, true
		barred := map[string]bool{"zz-badge": x.barred}
		chosen, kept, _ := AutoPick(append(owned, badge), barred)
		if !slices.Contains(chosen, "zz-badge") || slices.Contains(kept, "zz-badge") != x.staysTrained {
			t.Errorf("%s: chose %v, trained %v", x.name, chosen, kept)
		}
	}
}

// Copies of a cricketer rate the same at level 1, whatever their rarity, but a
// Gold trains to level 9 and a Bronze to 5.
func TestAutoPickKeepsTheHigherRarityCopy(t *testing.T) {
	for _, better := range []engine.Rarity{silver, gold, legend} {
		for _, id := range []string{"aa-better", "zz-better"} {
			owned := squad(0, 0, 0)
			c := owned[2]
			c.ID, c.Rarity = id, better
			owned = append(owned, c)
			if chosen, _, _ := AutoPick(owned, nil); !slices.Contains(chosen, id) {
				t.Errorf("chose the Bronze copy over %s, a %s", id, better)
			}
		}
	}
}

func TestAutoPickNeedsASeven(t *testing.T) {
	owned := []engine.Card{
		card("b1", bat, gold, 80), card("b2", bat, gold, 80), card("b3", bat, gold, 80),
		card("k1", wk, legend, 90), card("a1", ar, legend, 89), card("w1", bowl, legend, 88), card("w2", bowl, legend, 87),
	}
	if _, _, ok := AutoPick(owned, nil); ok {
		t.Fatal("four Legends were allowed")
	}
	short := Short(owned)
	if len(short) != 2 {
		t.Fatalf("Short gives %v, want two places", short)
	}
	for i, r := range short {
		if r == bat {
			t.Errorf("a batter is not missing: %v", short)
		}
		owned = append(owned, card(fmt.Sprintf("free%d", i), r, bronze, 50))
	}
	if chosen, _, ok := AutoPick(owned, nil); !ok || Check(owned, chosen) != nil {
		t.Errorf("two free cards don't make a squad: %v", chosen)
	}
}

// Short asks for enough cards, and never for one too many.
func TestShortIsTheFewest(t *testing.T) {
	tried := 0
	for seed := range int64(300) {
		rng := rand.New(rand.NewSource(seed))
		cs := randomCards(rng, 4+rng.Intn(6))
		short := Short(cs)
		if len(short) == 0 {
			continue
		}
		tried++
		with := func(roles []engine.Role) bool {
			all := slices.Clone(cs)
			for i, r := range roles {
				all = append(all, card(fmt.Sprintf("free%d", i), r, bronze, 50))
			}
			_, _, ok := AutoPick(all, nil)
			return ok
		}
		if !with(short) {
			t.Fatalf("seed %d: %v is not enough", seed, short)
		}
		// Any other set one smaller must fail.
		var fewer func(roles []engine.Role)
		fewer = func(roles []engine.Role) {
			if len(roles) == len(short)-1 {
				if with(roles) {
					t.Fatalf("seed %d: Short asks for %v, but %v is enough", seed, short, roles)
				}
				return
			}
			for _, r := range []engine.Role{bat, wk, ar, bowl} {
				if len(roles) == 0 || r >= roles[len(roles)-1] {
					fewer(append(slices.Clone(roles), r))
				}
			}
		}
		fewer(nil)
	}
	if tried < 50 {
		t.Errorf("only %d collections were short", tried)
	}
}

func TestCredit(t *testing.T) {
	g := trained(card("g", bat, gold, 80), 9)
	little := card("l", bat, bronze, 60)
	little.XP = 30
	for _, x := range []struct {
		cards []engine.Card
		want  int
	}{{[]engine.Card{g, g}, 1152}, {[]engine.Card{g, g, g}, 1200}, {[]engine.Card{little}, 6}, {nil, 0}} {
		if got := Credit(x.cards); got != x.want {
			t.Errorf("%d cards give %d, want %d", len(x.cards), got, x.want)
		}
	}
}

// A veteran's page must not wait for the pick, even at its slowest: many
// Legends that can't stay because the only keeper and all-rounder are Legends.
func TestAutoPickIsQuick(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	var cs []engine.Card
	for i := range 600 {
		role := fullRoles[rng.Intn(len(fullRoles))]
		r := []engine.Rarity{legend, gold, silver, bronze}[rng.Intn(4)]
		if role == wk || role == ar {
			r = legend
		}
		c := card(fmt.Sprintf("%s%d", role, rng.Intn(60)), role, r, 60+rng.Intn(30))
		c.ID, c.Level = fmt.Sprintf("c%03d", i), 1+rng.Intn(5)
		cs = append(cs, c)
	}
	from := time.Now()
	chosen, _, ok := AutoPick(cs, nil)
	took := time.Since(from)
	if !ok || Check(cs, chosen) != nil {
		t.Fatalf("no legal squad from 600 cards: %v", chosen)
	}
	t.Logf("600 cards took %v", took)
	if took > 500*time.Millisecond { // well above the 50 ms aimed for, so a busy machine passes
		t.Errorf("600 cards took %v", took)
	}
}
