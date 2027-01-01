package stats

import (
	"cmp"
	"slices"
	"time"

	"github.com/google/uuid"
)

// RecordMatches is how many matches a player needs for a place by rate.
const RecordMatches = 10

const boardRows = 10

// Feat is a player's best in one match, and when that match was made.
type Feat struct {
	Best
	At time.Time
	By int // the winning margin in runs
}

// Standing is one player over the matches being compared. Runs, wickets and
// balls are their team's.
type Standing struct {
	UserID                        uuid.UUID
	Username                      string
	Matches                       int
	Runs, Balls, Sixes            int
	OppRuns, OppBalls, OppWickets int
	Total, Score, Spell, Win      *Feat // nil without one; Win only counts batting first
}

// Add counts one of the player's matches, in any order. Of two equally good the
// earlier is kept.
func (s *Standing) Add(at time.Time, batFirst bool, outcome string, m Marks) {
	s.Matches++
	s.Runs += m.Runs
	s.Balls += m.Balls
	s.Sixes += m.Sixes
	s.OppRuns += m.OppRuns
	s.OppBalls += m.OppBalls
	s.OppWickets += m.OppWickets
	if m.Runs > 0 {
		keep(&s.Total, Feat{Best: Best{Runs: m.Runs, Wickets: m.Wickets}, At: at}, byTotal)
	}
	if m.Score != nil {
		keep(&s.Score, Feat{Best: *m.Score, At: at}, byScore)
	}
	if m.Spell != nil {
		keep(&s.Spell, Feat{Best: *m.Spell, At: at}, bySpell)
	}
	// A chase is won by wickets, and a Super Over with the scores level.
	if by := m.Runs - m.OppRuns; batFirst && outcome == "W" && by > 0 {
		if s.Win == nil || by > s.Win.By || by == s.Win.By && at.Before(s.Win.At) {
			s.Win = &Feat{By: by, At: at}
		}
	}
}

func keep(old **Feat, f Feat, order func(a, b Best) int) {
	if *old == nil || cmp.Or(order(f.Best, (*old).Best), f.At.Compare((*old).At)) < 0 {
		*old = &f
	}
}

// Place is a player's place on a board, from 1. Equals share it.
type Place struct {
	Place    int
	Standing *Standing
}

// Board is the first ten players by one measure.
type Board struct {
	Key   string
	Top   []Place
	You   *Place // when you have a place but aren't in Top
	Needs int    // on a board of rates, the matches you still lack
}

// measure is how a board picks and orders players.
type measure struct {
	key   string
	rate  bool // needs RecordMatches
	has   func(*Standing) bool
	order func(a, b *Standing) int // the better first, 0 for equals
	feat  func(*Standing) *Feat    // what it goes by, nil for boards that add up
}

func featBoard(key string, feat func(*Standing) *Feat, order func(a, b Best) int) measure {
	return measure{key: key, feat: feat,
		has:   func(s *Standing) bool { return feat(s) != nil },
		order: func(a, b *Standing) int { return order(feat(a).Best, feat(b).Best) }}
}

func sumBoard(key string, sum func(*Standing) int) measure {
	return measure{key: key,
		has:   func(s *Standing) bool { return sum(s) > 0 },
		order: func(a, b *Standing) int { return cmp.Compare(sum(b), sum(a)) }}
}

var measures = []measure{
	featBoard("total", func(s *Standing) *Feat { return s.Total }, byTotal),
	featBoard("score", func(s *Standing) *Feat { return s.Score }, byScore),
	featBoard("spell", func(s *Standing) *Feat { return s.Spell }, bySpell),
	{key: "win", feat: func(s *Standing) *Feat { return s.Win },
		has:   func(s *Standing) bool { return s.Win != nil },
		order: func(a, b *Standing) int { return cmp.Compare(b.Win.By, a.Win.By) }},
	sumBoard("runs", func(s *Standing) int { return s.Runs }),
	sumBoard("wickets", func(s *Standing) int { return s.OppWickets }),
	sumBoard("sixes", func(s *Standing) int { return s.Sixes }),
	// Rates are compared by multiplying out, so nothing is rounded.
	{key: "rate", rate: true,
		has:   func(s *Standing) bool { return s.Balls > 0 },
		order: func(a, b *Standing) int { return cmp.Compare(b.Runs*a.Balls, a.Runs*b.Balls) }},
	{key: "economy", rate: true,
		has:   func(s *Standing) bool { return s.OppBalls > 0 },
		order: func(a, b *Standing) int { return cmp.Compare(a.OppRuns*b.OppBalls, b.OppRuns*a.OppBalls) }},
}

// Boards ranks the players on every board, as me sees them. Within a place,
// whoever did it first comes first. It only reads all.
func Boards(all []Standing, me uuid.UUID) []Board {
	played := 0
	for i := range all {
		if all[i].UserID == me {
			played = all[i].Matches
		}
	}
	out := make([]Board, len(measures))
	for i, m := range measures {
		b := Board{Key: m.key, Top: []Place{}}
		if m.rate {
			b.Needs = max(0, RecordMatches-played)
		}
		var in []*Standing
		for j := range all {
			if s := &all[j]; m.has(s) && (!m.rate || s.Matches >= RecordMatches) {
				in = append(in, s)
			}
		}
		slices.SortFunc(in, func(a, b *Standing) int {
			first := 0
			if m.feat != nil {
				first = m.feat(a).At.Compare(m.feat(b).At)
			}
			return cmp.Or(m.order(a, b), first, cmp.Compare(a.Username, b.Username))
		})
		place := 0
		for j, s := range in {
			if j == 0 || m.order(in[j-1], s) != 0 {
				place = j + 1
			}
			if p := (Place{Place: place, Standing: s}); j < boardRows {
				b.Top = append(b.Top, p)
			} else if s.UserID == me {
				b.You = &p
				break
			}
		}
		out[i] = b
	}
	return out
}
