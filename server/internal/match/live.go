package match

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// LiveState is a match played one decision at a time: an over's calls, a
// pick of the next batter, or whether to review a close call. It is saved as
// JSON between decisions, and everything that happens comes from it and the
// answers given, so a reloaded state plays on exactly as before.
type LiveState struct {
	Seq     int                  `json:"seq"`  // number of the open decision; every call names it
	Home    engine.Lineup        `json:"home"` // snapshotted at the start (Tactics cleared); break orders applied at StartSecond
	Away    engine.Lineup        `json:"away"`
	Bot     string               `json:"bot,omitempty"`   // "away" in a bot match, "" in PvP
	First   *engine.FirstInnings `json:"first,omitempty"` // toss and sides from the start; the innings itself from CloseFirst
	Inn     *engine.InningsState `json:"inn,omitempty"`
	Balls   []engine.BallEvent   `json:"balls"`            // this innings' balls
	HomeWin []float64            `json:"homeWin"`          // home's win chance after every ball of the match, in ball-log order
	Handed  map[string]string    `json:"handed,omitempty"` // side -> "finish" | "missed" | "idle": its calls go to its captain
	Missed  map[string]int       `json:"missed,omitempty"` // calls missed in a row
	Reads   []OverRef            `json:"reads,omitempty"`  // overs where the bot read the player's call, in order
	Pending *Pending             `json:"pending,omitempty"`

	PlaysUntil *time.Time `json:"playsUntil,omitempty"` // when the balls sent so far finish playing
}

// Pending is the decision the match waits on.
type Pending struct {
	Seq         int                 `json:"seq"`
	Kind        engine.DecisionKind `json:"kind"`
	Innings     int                 `json:"innings"`
	Over        int                 `json:"over"`
	Ball        int                 `json:"ball"`  // legal balls bowled in the over so far
	Sides       []string            `json:"sides"` // players who must answer: never the bot, never a handed side, never empty
	Bowler      string              `json:"bowler,omitempty"`
	NextBowlers []string            `json:"nextBowlers,omitempty"`
	Batters     []string            `json:"batters,omitempty"`
}

// Answer is one side's answer to the open decision.
type Answer struct {
	Side   string           `json:"side"`
	Call   *engine.SideCall `json:"call,omitempty"`   // over decision; nil = captain decides
	Batter string           `json:"batter,omitempty"` // next_batter; "" = next in order
	Review *bool            `json:"review,omitempty"` // review; a player's yes or no
	Source string           `json:"source"`           // "player" | "captain" | "timeout" | "idle" | "missed" | "finish" | "bot"
}

// CallRecord is one side's answer to one decision, as played.
type CallRecord struct {
	Seq     int                 `json:"seq"`
	Side    string              `json:"side"`
	Kind    engine.DecisionKind `json:"kind"`
	Call    *engine.SideCall    `json:"call,omitempty"`
	Batter  string              `json:"batter,omitempty"`
	Review  *bool               `json:"review,omitempty"` // review: whether the call was sent upstairs
	Source  string              `json:"source"`
	Auto    bool                `json:"auto"`              // made without the player choosing
	BotRead bool                `json:"botRead,omitempty"` // the bot read the other side's call this over
}

// OverRef names an over of the match.
type OverRef struct {
	Innings int `json:"innings"`
	Over    int `json:"over"`
}

// MissedInARow is how many calls a player-vs-player side may miss in a row
// before the rest of its calls go to its captain. A missed review doesn't
// count: its time is short, and the umpire's call simply stands.
const MissedInARow = 2

// Reveal is what both captains chose for an over, shown once it starts.
type Reveal struct {
	Innings int             `json:"innings"`
	Over    int             `json:"over"`
	Call    engine.OverCall `json:"call"`
	Bowler  string          `json:"bowler"`
	BotRead bool            `json:"botRead,omitempty"`
}

// Step is what one resolution played.
type Step struct {
	Balls   []engine.BallEvent `json:"balls"`
	HomeWin []float64          `json:"homeWin"`
	Calls   []CallRecord       `json:"calls"`
	Reveals []Reveal           `json:"reveals"`
}

var (
	ErrStaleCall   = errors.New("that call is no longer open")
	ErrNotYourCall = errors.New("it's not your call")
)

var autoSources = map[string]bool{"captain": true, "timeout": true, "idle": true, "missed": true}

// NewLive settles the toss and plays to the first decision a player must
// make. bot is the bot's side ("away") or "" in PvP.
func NewLive(seed int64, home, away engine.Lineup, bot string) (*LiveState, Step, error) {
	home.Tactics, away.Tactics = engine.Tactics{}, engine.Tactics{}
	fi, st, err := engine.StartFirstInnings(seed, home, away, engine.TossResult{})
	if err != nil {
		return nil, Step{}, err
	}
	st.ReviewDecisions = true
	l := &LiveState{Seq: 1, Home: home, Away: away, Bot: bot, First: &fi, Inn: st,
		Handed: map[string]string{}, Missed: map[string]int{}}
	var step Step
	if err := l.playOn(&step, nil); err != nil {
		return nil, Step{}, err
	}
	return l, step, nil
}

// lineups are the batting and bowling sides of the innings under way.
func (l *LiveState) lineups() (engine.Lineup, engine.Lineup) {
	if l.Inn.BatSide == "home" {
		return l.Home, l.Away
	}
	return l.Away, l.Home
}

func (l *LiveState) handed(side string) bool { return l.Handed[side] != "" }

// Check reports whether a is a valid answer to the open decision seq,
// without changing anything.
func (l *LiveState) Check(seq int, a Answer) error {
	p := l.Pending
	if p == nil || seq != p.Seq {
		return ErrStaleCall
	}
	if !slices.Contains(p.Sides, a.Side) {
		return ErrNotYourCall
	}
	switch {
	case a.Source == "player" && l.handed(a.Side):
		return ErrNotYourCall
	case a.Source == "player":
	case autoSources[a.Source] || a.Source == "finish":
		if a.Call != nil || a.Batter != "" || a.Review != nil {
			return errors.New("a call left to the captain carries no choices")
		}
		return nil
	default:
		return fmt.Errorf("%q is not a source of calls", a.Source)
	}
	if p.Kind == engine.DecisionReview {
		switch {
		case a.Call != nil || a.Batter != "":
			return errors.New("decide on the review first")
		case a.Review == nil:
			return errors.New("say whether to review the call")
		}
		return nil
	}
	if a.Review != nil {
		return errors.New("there's no call to review")
	}
	if p.Kind == engine.DecisionNextBatter {
		switch {
		case a.Call != nil:
			return errors.New("pick the next batter, not an over call")
		case a.Batter != "" && !slices.Contains(p.Batters, a.Batter):
			return fmt.Errorf("%s can't bat next", a.Batter)
		}
		return nil
	}
	if a.Batter != "" {
		return errors.New("there's no batter to pick at an over call")
	}
	if a.Call == nil {
		return nil
	}
	bat, bowl := l.lineups()
	return l.Inn.CheckCall(bat, bowl, l.input(a.Side, a.Call, nil))
}

// input puts one side's call in its place in an over's input; other is the
// other side's (or nil).
func (l *LiveState) input(side string, call, other *engine.SideCall) engine.OverInput {
	if side == l.Inn.BatSide {
		return engine.OverInput{Bat: call, Bowl: other}
	}
	return engine.OverInput{Bat: other, Bowl: call}
}

// Resolve plays the open decision seq with answers (one per side in
// Pending.Sides, by side; a handed side's is its captain's), then plays on
// until a player must decide or the innings ends. On any error the state
// is left exactly as it was.
func (l *LiveState) Resolve(seq int, answers map[string]Answer) (Step, error) {
	p := l.Pending
	if p == nil || seq != p.Seq {
		return Step{}, ErrStaleCall
	}
	for side, a := range answers {
		if a.Side != side || !slices.Contains(p.Sides, side) {
			return Step{}, ErrNotYourCall
		}
	}
	for _, side := range p.Sides {
		if l.handed(side) {
			continue
		}
		a, ok := answers[side]
		if !ok {
			return Step{}, fmt.Errorf("waiting for %s's call", side)
		}
		if err := l.Check(seq, a); err != nil {
			return Step{}, err
		}
	}
	next, err := l.clone()
	if err != nil {
		return Step{}, err
	}
	var step Step
	if err := next.playOn(&step, answers); err != nil {
		return Step{}, err
	}
	*l = *next
	return step, nil
}

func (l *LiveState) clone() (*LiveState, error) {
	b, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	var out LiveState
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Handed == nil {
		out.Handed = map[string]string{}
	}
	if out.Missed == nil {
		out.Missed = map[string]int{}
	}
	return &out, nil
}

// answerFor is side's answer at the decision being resolved: a handed
// side's captain, the bot, or the answer given.
func (l *LiveState) answerFor(side string, given map[string]Answer) (Answer, bool) {
	switch {
	case side == l.Bot:
		return Answer{Side: side, Source: "bot"}, true
	case l.handed(side):
		return Answer{Side: side, Source: l.Handed[side]}, true
	}
	a, ok := given[side]
	return a, ok
}

// playOn plays from the open decision (answered by given, nil when there
// is none yet) until a player must decide or the innings ends.
func (l *LiveState) playOn(step *Step, given map[string]Answer) error {
	bat, bowl := l.lineups()
	for !l.Inn.Done() {
		d := l.Inn.Pending(bat, bowl)
		if d == nil { // resuming an over after a new batter or a review
			if err := l.play(step, bat, bowl, engine.OverInput{}); err != nil {
				return err
			}
			continue
		}
		sides := []string{d.Side}
		if d.Kind == engine.DecisionOver {
			sides = []string{"home", "away"}
		}
		answers := map[string]Answer{}
		var waiting []string
		for _, side := range sides {
			a, ok := l.answerFor(side, given)
			if !ok {
				waiting = append(waiting, side)
				continue
			}
			answers[side] = a
		}
		if len(waiting) > 0 {
			l.Pending = l.pending(d, waiting)
			return nil
		}
		if err := l.decide(step, d, bat, bowl, answers); err != nil {
			return err
		}
		given = nil
		l.Seq++
	}
	l.Pending = nil
	return nil
}

func (l *LiveState) pending(d *engine.Decision, sides []string) *Pending {
	p := &Pending{Seq: l.Seq, Kind: d.Kind, Innings: l.Inn.Innings, Over: d.Over, Sides: sides,
		Batters: d.Options, Bowler: d.Bowler, NextBowlers: d.NextBowlers}
	if l.Inn.Mid != nil {
		p.Ball = l.Inn.Mid.Legal
	}
	return p
}

// CloseCall is a copy of the close call the match waits on, nil when it
// isn't waiting on a review.
func (l *LiveState) CloseCall() *engine.ReviewPrompt {
	if l.Pending == nil || l.Pending.Kind != engine.DecisionReview || l.Inn.Mid == nil || l.Inn.Mid.Pending == nil {
		return nil
	}
	c := *l.Inn.Mid.Pending
	return &c
}

// decide plays one decision with every side's answer.
func (l *LiveState) decide(step *Step, d *engine.Decision, bat, bowl engine.Lineup, answers map[string]Answer) error {
	record := func(a Answer, read bool) {
		step.Calls = append(step.Calls, CallRecord{Seq: l.Seq, Side: a.Side, Kind: d.Kind, Call: a.Call, Batter: a.Batter, Review: a.Review,
			Source: a.Source, Auto: autoSources[a.Source], BotRead: read})
		switch {
		case a.Source == "timeout" && d.Kind != engine.DecisionReview:
			if l.Missed[a.Side]++; l.Missed[a.Side] >= MissedInARow {
				l.Handed[a.Side] = "missed"
			}
		case a.Source == "player" || a.Source == "captain":
			l.Missed[a.Side] = 0
		}
	}
	if d.Kind == engine.DecisionNextBatter {
		a := answers[l.Inn.BatSide]
		if err := l.Inn.SetNextBatter(bat, a.Batter); err != nil {
			return err
		}
		record(a, false)
		return nil
	}
	if d.Kind == engine.DecisionReview {
		a := answers[d.Side]
		review := false // nobody answered in time: the umpire's call stands
		switch a.Source {
		case "player":
			review = *a.Review
		case "timeout":
		default: // the bot, or a side's captain
			review = l.Inn.AutoReview(bat, bowl)
		}
		if err := l.Inn.SetReview(bat, bowl, review); err != nil {
			return err
		}
		a.Review = &review
		record(a, false)
		return nil
	}

	read := false
	if l.Bot != "" {
		player := map[string]string{"home": "away", "away": "home"}[l.Bot]
		role := "bowl"
		if l.Inn.BatSide == l.Bot {
			role = "bat"
		}
		call, ok := l.Inn.BotCall(bat, bowl, role, l.readable(answers[player], role))
		a := answers[l.Bot]
		a.Call, read = call, ok
		answers[l.Bot] = a
	}
	batAns, bowlAns := answers[l.Inn.BatSide], answers[l.Inn.BowlSide]
	in := engine.OverInput{Bat: batAns.Call, Bowl: bowlAns.Call}
	bowler := d.Bowler
	if err := l.play(step, bat, bowl, in); err != nil {
		return err
	}
	record(batAns, read && l.Inn.BatSide == l.Bot)
	record(bowlAns, read && l.Inn.BowlSide == l.Bot)
	step.Reveals = append(step.Reveals, Reveal{Innings: l.Inn.Innings, Over: d.Over,
		Call: l.Inn.Calls[len(l.Inn.Calls)-1], Bowler: bowler, BotRead: read})
	if read {
		l.Reads = append(l.Reads, OverRef{Innings: l.Inn.Innings, Over: d.Over})
	}
	return nil
}

// readable reports whether the bot may read the player's answer: a call
// the player left to the captain (not after Finish the match), or one that
// leaves the part the bot reads to the captain. role is the bot's.
func (l *LiveState) readable(a Answer, role string) bool {
	switch a.Source {
	case "captain", "idle":
		return true
	case "player":
		if a.Call == nil {
			return true
		}
		if role == "bowl" { // the bot reads the batting side's approach
			return a.Call.Approach == ""
		}
		return a.Call.Field == ""
	}
	return false
}

// play plays on from a stop and keeps the balls and home's win chance
// after each.
func (l *LiveState) play(step *Step, bat, bowl engine.Lineup, in engine.OverInput) error {
	model := engine.NewWinModel(l.Inn, bat, bowl)
	balls, err := l.Inn.Play(bat, bowl, in)
	if err != nil {
		return err
	}
	win := model.AfterEach(balls)
	if l.Inn.BatSide != "home" {
		for i := range win {
			win[i] = 1 - win[i]
		}
	}
	l.Balls = append(l.Balls, balls...)
	l.HomeWin = append(l.HomeWin, win...)
	step.Balls = append(step.Balls, balls...)
	step.HomeWin = append(step.HomeWin, win...)
	return nil
}

// Hand gives side's remaining calls to its captain, for reason "finish",
// "missed" or "idle". The open decision still lists the side; Resolve
// answers for it.
func (l *LiveState) Hand(side, reason string) {
	if side != "home" && side != "away" || side == l.Bot {
		return
	}
	if l.Handed == nil {
		l.Handed = map[string]string{}
	}
	if l.Handed[side] == "" { // the first reason stands: "finish" keeps the bot from reading
		l.Handed[side] = reason
	}
}

// CanFinish reports whether the result is settled enough to offer Finish
// the match.
func (l *LiveState) CanFinish() bool {
	return len(l.HomeWin) > 0 && engine.Settled(l.HomeWin[len(l.HomeWin)-1])
}

// CloseFirst records the finished first innings.
func (l *LiveState) CloseFirst() engine.FirstInnings {
	bat, bowl := l.lineups()
	l.First.Close(l.Inn, bat, bowl, l.Balls)
	return *l.First
}

// StartSecond opens the chase with the lineups as the break left them
// (new batting order, new bowling plan) and plays to the first decision a
// player must make.
func (l *LiveState) StartSecond(seed int64, home, away engine.Lineup, homeCall, awayCall engine.BreakCall) (Step, error) {
	home.Tactics, away.Tactics = engine.Tactics{}, engine.Tactics{}
	st, err := engine.StartSecondInnings(seed, home, away, *l.First, homeCall, awayCall)
	if err != nil {
		return Step{}, err
	}
	st.ReviewDecisions = true
	l.Home, l.Away, l.Inn, l.Balls, l.Pending = home, away, st, nil, nil
	var step Step
	if err := l.playOn(&step, nil); err != nil {
		return Step{}, err
	}
	return step, nil
}

// Result is the result of a match whose chase is over.
func (l *LiveState) Result(homeCall, awayCall engine.BreakCall) engine.MatchResult {
	return engine.CloseMatch(l.Home, l.Away, *l.First, l.Inn, l.Balls, homeCall, awayCall)
}
