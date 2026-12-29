package season

import (
	"slices"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// A table holds the best way found to reach each count of cards. Its index is
// the number of cards, then the running totals of RarityPlaces: up to Silver,
// up to Gold, and Legends.
const (
	legendN = 3
	goldN   = 9
	silverN = 13
	perCard = legendN * goldN * silverN
	tableN  = (Size + 1) * perCard
)

type entry struct {
	sum  int // total worth
	last *link
	set  bool
}

// link is a list of chosen cards, or two lists joined.
type link struct {
	card       *engine.Card
	prev, also *link
}

type table [tableN]entry

func index(n, silver, gold, legend int) int { return ((n*silverN+silver)*goldN+gold)*legendN + legend }

func counts(i int) (n, silver, gold, legend int) {
	return i / perCard, i / (goldN * legendN) % silverN, i / legendN % goldN, i % legendN
}

// after is the index reached from i by adding the cards counted at j. ok is
// false if that breaks a rarity limit.
func after(i, j int) (int, bool) {
	n, s, g, l := counts(i)
	n2, s2, g2, l2 := counts(j)
	n, s, g, l = n+n2, s+s2, g+g2, l+l2
	return index(n, s, g, l), n <= Size && s < silverN && g < goldN && l < legendN
}

// one is the index of a single card of this rarity.
func one(r engine.Rarity) int {
	n := [3]int{} // Legend, Gold, Silver
	for i := rarityIndex(r); i < len(n); i++ {
		n[i] = 1
	}
	return index(1, n[2], n[1], n[0])
}

func (t *table) offer(i, sum int, last *link) {
	if e := &t[i]; !e.set || sum > e.sum {
		*e = entry{sum, last, true}
	}
}

// pool is a player's cards by role and cricketer. Of copies alike in rarity
// only the best is kept.
type pool struct {
	roles [4][][]engine.Card // in the order of RolePlaces
}

func newPool(owned []engine.Card) *pool {
	sorted := slices.Clone(owned)
	slices.SortFunc(sorted, func(a, b engine.Card) int {
		if better(a, b) {
			return -1
		}
		return 1
	})
	p := &pool{}
	for i, place := range RolePlaces {
		at := map[string]int{}
		for _, c := range sorted {
			if c.Role != place.Role {
				continue
			}
			j, seen := at[c.PlayerID]
			if !seen {
				j = len(p.roles[i])
				at[c.PlayerID] = j
				p.roles[i] = append(p.roles[i], nil)
			}
			if !slices.ContainsFunc(p.roles[i][j], func(o engine.Card) bool { return o.Rarity == c.Rarity }) {
				p.roles[i][j] = append(p.roles[i][j], c)
			}
		}
	}
	return p
}

// best is the largest legal squad that has all the cards in must, and of those
// the one with the highest ratings. ok is false if there is none.
func (p *pool) best(must []engine.Card) (squad []engine.Card, ok bool) {
	all := &table{}
	all.offer(0, 0, nil)
	for i, place := range RolePlaces {
		// Every way to fill this role's places.
		role := &table{}
		from, sum, taken := 0, 0, map[string]bool{}
		var last *link
		for k := range must {
			if c := &must[k]; c.Role == place.Role {
				var fits bool
				if from, fits = after(from, one(c.Rarity)); !fits {
					return nil, false
				}
				taken[c.PlayerID] = true
				sum, last = sum+worth(*c), &link{card: c, prev: last}
			}
		}
		role.offer(from, sum, last)
		for _, copies := range p.roles[i] {
			if taken[copies[0].PlayerID] {
				continue
			}
			// Downwards, so that no cricketer is added twice.
			for at := place.Count*perCard - 1; at >= 0; at-- {
				if !role[at].set {
					continue
				}
				for k := range copies {
					if to, fits := after(at, one(copies[k].Rarity)); fits {
						role.offer(to, role[at].sum+worth(copies[k]), &link{card: &copies[k], prev: role[at].last})
					}
				}
			}
		}

		joined := &table{}
		for a := range all {
			if !all[a].set {
				continue
			}
			for b := engine.TeamShape[i].Count * perCard; b < (place.Count+1)*perCard; b++ {
				if !role[b].set {
					continue
				}
				if to, fits := after(a, b); fits {
					joined.offer(to, all[a].sum+role[b].sum, &link{prev: all[a].last, also: role[b].last})
				}
			}
		}
		all = joined
	}

	win := -1
	for i, e := range all {
		if e.set && (win < 0 || i/perCard > win/perCard || i/perCard == win/perCard && e.sum > all[win].sum) {
			win = i
		}
	}
	if win < 0 {
		return nil, false
	}
	var walk func(*link)
	walk = func(l *link) {
		if l == nil {
			return
		}
		walk(l.prev)
		walk(l.also)
		if l.card != nil {
			squad = append(squad, *l.card)
		}
	}
	walk(all[win].last)
	return squad, true
}
