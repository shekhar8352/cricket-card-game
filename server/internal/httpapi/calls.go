package httpapi

import (
	"encoding/json"
	"errors"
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

// pendingDTO is the open decision as the viewer sees it: when it's due,
// whether each side has answered, and the viewer's own options and
// captain's call. It never carries the other side's call, options or
// captain's call. nil unless the match waits on a call and the viewer
// plays in it.
func pendingDTO(m store.MatchRow, live *match.LiveState, calls []store.CallRow, viewer store.User) map[string]any {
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
	dto["bowler"], dto["striker"] = p.Bowler, live.Inn.StrikerID
	if side == live.Inn.BatSide {
		dto["approaches"] = approachOptions
		dto["captainCall"] = live.Inn.AutoCall(bat, bowl, "bat")
		if batStroke != "" {
			dto["stroke"] = batStroke
		}
	} else {
		dto["fields"] = fieldOptions
		dto["nextBowlers"] = p.NextBowlers
		dto["captainCall"] = live.Inn.AutoCall(bat, bowl, "bowl")
		if bowlStroke != "" {
			dto["stroke"] = bowlStroke
		}
	}
	if m.IsBot {
		dto["botMayRead"] = true
	}
	return dto
}
