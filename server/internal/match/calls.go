package match

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// StatusAwaitingCall: a match played on calls is waiting for a player's
// call (an over's calls, the next batter or a review).
const StatusAwaitingCall = "AWAITING_CALL"

// ErrNotYourMatch is a call or request about a match the user isn't in.
var ErrNotYourMatch = errors.New("not your match")

// CallReq is a player's answer to the open decision. Captain leaves it to
// their captain; otherwise the batting side sends its approach, the bowling
// side its field and next bowler, either with its masterstroke and a tactic
// card; at a wicket the batting side sends its next batter, and at a close
// call the side that may review it says yes or no.
type CallReq struct {
	Seq        int    `json:"seq"`
	Captain    bool   `json:"captain"`
	Approach   string `json:"approach"`
	Field      string `json:"field"`
	NextBowler string `json:"nextBowler"`
	Stroke     bool   `json:"stroke"`
	Card       string `json:"card"`
	Batter     string `json:"batter"`
	Review     *bool  `json:"review"` // nil when not said
}

// answer is the request as side's answer to a decision of kind. Everything
// sent is passed on, so a part the side doesn't own is refused by Check.
func (r CallReq) answer(side string, kind engine.DecisionKind) Answer {
	if r.Captain {
		return Answer{Side: side, Source: "captain"}
	}
	a := Answer{Side: side, Source: "player", Batter: r.Batter, Review: r.Review}
	call := engine.SideCall{Approach: engine.Approach(r.Approach), Field: engine.FieldPlan(r.Field),
		NextBowler: r.NextBowler, Stroke: r.Stroke, Card: r.Card}
	if kind == engine.DecisionOver || call != (engine.SideCall{}) {
		a.Call = &call
	}
	return a
}

// callPayload is what a match_calls row keeps of an answer.
type callPayload struct {
	Call    *engine.SideCall `json:"call,omitempty"`
	Batter  string           `json:"batter,omitempty"`
	Review  *bool            `json:"review,omitempty"`
	Source  string           `json:"source"`
	BotRead bool             `json:"botRead,omitempty"`
}

func callRow(matchID uuid.UUID, c CallRecord) store.CallRow {
	return store.CallRow{MatchID: matchID, Seq: c.Seq, Side: c.Side, Kind: string(c.Kind), Auto: c.Auto,
		Payload: mustJSON(callPayload{Call: c.Call, Batter: c.Batter, Review: c.Review, Source: c.Source, BotRead: c.BotRead})}
}

func answerRecord(seq int, kind engine.DecisionKind, a Answer) CallRecord {
	return CallRecord{Seq: seq, Side: a.Side, Kind: kind, Call: a.Call, Batter: a.Batter, Review: a.Review, Source: a.Source, Auto: autoSources[a.Source]}
}

func liveOf(m store.MatchRow) (*LiveState, error) {
	var l LiveState
	if err := json.Unmarshal(m.State, &l); err != nil {
		return nil, fmt.Errorf("match %s state: %w", m.ID, err)
	}
	if l.Handed == nil {
		l.Handed = map[string]string{}
	}
	if l.Missed == nil {
		l.Missed = map[string]int{}
	}
	return &l, nil
}

// SubmitCall records a player's answer to the open decision and plays on
// once every side has answered.
func (s *Service) SubmitCall(ctx context.Context, user store.User, matchID uuid.UUID, req CallReq) error {
	m, err := s.Store.MatchByID(ctx, matchID)
	if err != nil {
		return err
	}
	side := SideOf(m, user.ID)
	if side == "" {
		return ErrNotYourMatch
	}
	if !UsesCalls(m) || m.Status != StatusAwaitingCall {
		return ErrStaleCall
	}
	live, err := liveOf(m)
	if err != nil {
		return err
	}
	if live.Pending == nil {
		return ErrStaleCall
	}
	a := req.answer(side, live.Pending.Kind)
	if err := live.Check(req.Seq, a); err != nil {
		return err
	}
	isNew, err := s.Store.InsertCall(ctx, callRow(m.ID, answerRecord(req.Seq, live.Pending.Kind, a)))
	if err != nil {
		return err
	}
	if !isNew {
		// A row from an earlier try that failed before playing: play it now.
		if err := s.tryResolve(ctx, m.ID); err != nil {
			return err
		}
		return errors.New("you've already made this call")
	}
	return s.tryResolve(ctx, m.ID)
}

// FinishByCaptain hands the rest of the user's calls to their captain once
// the result is settled, and plays on.
func (s *Service) FinishByCaptain(ctx context.Context, user store.User, matchID uuid.UUID) error {
	m, err := s.Store.MatchByID(ctx, matchID)
	if err != nil {
		return err
	}
	side := SideOf(m, user.ID)
	if side == "" {
		return ErrNotYourMatch
	}
	if !UsesCalls(m) || m.Status != StatusAwaitingCall {
		return errors.New("there's no match to finish right now")
	}
	live, err := liveOf(m)
	if err != nil {
		return err
	}
	if live.handed(side) {
		return errors.New("your captain already has your calls")
	}
	if !live.CanFinish() {
		return errors.New("the result isn't settled yet")
	}
	return s.handSide(ctx, m.ID, side, "finish")
}

// handSide gives side's remaining calls to its captain for reason, records
// its answer to the open decision, and plays on.
func (s *Service) handSide(ctx context.Context, matchID uuid.UUID, side, reason string) error {
	ctx = context.WithoutCancel(ctx) // once locked, finish even if the caller goes away
	won, err := s.Store.TransitionStatus(ctx, matchID, StatusAwaitingCall, StatusSimulating)
	if err != nil {
		return err
	}
	if !won {
		return ErrStaleCall // the match is playing on; try again at the next call
	}
	m, err := s.Store.MatchByID(ctx, matchID)
	if err != nil {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	live, err := liveOf(m)
	if err != nil || live.Pending == nil {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	live.Hand(side, reason)
	m.State, m.Status = mustJSON(live), StatusAwaitingCall
	if err := s.Store.UpdateMatch(ctx, m); err != nil {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	if p := live.Pending; slices.Contains(p.Sides, side) {
		if _, err := s.Store.InsertCall(ctx, callRow(m.ID, answerRecord(p.Seq, p.Kind, Answer{Side: side, Source: reason}))); err != nil {
			return err
		}
	}
	return s.tryResolve(ctx, matchID)
}

func (s *Service) release(ctx context.Context, matchID uuid.UUID, to string) {
	if _, err := s.Store.TransitionStatus(context.WithoutCancel(ctx), matchID, StatusSimulating, to); err != nil {
		log.Printf("match %s: back to %s: %v", matchID, to, err)
	}
}

// errKeepLock marks a failure that its caller must not undo by putting the
// match back: the match had already moved on to a later stage, or its
// result had started paying out, so playing the decision again would play
// or pay twice. The match stays locked.
var errKeepLock = errors.New("the match had moved on")

func keepLock(err error) error {
	if err == nil || errors.Is(err, errKeepLock) {
		return err
	}
	return fmt.Errorf("%w: %w", errKeepLock, err)
}

// releaseUnlessKept puts the match back to `to` after err, unless err says
// to keep it locked.
func (s *Service) releaseUnlessKept(ctx context.Context, matchID uuid.UUID, to string, err error) {
	if errors.Is(err, errKeepLock) {
		log.Printf("match %s: kept locked after: %v", matchID, err)
		return
	}
	s.release(ctx, matchID, to)
}

// answersFor is every side's answer to the open decision so far, and
// whether they cover it (a handed side's captain answers for it).
func (s *Service) answersFor(ctx context.Context, m store.MatchRow, live *LiveState) (map[string]Answer, bool, error) {
	p := live.Pending
	if p == nil {
		return nil, false, nil
	}
	rows, err := s.Store.CallsFor(ctx, m.ID, p.Seq)
	if err != nil {
		return nil, false, err
	}
	answers := map[string]Answer{}
	for _, r := range rows {
		if !slices.Contains(p.Sides, r.Side) {
			continue
		}
		var c callPayload
		if err := json.Unmarshal(r.Payload, &c); err != nil {
			return nil, false, err
		}
		answers[r.Side] = Answer{Side: r.Side, Call: c.Call, Batter: c.Batter, Review: c.Review, Source: c.Source}
	}
	for _, side := range p.Sides {
		if _, ok := answers[side]; !ok && !live.handed(side) {
			return answers, false, nil
		}
	}
	return answers, true, nil
}

// tryResolve plays the open decision once every side has answered it.
func (s *Service) tryResolve(ctx context.Context, matchID uuid.UUID) error {
	ctx = context.WithoutCancel(ctx) // once locked, finish even if the caller goes away
	m, err := s.Store.MatchByID(ctx, matchID)
	if err != nil || !UsesCalls(m) || m.Status != StatusAwaitingCall {
		return err
	}
	live, err := liveOf(m)
	if err != nil {
		return err
	}
	if _, ok, err := s.answersFor(ctx, m, live); err != nil || !ok {
		return err
	}
	if won, err := s.Store.TransitionStatus(ctx, m.ID, StatusAwaitingCall, StatusSimulating); err != nil || !won {
		return err
	}
	// Read again under the lock: another resolution may have finished in between.
	m, err = s.Store.MatchByID(ctx, matchID)
	if err != nil {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	if live, err = liveOf(m); err != nil {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	answers, ok, err := s.answersFor(ctx, m, live)
	if err != nil || !ok {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	step, err := live.Resolve(live.Pending.Seq, answers)
	if err != nil {
		s.release(ctx, matchID, StatusAwaitingCall)
		return err
	}
	if err := s.afterStep(ctx, m, live, step); err != nil {
		s.releaseUnlessKept(ctx, matchID, StatusAwaitingCall, err)
		return err
	}
	return nil
}

// afterStep saves what a step played, publishes it, and moves the match on:
// to the next call, the innings break, a Super Over or the result. m is
// held in SIMULATING.
func (s *Service) afterStep(ctx context.Context, m store.MatchRow, live *LiveState, step Step) error {
	for _, c := range step.Calls {
		if _, err := s.Store.InsertCall(ctx, callRow(m.ID, c)); err != nil {
			return err
		}
	}
	all := live.Balls
	if live.Inn.Innings > 0 {
		all = append(append([]engine.BallEvent(nil), live.First.Balls...), live.Balls...)
	}
	from := len(all) - len(step.Balls)
	if live.Pending != nil {
		start := playsFrom(m, live, step, time.Now())
		until := playsUntil(live.Pending, step.Balls, start)
		live.PlaysUntil = &until
		m.CallDeadline = CallDeadline(m, live.Pending, step.Balls, start)
	}
	m.State, m.BallLog = mustJSON(live), mustJSON(all)
	if live.Pending != nil {
		m.Status = StatusAwaitingCall
		if err := s.Store.UpdateMatch(ctx, m); err != nil {
			return err
		}
		s.publishStep(ctx, m, live, step, from)
		s.publishCall(ctx, m, live)
		return nil
	}
	if live.Inn.Innings == 0 {
		return s.toBreak(ctx, m, live, step, from)
	}
	return s.toResult(ctx, m, live, step, from)
}

// toBreak pauses at the innings break, as flow 1 does after its first innings.
func (s *Service) toBreak(ctx context.Context, m store.MatchRow, live *LiveState, step Step, from int) error {
	fi := live.CloseFirst()
	now := time.Now()
	m.Status = StatusBreak
	m.Toss, m.BreakState, m.BallLog = mustJSON(fi.Toss), mustJSON(fi), mustJSON(fi.Balls)
	m.State, m.BreakStartedAt = mustJSON(live), &now
	m.CallDeadline = pauseDeadline(m, now, BreakGrace)
	if err := s.Store.UpdateMatch(ctx, m); err != nil {
		return err
	}
	s.publishStep(ctx, m, live, step, from)
	// The match is at the break now: a failure from here on is the break's
	// to retry (ResolveDue does), not the decision's to play again.
	if m.IsBot {
		call := engine.AutoBreakCall(m.Seed, live.Away, fi, "away")
		if err := s.Store.SetBreakDecision(ctx, m.ID, "bot", string(call), nil); err != nil {
			return keepLock(err)
		}
	}
	s.publish(ctx, m, "break")
	for _, side := range []string{"home", "away"} {
		if !live.handed(side) {
			continue
		}
		u, err := s.userOf(ctx, m, side)
		if err != nil {
			return keepLock(err)
		}
		if err := s.SubmitBreak(ctx, u, m.ID, BreakReq{}); err != nil {
			return keepLock(err)
		}
	}
	return keepLock(s.tryResumeAfterBreak(ctx, m.ID))
}

// toResult settles a finished chase: a Super Over on a tie, else the result.
func (s *Service) toResult(ctx context.Context, m store.MatchRow, live *LiveState, step Step, from int) error {
	_, homeL, awayL, err := s.loadSides(ctx, m.ID)
	if err != nil {
		return err
	}
	if homeL == nil || awayL == nil {
		return fmt.Errorf("match %s: a lineup is missing", m.ID)
	}
	res := live.Result(callOf(homeL), callOf(awayL))
	m.CallDeadline = nil
	s.publishStep(ctx, m, live, step, from)
	if res.Winner != "tie" {
		return keepLock(s.finishMatch(ctx, m, res, live.Home, live.Away))
	}
	now := time.Now()
	m.Status = StatusSuperOver
	m.SuperState, m.BallLog, m.SuperStartedAt = mustJSON(res), mustJSON(res.Balls), &now
	m.CallDeadline = pauseDeadline(m, now, SuperOverGrace)
	if err := s.Store.UpdateMatch(ctx, m); err != nil {
		return err
	}
	if m.IsBot {
		if err := s.Store.SetSuperPicks(ctx, m.ID, awayL.UserID, mustJSON(engine.AutoSuperOverPicks(live.Away))); err != nil {
			return keepLock(err)
		}
	}
	s.publish(ctx, m, "super_over")
	for _, side := range []string{"home", "away"} {
		if !live.handed(side) {
			continue
		}
		u, err := s.userOf(ctx, m, side)
		if err != nil {
			return keepLock(err)
		}
		if err := s.SubmitSuperOver(ctx, u, m.ID, engine.SuperOverPicks{}); err != nil {
			return keepLock(err)
		}
	}
	return keepLock(s.tryFinishSuperOver(ctx, m.ID))
}

// resumeOnCalls opens the chase of a match played on calls, with the
// break's orders applied to the lineups snapshotted at the start.
func (s *Service) resumeOnCalls(ctx context.Context, m store.MatchRow, homeL, awayL *store.LineupRow, fi engine.FirstInnings) error {
	live, err := liveOf(m)
	if err != nil {
		return err
	}
	home, away := live.Home, live.Away
	applyBreakOrder(&home, homeL, fi.RoleOf("home"))
	applyBreakOrder(&away, awayL, fi.RoleOf("away"))
	step, err := live.StartSecond(m.Seed, home, away, callOf(homeL), callOf(awayL))
	if err != nil {
		return err
	}
	return s.afterStep(ctx, m, live, step)
}

func (s *Service) userOf(ctx context.Context, m store.MatchRow, side string) (store.User, error) {
	if side == "home" {
		return s.Store.UserByID(ctx, m.HomeUserID)
	}
	if m.AwayUserID == nil {
		return store.User{}, fmt.Errorf("match %s has no away player", m.ID)
	}
	return s.Store.UserByID(ctx, *m.AwayUserID)
}

// ResolveDue acts for sides whose call, break call or Super Over pick is
// past its deadline: a player-vs-player side's call is a missed call (two
// in a row hand it to its captain), a bot match's idle player is handed to
// their captain, and an idle break or Super Over goes to the captain. A
// review nobody answered is only that review missed, in every match.
func (s *Service) ResolveDue(ctx context.Context, m store.MatchRow) error {
	if !UsesCalls(m) || m.CallDeadline == nil || time.Now().Before(*m.CallDeadline) {
		return nil
	}
	switch m.Status {
	case StatusAwaitingCall:
		live, err := liveOf(m)
		if err != nil || live.Pending == nil {
			return err
		}
		answers, _, err := s.answersFor(ctx, m, live)
		if err != nil {
			return err
		}
		if m.IsBot && live.Pending.Kind != engine.DecisionReview {
			if _, ok := answers["home"]; ok || live.handed("home") {
				return s.tryResolve(ctx, m.ID) // answered already: play it
			}
			if err := s.handSide(ctx, m.ID, "home", "idle"); err != nil && !errors.Is(err, ErrStaleCall) {
				return err
			}
			return nil // lost the race to a call being played: the next tick looks again
		}
		p := live.Pending
		for _, side := range p.Sides {
			if _, ok := answers[side]; ok || live.handed(side) {
				continue
			}
			if _, err := s.Store.InsertCall(ctx, callRow(m.ID, answerRecord(p.Seq, p.Kind, Answer{Side: side, Source: "timeout"}))); err != nil {
				return err
			}
		}
		return s.tryResolve(ctx, m.ID)
	case StatusBreak, StatusSuperOver:
		lus, err := s.Store.Lineups(ctx, m.ID)
		if err != nil {
			return err
		}
		for _, side := range []string{"home", "away"} {
			if side == "away" && (m.IsBot || m.AwayUserID == nil) {
				continue
			}
			u, err := s.userOf(ctx, m, side)
			if err != nil {
				return err
			}
			var mine *store.LineupRow
			for i := range lus {
				if lus[i].UserID == u.ID.String() {
					mine = &lus[i]
				}
			}
			if mine == nil {
				continue
			}
			if m.Status == StatusBreak && mine.BreakLocked == nil {
				log.Printf("match %s: %s ran out of time at the break, captain decides", m.ID, u.Username)
				if err := s.SubmitBreak(ctx, u, m.ID, BreakReq{}); err != nil {
					return err
				}
			} else if m.Status == StatusSuperOver && mine.SuperLocked == nil {
				log.Printf("match %s: %s ran out of time to pick, captain decides", m.ID, u.Username)
				if err := s.SubmitSuperOver(ctx, u, m.ID, engine.SuperOverPicks{}); err != nil {
					return err
				}
			}
		}
		// Everyone has decided but the match didn't go on (a failed resume
		// put it back): try again.
		if m.Status == StatusBreak {
			return s.tryResumeAfterBreak(ctx, m.ID)
		}
		return s.tryFinishSuperOver(ctx, m.ID)
	}
	return nil
}

// publishData sends an event with data beside its type, match and status.
func (s *Service) publishData(ctx context.Context, m store.MatchRow, typ string, data map[string]any) {
	if s.Q == nil {
		return
	}
	payload := map[string]any{"type": typ, "matchId": m.ID, "status": m.Status}
	for k, v := range data {
		payload[k] = v
	}
	b, _ := json.Marshal(payload)
	_ = s.Q.Publish(ctx, m.ID, string(b))
}

// publishStep sends what a step played: both captains' calls for each over
// that started, then the balls with home's win chance after each.
func (s *Service) publishStep(ctx context.Context, m store.MatchRow, live *LiveState, step Step, from int) {
	if len(step.Reveals) > 0 {
		s.publishData(ctx, m, "reveal", map[string]any{"reveals": step.Reveals})
	}
	if len(step.Balls) > 0 {
		s.publishData(ctx, m, "balls", map[string]any{"ballLog": json.RawMessage(orNull(m.BallLog)), "homeWin": live.HomeWin, "from": from})
	}
}

// publishCall announces the open decision: who must answer and by when,
// never anyone's call or options.
func (s *Service) publishCall(ctx context.Context, m store.MatchRow, live *LiveState) {
	p := live.Pending
	if p == nil {
		return
	}
	s.publishData(ctx, m, "call", map[string]any{"seq": p.Seq, "kind": p.Kind, "innings": p.Innings, "over": p.Over,
		"ball": p.Ball, "sides": p.Sides, "deadline": m.CallDeadline})
}
