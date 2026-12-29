package season

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/sudhanshushekhar/cricket-card-game/internal/cards"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// Size is how many cards a player can take into a season.
const Size = 14

// RolePlaces is how many cards of each role the 14 can have.
var RolePlaces = []struct {
	Role   engine.Role
	Count  int
	Plural string
}{{engine.RoleBAT, 5, "batters"}, {engine.RoleWK, 2, "keepers"}, {engine.RoleAR, 3, "all-rounders"}, {engine.RoleBOWL, 4, "bowlers"}}

// RarityPlaces are running totals: a lower rarity can take a higher one's place.
var RarityPlaces = []struct {
	Rarity engine.Rarity
	Total  int
	Upto   string // the rarities that count towards Total
}{{engine.RarityLegend, 2, "Legend"}, {engine.RarityGold, 8, "Legend and Gold"}, {engine.RaritySilver, 12, "Legend, Gold and Silver"}, {engine.RarityBronze, Size, ""}}

// Season 1 pays back part of the XP in the cards that didn't stay trained.
const (
	CreditShare = 20 // percent
	CreditMax   = 1200
)

func rarityIndex(r engine.Rarity) int {
	for i, p := range RarityPlaces {
		if p.Rarity == r {
			return i
		}
	}
	return len(RarityPlaces) - 1
}

// baseOverall is a card's rating once it is back at level 1.
func baseOverall(c engine.Card) int {
	c.Level = 1
	return engine.Overall(c)
}

// worth is what a card brings to a season: its rating at level 1 and, between
// equals, how far it can train. The rating is the same for every rarity.
func worth(c engine.Card) int { return 1000*baseOverall(c) + engine.LevelCap(c.Rarity) }

// fits reports the first limit these cards break, or nil.
func fits(cs []engine.Card) error {
	seen := map[string]bool{}
	roles := map[engine.Role]int{}
	var rarities [4]int
	for _, c := range cs {
		if seen[c.PlayerID] {
			return fmt.Errorf("%s is in your 14 twice. Keep each cricketer once", c.Name)
		}
		seen[c.PlayerID] = true
		roles[c.Role]++
		rarities[rarityIndex(c.Rarity)]++
	}
	for _, p := range RolePlaces {
		if roles[p.Role] > p.Count {
			return fmt.Errorf("You can keep at most %d %s", p.Count, p.Plural)
		}
	}
	total := 0
	for i, p := range RarityPlaces {
		if total += rarities[i]; total > p.Total {
			return fmt.Errorf("You can keep at most %d %s cards", p.Total, p.Upto)
		}
	}
	return nil
}

// Check reports what is wrong with taking the chosen cards into a season, or
// nil. A player must be able to field seven, and can't leave out a card there
// is still room for.
func Check(owned []engine.Card, chosen []string) error {
	picked := make([]engine.Card, 0, len(chosen))
	in := map[string]bool{}
	for _, id := range chosen {
		c := engine.CardByID(owned, id)
		if c == nil {
			return errors.New("Every card must be one you own")
		}
		if in[id] {
			return fmt.Errorf("%s is listed twice", c.Name)
		}
		in[id] = true
		picked = append(picked, *c)
	}
	if err := fits(picked); err != nil {
		return err
	}
	for i, place := range engine.TeamShape {
		n := 0
		for _, c := range picked {
			if c.Role == place.Role {
				n++
			}
		}
		if n < place.Count {
			name := RolePlaces[i].Plural
			if place.Count == 1 {
				name = name[:len(name)-1]
			}
			return fmt.Errorf("Keep at least %d %s, so you can field a team", place.Count, name)
		}
	}
	var room *engine.Card
	for i, c := range owned {
		if in[c.ID] || fits(append(picked[:len(picked):len(picked)], c)) != nil {
			continue
		}
		if room == nil || better(c, *room) {
			room = &owned[i]
		}
	}
	if room != nil {
		return fmt.Errorf("You still have room for %s", room.Name)
	}
	return nil
}

// better orders cards by what they are worth after the reset. Between equals the
// Fully Trained badge comes first, because it can't be earned again.
func better(a, b engine.Card) bool {
	if worth(a) == worth(b) && a.FullyTrained != b.FullyTrained {
		return a.FullyTrained
	}
	return cmp.Or(cmp.Compare(worth(b), worth(a)), cmp.Compare(b.CaptainRep, a.CaptainRep), cmp.Compare(a.ID, b.ID)) < 0
}

func batting(r engine.Role) bool { return r == engine.RoleBAT || r == engine.RoleWK }

// CheckKept reports what is wrong with these cards staying trained, or nil. A
// player can keep one batter or keeper and one bowler or all-rounder. barred
// holds the cards that stayed trained last season.
func CheckKept(chosen []engine.Card, kept []string, barred map[string]bool) error {
	var bat, bowl int
	for _, id := range kept {
		c := engine.CardByID(chosen, id)
		if c == nil {
			return errors.New("A card that stays trained must be one of your 14")
		}
		if barred[id] {
			return fmt.Errorf("%s stayed trained last season. Pick someone else this time", c.Name)
		}
		if batting(c.Role) {
			bat++
		} else {
			bowl++
		}
	}
	if bat > 1 {
		return errors.New("Only one batter or keeper can stay trained")
	}
	if bowl > 1 {
		return errors.New("Only one bowler or all-rounder can stay trained")
	}
	return nil
}

// AutoPick chooses a player's 14 for them. The highest rated cards that may stay
// trained come first, one of each kind; then as many cards as fit; then the best
// ones, rated as they will be after the reset; then the higher rarities. Of
// copies alike in rarity, one with the Fully Trained badge is always the one
// taken. The same cards always give the same answer, in whatever order they
// come. ok is false if no choice can field seven (see Short).
func AutoPick(owned []engine.Card, barred map[string]bool) (chosen, kept []string, ok bool) {
	pool := newPool(owned)
	best, ok := pool.best(nil)
	if !ok {
		return nil, nil, false
	}
	order := slices.Clone(owned)
	slices.SortFunc(order, func(a, b engine.Card) int {
		return cmp.Or(cmp.Compare(engine.Overall(b), engine.Overall(a)), cmp.Compare(a.ID, b.ID))
	})
	type kind struct {
		player string
		rarity engine.Rarity
	}
	badge := map[kind]bool{} // has a copy with the Fully Trained badge
	for _, c := range owned {
		if c.FullyTrained {
			badge[kind{c.PlayerID, c.Rarity}] = true
		}
	}
	noFit := map[kind]bool{} // copies alike in rarity fit, or don't, together
	have := map[bool]bool{}  // batting kind or bowling kind already kept
	var stay []engine.Card
	for _, c := range order {
		k := kind{c.PlayerID, c.Rarity}
		if barred[c.ID] || have[batting(c.Role)] || noFit[k] || badge[k] && !c.FullyTrained {
			continue
		}
		with, fits := pool.best(append(stay[:len(stay):len(stay)], c))
		if !fits {
			noFit[k] = true
			continue
		}
		best, stay, have[batting(c.Role)] = with, append(stay, c), true
		if len(stay) == 2 {
			break
		}
	}
	for _, c := range best {
		chosen = append(chosen, c.ID)
	}
	for _, c := range stay {
		kept = append(kept, c.ID)
	}
	return chosen, kept, true
}

// Short is the fewest places that need another card, of a new cricketer and
// below Legend, before a player can keep a team of seven. It is empty for a
// player who already can.
func Short(owned []engine.Card) []engine.Role {
	// Only the Legend limit can stand in the way: seven cards never reach the others.
	plain := map[string]bool{}
	for _, c := range owned {
		if c.Rarity != engine.RarityLegend {
			plain[c.PlayerID] = true
		}
	}
	free := RarityPlaces[0].Total
	var short []engine.Role
	for _, place := range engine.TeamShape {
		players := map[string]bool{}
		others := 0
		for _, c := range owned {
			if c.Role == place.Role && !players[c.PlayerID] {
				players[c.PlayerID] = true
				if plain[c.PlayerID] {
					others++
				}
			}
		}
		need := max(0, place.Count-others)
		legends := min(need, len(players)-others, free)
		free -= legends
		for range need - legends {
			short = append(short, place.Role)
		}
	}
	return short
}

// Credit is the training XP Season 1 pays back for the cards that didn't stay
// trained.
func Credit(notKept []engine.Card) int {
	xp := 0
	for _, c := range notKept {
		xp += c.XP
		for l := 1; l < c.Level; l++ {
			xp += cards.XPToNext(l)
		}
	}
	return min(CreditMax, xp*CreditShare/100)
}
