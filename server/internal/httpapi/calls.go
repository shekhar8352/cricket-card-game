package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// callStatus is the HTTP status for a refused call: 409 when the call is
// no longer open, 403 when the match isn't the user's, else 400.
func callStatus(err error) int {
	switch {
	case errors.Is(err, match.ErrStaleCall):
		return http.StatusConflict
	case errors.Is(err, match.ErrNotYourMatch):
		return http.StatusForbidden
	}
	return http.StatusBadRequest
}

func (s *Server) submitCall(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "bad id", 400)
		return
	}
	var req match.CallReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	u := userFrom(r)
	if err := s.Match.SubmitCall(r.Context(), u, id, req); err != nil {
		http.Error(w, err.Error(), callStatus(err))
		return
	}
	m, _ := s.Store.MatchByID(r.Context(), id)
	writeJSON(w, 200, s.matchDTO(r.Context(), m, u, true))
}

func (s *Server) finishMatch(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "bad id", 400)
		return
	}
	u := userFrom(r)
	if err := s.Match.FinishByCaptain(r.Context(), u, id); err != nil {
		http.Error(w, err.Error(), callStatus(err))
		return
	}
	m, _ := s.Store.MatchByID(r.Context(), id)
	writeJSON(w, 200, s.matchDTO(r.Context(), m, u, true))
}

// liveOf is the saved state of a match played on calls, or nil.
func liveOf(m store.MatchRow) *match.LiveState {
	if !match.UsesCalls(m) || len(m.State) == 0 {
		return nil
	}
	var l match.LiveState
	if json.Unmarshal(m.State, &l) != nil {
		return nil
	}
	return &l
}

var (
	approachOptions = []engine.Approach{engine.ApproachDefend, engine.ApproachBalanced, engine.ApproachAttack}
	fieldOptions    = []engine.FieldPlan{engine.FieldDefend, engine.FieldBalanced, engine.FieldAttack}
)

// liveFields is everything a match played on calls adds to its response: the
// open call (with the odds preview if odds is set), home's win chance after
// every ball, both hands, reviews left, momentum, and whether the viewer may
// hand the rest to their captain. live is nil for an older match.
func liveFields(m store.MatchRow, live *match.LiveState, calls []store.CallRow, viewer store.User, odds bool) map[string]any {
	side := match.SideOf(m, viewer.ID)
	out := map[string]any{
		"flowVersion":  m.FlowVersion,
		"pending":      pendingDTO(m, live, calls, viewer, odds),
		"canFinish":    live != nil && m.Status == match.StatusAwaitingCall && side != "" && live.Handed[side] == "" && live.CanFinish(),
		"captainPlays": captainPlays(m, live, viewer),
	}
	if live != nil {
		out["homeWin"] = live.HomeWin
		out["botReads"] = append([]match.OverRef{}, live.Reads...)
		out["hands"] = handsDTO(live)
		out["reviewsLeft"] = reviewsLeftDTO(live)
		out["momentum"] = momentumDTO(live)
	}
	return out
}

// pendingDTO is the open decision as the viewer sees it: when it's due,
// whether each side has answered, the viewer's own options, captain's call
// and odds, and at a review the close call, which both players see. It never
// carries the other side's call, options or captain's call. nil unless the
// match waits on a call and the viewer plays in it.
func pendingDTO(m store.MatchRow, live *match.LiveState, calls []store.CallRow, viewer store.User, odds bool) map[string]any {
	side := match.SideOf(m, viewer.ID)
	if live == nil || live.Pending == nil || m.Status != match.StatusAwaitingCall || side == "" {
		return nil
	}
	p := live.Pending
	other := map[string]string{"home": "away", "away": "home"}[side]
	has := map[string]bool{}
	for _, c := range calls {
		if c.Seq == p.Seq {
			has[c.Side] = true
		}
	}
	mine := slices.Contains(p.Sides, side) && live.Handed[side] == ""
	theirsDone := !slices.Contains(p.Sides, other) || live.Handed[other] != "" || has[other]
	dto := map[string]any{
		"seq": p.Seq, "kind": p.Kind, "innings": p.Innings, "over": p.Over, "ball": p.Ball,
		"deadline": m.CallDeadline, "yourTurn": mine && !has[side], "answered": has[side], "opponentAnswered": theirsDone,
	}
	if p.Kind == engine.DecisionReview {
		if c := live.CloseCall(); c != nil {
			dto["review"] = map[string]any{"side": c.Side, "ball": c.Ball, "kind": c.Kind, "onFieldOut": c.OnFieldOut, "cue": c.Cue}
		}
		return dto
	}
	if p.Kind == engine.DecisionNextBatter {
		if side == live.Inn.BatSide {
			dto["batters"] = p.Batters
		}
		return dto
	}
	bat, bowl := live.Home, live.Away
	if live.Inn.BatSide == "away" {
		bat, bowl = bowl, bat
	}
	batStroke, bowlStroke := live.Inn.StrokeOptions(bat, bowl)
	batCards, bowlCards := live.Inn.CardOptions(bat, bowl)
	dto["bowler"], dto["striker"] = p.Bowler, live.Inn.StrikerID
	if side == live.Inn.BatSide {
		dto["approaches"] = approachOptions
		dto["cards"] = append([]string{}, batCards...)
		dto["captainCall"] = live.Inn.AutoCall(bat, bowl, "bat")
		if batStroke != "" {
			dto["stroke"] = batStroke
		}
	} else {
		dto["fields"] = fieldOptions
		dto["nextBowlers"] = p.NextBowlers
		dto["cards"] = append([]string{}, bowlCards...)
		dto["captainCall"] = live.Inn.AutoCall(bat, bowl, "bowl")
		if bowlStroke != "" {
			dto["stroke"] = bowlStroke
		}
	}
	if odds && dto["yourTurn"] == true {
		dto["odds"] = oddsDTO(m.ID, live.Inn, bat, bowl, side == live.Inn.BatSide, dto["cards"].([]string))
	}
	if m.IsBot {
		dto["botMayRead"] = true
	}
	return dto
}

// cardOdds is the odds preview with one of the viewer's cards played, or
// with none ("").
type cardOdds struct {
	Card string          `json:"card"`
	Grid engine.OddsGrid `json:"grid"`
}

// oddsDTO previews the coming over for one side: with no card, then with
// each card it can play. The other side's card is never counted. A grid that
// can't be worked out is left out: the page still lets the card be played.
func oddsDTO(matchID uuid.UUID, inn *engine.InningsState, bat, bowl engine.Lineup, batting bool, cards []string) []cardOdds {
	var out []cardOdds
	for _, code := range append([]string{""}, cards...) {
		batCard, bowlCard := code, ""
		if !batting {
			batCard, bowlCard = "", code
		}
		g, err := inn.OverOdds(bat, bowl, batCard, bowlCard)
		if err != nil {
			log.Printf("match %s: no odds for over %d with card %q: %v", matchID, inn.Over+1, code, err)
			continue
		}
		out = append(out, cardOdds{Card: code, Grid: g})
	}
	return out
}

// handsDTO is the tactic cards each side still holds this innings. Both
// players see both hands: which cards, not when they'll be played.
func handsDTO(live *match.LiveState) map[string][]string {
	if live == nil || live.Inn == nil {
		return nil
	}
	return map[string][]string{
		"home": append([]string{}, live.Inn.Hands["home"]...),
		"away": append([]string{}, live.Inn.Hands["away"]...),
	}
}

// reviewsLeftDTO says whether each side still has its review this innings.
func reviewsLeftDTO(live *match.LiveState) map[string]bool {
	if live == nil || live.Inn == nil {
		return nil
	}
	return map[string]bool{"home": !live.Inn.ReviewLost["home"], "away": !live.Inn.ReviewLost["away"]}
}

// momentumOver is one finished over on the momentum bar.
type momentumOver struct {
	Innings int    `json:"innings"`
	Over    int    `json:"over"`
	Bar     int    `json:"bar"`     // after the over, home-positive
	WonBy   string `json:"wonBy"`   // "home", "away" or ""
	Charged string `json:"charged"` // the side whose masterstroke it charged, or ""
}

// momentumDTO is the momentum bar now, who holds an extra use of its
// masterstroke, and every finished over of the match, so the page can move
// the bar in step with the balls. The over under way isn't decided yet.
func momentumDTO(live *match.LiveState) map[string]any {
	if live == nil || live.Inn == nil || live.Inn.Mem == nil {
		return nil
	}
	overs := []momentumOver{}
	add := func(innings int, calls []engine.OverCall) {
		for _, c := range calls {
			overs = append(overs, momentumOver{Innings: innings, Over: c.Over, Bar: c.Momentum, WonBy: c.WonBy, Charged: c.Charged})
		}
	}
	if live.Inn.Innings == 1 && live.First != nil {
		add(0, live.First.Innings.Calls)
	}
	calls := live.Inn.Calls
	if live.Inn.Mid != nil && len(calls) > 0 {
		calls = calls[:len(calls)-1]
	}
	add(live.Inn.Innings, calls)
	mem := live.Inn.Mem
	return map[string]any{"bar": mem.Bar, "charged": map[string]bool{"home": mem.Charged["home"], "away": mem.Charged["away"]}, "overs": overs}
}
