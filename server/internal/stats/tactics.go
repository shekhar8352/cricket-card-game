package stats

import (
	"math"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// Team is one side of a match, as CountTactics needs it.
type Team struct {
	Side   string        // "home" or "away"
	Lineup engine.Lineup // its cards, captain and first-innings plans
	// Own is what the player sent for each over of the match, in order, nil where
	// they left it to their captain. All of it is nil when not known.
	Own []*engine.SideCall
}

// Call is one over: what both sides chose and what it brought. The tally is the
// team's, as in Sheet.
type Call struct {
	Over   int    `json:"o,omitempty"`  // from 0
	Bat    bool   `json:"bt,omitempty"` // the side was batting
	Mine   string `json:"m"`            // the side's approach when batting, its field when bowling
	Theirs string `json:"t"`
	Own    bool   `json:"own,omitempty"` // the player called it, not their captain
	Read   bool   `json:"rd,omitempty"`  // the best reply to the other side's call
	Card   string `json:"c,omitempty"`   // code of the side's tactic card
	Stroke string `json:"s,omitempty"`   // code of the side's masterstroke
	Tally
}

// Trained is one of the side's cards on a training path.
type Trained struct {
	Role   string  `json:"r"`
	Path   string  `json:"p"`
	Rating float64 `json:"rt"`
}

// Tactics is what one side chose in a match without the Super Over.
type Tactics struct {
	Calls         []Call    `json:"calls"`
	Captain       string    `json:"cap,omitempty"` // player id
	CaptainRating float64   `json:"rt,omitempty"`
	BatPlan       string    `json:"batP"` // engine.BreakCall codes
	BowlPlan      string    `json:"bowlP"`
	Trained       []Trained `json:"tr,omitempty"`
}

// CountTactics adds up one side's calls. It returns nil for a match from before
// captains called each over. Ratings are the ones players were shown, so res must
// be the match as saved, not after Recount.
func CountTactics(res engine.MatchResult, team Team) *Tactics {
	type over struct{ innings, over int }
	tally := map[over]Tally{}
	for _, b := range res.Balls {
		t, _, _ := tallies(b)
		sum := tally[over{b.Innings, b.Over}]
		sum.Add(t)
		tally[over{b.Innings, b.Over}] = sum
	}
	var calls []Call
	for i, inn := range res.Innings {
		for _, c := range inn.Calls {
			batStroke, bowlStroke := strokesOf(c)
			call := Call{Over: c.Over, Tally: tally[over{i, c.Over}]}
			if inn.BattingSide == team.Side {
				call.Bat, call.Read = true, c.BatRead
				call.Mine, call.Theirs = string(c.Approach), string(c.Field)
				call.Card, call.Stroke = c.BatCard, batStroke
			} else {
				call.Read = c.FieldRead
				call.Mine, call.Theirs = string(c.Field), string(c.Approach)
				call.Card, call.Stroke = c.BowlCard, bowlStroke
			}
			calls = append(calls, call)
		}
	}
	if len(calls) == 0 {
		return nil
	}
	if len(team.Own) == len(calls) {
		for i, sent := range team.Own {
			calls[i].Own = sent != nil && calls[i].plays(*sent)
		}
	}

	t := &Tactics{Calls: calls}
	// The line-up holds the plan for the first innings, the match the one each
	// side took into the second.
	second := engine.BreakCall(res.BreakCalls[team.Side])
	if res.Innings[0].BattingSide == team.Side {
		t.BatPlan, t.BowlPlan = planCode(team.Lineup.BatPlan), planCode(second)
	} else {
		t.BatPlan, t.BowlPlan = planCode(second), planCode(team.Lineup.BowlPlan)
	}
	ratings := engine.PlayerRatings(res)
	if c := engine.CaptainOf(team.Lineup); c != nil {
		t.Captain, t.CaptainRating = c.PlayerID, ratings[c.ID]
	}
	for _, c := range team.Lineup.Cards {
		if c.Path != "" {
			t.Trained = append(t.Trained, Trained{Role: string(c.Role), Path: c.Path, Rating: ratings[c.ID]})
		}
	}
	return t
}

// plays reports whether the over was played as sent. It isn't when the captain
// took over after the player had locked a call.
func (c Call) plays(sent engine.SideCall) bool {
	mine := string(sent.Field)
	if c.Bat {
		mine = string(sent.Approach)
	}
	return mine == c.Mine && sent.Card == c.Card && sent.Stroke == (c.Stroke != "")
}

// strokesOf is each side's masterstroke in an over. When both play one, the
// match keeps the batting side's first and the bowling side's apart.
func strokesOf(c engine.OverCall) (bat, bowl string) {
	if c.MasterstrokeBy == "bowl" {
		return "", strokeCode(c.Masterstroke)
	}
	return strokeCode(c.Masterstroke), strokeCode(c.BowlStroke)
}

// strokeCode finds a masterstroke by the name a match keeps. One the game no
// longer has stays as it is.
func strokeCode(name string) string {
	for _, m := range engine.Masterstrokes {
		if m.Name == name {
			return m.Code
		}
	}
	return name
}

func planCode(c engine.BreakCall) string {
	if c == "" {
		c = engine.CallCaptain
	}
	return string(c)
}

// Results is how a set of matches went.
type Results struct {
	Matches int `json:"matches"`
	Won     int `json:"won"`
	Lost    int `json:"lost"`
	Tied    int `json:"tied"`
}

func (r *Results) add(outcome string) {
	r.Matches++
	switch outcome {
	case "W":
		r.Won++
	case "T":
		r.Tied++
	default:
		r.Lost++
	}
}

// Meeting is every over in which the side made one call and the other side
// another. Those the player called are apart from their captain's.
type Meeting struct {
	Mine   string `json:"mine"`
	Theirs string `json:"theirs"`
	Own    bool   `json:"own"`
	Overs  int    `json:"overs"`
	Tally  Tally  `json:"tally"`
}

// Used is a tactic card or masterstroke when batting or when bowling. Results
// counts a match once, however often it was played there.
type Used struct {
	Code    string  `json:"code"`
	Bat     bool    `json:"bat"`
	Overs   int     `json:"overs"`
	Own     int     `json:"own"` // overs the player called
	Tally   Tally   `json:"tally"`
	Results Results `json:"results"`
}

// Plan is a game plan for an innings, batting or bowling.
type Plan struct {
	Code    string  `json:"code"`
	Bat     bool    `json:"bat"`
	Results Results `json:"results"`
}

// Led is a cricketer as captain. AddUpTactics leaves Name empty.
type Led struct {
	PlayerID  string  `json:"playerId"`
	Name      string  `json:"name"`
	RatingSum float64 `json:"ratingSum"`
	Results   Results `json:"results"`
}

// OnPath is the cards of one role on one training path. Results are the matches
// with at least one of them.
type OnPath struct {
	Role      string  `json:"role"`
	Path      string  `json:"path"`
	Cards     int     `json:"cards"` // one card in two matches is two
	RatingSum float64 `json:"ratingSum"`
	Results   Results `json:"results"`
}

// TacticsSplits is the tactics of a set of matches added up. Like Splits it has
// counts only. Each list is in the order its entries first appeared.
type TacticsSplits struct {
	Matches  int             `json:"matches"` // those with over calls
	Batting  []Meeting       `json:"batting"`
	Bowling  []Meeting       `json:"bowling"`
	Reads    map[int]Results `json:"reads"` // by the good reads in a match
	Cards    []Used          `json:"cards"`
	Strokes  []Used          `json:"strokes"`
	Plans    []Plan          `json:"plans"` // without those left to the captain
	Captains []Led           `json:"captains"`
	Paths    []OnPath        `json:"paths"`
}

// AddUpTactics adds up matches, given oldest first. Those without tactics are
// left out.
func AddUpTactics(played []Played) TacticsSplits {
	s := TacticsSplits{
		Batting: []Meeting{}, Bowling: []Meeting{}, Reads: map[int]Results{}, Cards: []Used{}, Strokes: []Used{},
		Plans: []Plan{}, Captains: []Led{}, Paths: []OnPath{},
	}
	for _, m := range played {
		t := m.Sheet.Tactics
		if t == nil {
			continue
		}
		s.Matches++
		seen := map[any]bool{} // what has already counted this match
		result := func(r *Results, what any) {
			if !seen[what] {
				seen[what] = true
				r.add(m.Outcome)
			}
		}
		type key struct {
			kind, code, role string
			bat              bool
		}

		reads := 0
		for _, c := range t.Calls {
			meetings := &s.Bowling
			if c.Bat {
				meetings = &s.Batting
			}
			x := find(meetings, Meeting{Mine: c.Mine, Theirs: c.Theirs, Own: c.Own}, func(a, b Meeting) bool {
				return a.Mine == b.Mine && a.Theirs == b.Theirs && a.Own == b.Own
			})
			x.Overs++
			x.Tally.Add(c.Tally)
			if c.Read {
				reads++
			}
			for _, u := range []struct {
				kind, code string
				in         *[]Used
			}{{"card", c.Card, &s.Cards}, {"stroke", c.Stroke, &s.Strokes}} {
				if u.code == "" {
					continue
				}
				x := find(u.in, Used{Code: u.code, Bat: c.Bat}, func(a, b Used) bool { return a.Code == b.Code && a.Bat == b.Bat })
				x.Overs++
				if c.Own {
					x.Own++
				}
				x.Tally.Add(c.Tally)
				result(&x.Results, key{kind: u.kind, code: u.code, bat: c.Bat})
			}
		}
		r := s.Reads[reads]
		r.add(m.Outcome)
		s.Reads[reads] = r

		for _, p := range []Plan{{Code: t.BatPlan, Bat: true}, {Code: t.BowlPlan}} {
			if p.Code != string(engine.CallCaptain) {
				find(&s.Plans, p, func(a, b Plan) bool { return a.Code == b.Code && a.Bat == b.Bat }).Results.add(m.Outcome)
			}
		}
		if t.Captain != "" {
			x := find(&s.Captains, Led{PlayerID: t.Captain}, func(a, b Led) bool { return a.PlayerID == b.PlayerID })
			x.RatingSum = addRating(x.RatingSum, t.CaptainRating)
			x.Results.add(m.Outcome)
		}
		for _, c := range t.Trained {
			x := find(&s.Paths, OnPath{Role: c.Role, Path: c.Path}, func(a, b OnPath) bool { return a.Role == b.Role && a.Path == b.Path })
			x.Cards++
			x.RatingSum = addRating(x.RatingSum, c.Rating)
			result(&x.Results, key{kind: "path", code: c.Path, role: c.Role})
		}
	}
	return s
}

// find returns the entry that is the same as x, adding x if there is none.
func find[T any](list *[]T, x T, same func(a, b T) bool) *T {
	for i := range *list {
		if same((*list)[i], x) {
			return &(*list)[i]
		}
	}
	*list = append(*list, x)
	return &(*list)[len(*list)-1]
}

// addRating adds up ratings, which have one decimal, without a rounding error.
func addRating(sum, rating float64) float64 { return math.Round((sum+rating)*10) / 10 }
