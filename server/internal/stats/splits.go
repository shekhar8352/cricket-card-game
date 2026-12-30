package stats

import "time"

// Played is one match as a player's splits count it.
type Played struct {
	MatchID         string
	At              time.Time
	VsBot, BatFirst bool
	Pitch           string // "" for the oldest matches
	Outcome         string // "W", "L" or "T"
	Sheet           Sheet
}

// Record is how a set of matches went. Bat and Bowl are the team's.
type Record struct {
	Matches int   `json:"matches"`
	Won     int   `json:"won"`
	Lost    int   `json:"lost"`
	Tied    int   `json:"tied"`
	Bat     Tally `json:"bat"`
	Bowl    Tally `json:"bowl"`
}

func (r *Record) add(outcome string, bat, bowl Tally) {
	r.Matches++
	switch outcome {
	case "W":
		r.Won++
	case "T":
		r.Tied++
	default:
		r.Lost++
	}
	r.Bat.Add(bat)
	r.Bowl.Add(bowl)
}

// Side is the team's batting or bowling. Pace and Spin are the bowling it faced,
// or its own.
type Side struct {
	Phases [3]Tally `json:"phases"` // overs 1-2, 3-4 and 5
	Pace   Tally    `json:"pace"`
	Spin   Tally    `json:"spin"`
}

func (s *Side) add(phases [3]Tally, by [2]Tally) {
	for i := range phases {
		s.Phases[i].Add(phases[i])
	}
	s.Pace.Add(by[0])
	s.Spin.Add(by[1])
}

// Skill is a cricketer's batting or bowling. Pace and Spin are the bowling a
// batter faced, nil for none and for bowlers.
type Skill struct {
	Innings int              `json:"innings"`
	All     Tally            `json:"all"`
	Pace    *Tally           `json:"pace,omitempty"`
	Spin    *Tally           `json:"spin,omitempty"`
	Pitches map[string]Tally `json:"pitches"`
}

func (s *Skill) add(t Tally, pitch string, innings bool) {
	if innings {
		s.Innings++
	}
	s.All.Add(t)
	if pitch != "" {
		p := s.Pitches[pitch]
		p.Add(t)
		s.Pitches[pitch] = p
	}
}

// Cricketer is one cricketer over all the matches, whichever cards they were on.
// AddUp leaves Name, Country and Role empty.
type Cricketer struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	Country  string `json:"country"`
	Role     string `json:"role"`
	Bat      *Skill `json:"bat,omitempty"`
	Bowl     *Skill `json:"bowl,omitempty"`
}

// Recent is one match in the order they were played.
type Recent struct {
	MatchID string    `json:"matchId"`
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Bat     Tally     `json:"bat"`
	Bowl    Tally     `json:"bowl"`
}

// recentMatches is enough for 50 points of a 10-match average.
const recentMatches = 59

// Splits is a set of matches added up. It has counts only: averages and rates
// are left to whoever shows them.
type Splits struct {
	Total      Record            `json:"total"`
	Batting    Side              `json:"batting"`
	Bowling    Side              `json:"bowling"`
	Pitches    map[string]Record `json:"pitches"`    // by code, without the oldest matches
	Order      map[string]Record `json:"order"`      // batting "first" or "second"
	Opponents  map[string]Record `json:"opponents"`  // "bots" or "players"
	Recent     []Recent          `json:"recent"`     // the last 59, oldest first
	Cricketers []Cricketer       `json:"cricketers"` // in the order they first appeared
}

// AddUp adds up matches, given oldest first. The matches are not changed.
func AddUp(played []Played) Splits {
	s := Splits{
		Pitches: map[string]Record{}, Order: map[string]Record{}, Opponents: map[string]Record{},
		Recent: []Recent{}, Cricketers: []Cricketer{},
	}
	at := map[string]int{} // a cricketer's place in Cricketers
	for i, m := range played {
		var bat, bowl Tally
		for p := range m.Sheet.Bat {
			bat.Add(m.Sheet.Bat[p])
			bowl.Add(m.Sheet.Bowl[p])
		}
		s.Total.add(m.Outcome, bat, bowl)
		s.Batting.add(m.Sheet.Bat, m.Sheet.BatVs)
		s.Bowling.add(m.Sheet.Bowl, m.Sheet.BowlBy)
		order, opponent := "second", "players"
		if m.BatFirst {
			order = "first"
		}
		if m.VsBot {
			opponent = "bots"
		}
		into := func(by map[string]Record, key string) {
			r := by[key]
			r.add(m.Outcome, bat, bowl)
			by[key] = r
		}
		into(s.Order, order)
		into(s.Opponents, opponent)
		if m.Pitch != "" {
			into(s.Pitches, m.Pitch)
		}
		if i >= len(played)-recentMatches {
			s.Recent = append(s.Recent, Recent{MatchID: m.MatchID, At: m.At, Outcome: m.Outcome, Bat: bat, Bowl: bowl})
		}
		for _, l := range m.Sheet.Lines {
			j, ok := at[l.PlayerID]
			if !ok {
				j = len(s.Cricketers)
				at[l.PlayerID] = j
				s.Cricketers = append(s.Cricketers, Cricketer{PlayerID: l.PlayerID})
			}
			s.Cricketers[j].add(l, m.Pitch)
		}
	}
	return s
}

func (c *Cricketer) add(l Line, pitch string) {
	if l.Bat != nil {
		if c.Bat == nil {
			c.Bat = &Skill{Pitches: map[string]Tally{}}
		}
		c.Bat.add(*l.Bat, pitch, true)
		addTo(&c.Bat.Pace, l.VsPace)
		addTo(&c.Bat.Spin, l.VsSpin)
	}
	if l.Bowl != nil {
		if c.Bowl == nil {
			c.Bowl = &Skill{Pitches: map[string]Tally{}}
		}
		c.Bowl.add(*l.Bowl, pitch, l.Bowl.Balls > 0) // as on the scorecard
	}
}

func addTo(to **Tally, t *Tally) {
	if t == nil {
		return
	}
	if *to == nil {
		*to = &Tally{}
	}
	(*to).Add(*t)
}
