package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
)

// seasonStatus is 409 for a player who has to choose their 14 first, and
// otherwise the status given.
func seasonStatus(err error, otherwise int) int {
	var no *match.SeasonRefusal
	if errors.As(err, &no) && no.Stale {
		return 409
	}
	return otherwise
}

// getSeason is all the "Choose your 14" page needs.
func (s *Server) getSeason(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	v, err := s.Match.SeasonFor(r.Context(), u)
	if err != nil {
		log.Printf("season for %s: %v", u.ID, err)
		http.Error(w, "server error", 500)
		return
	}
	writeJSON(w, 200, v)
}

// chooseSquad starts the season for a player. The answer says what happened to
// their cards or, with dryRun, what would.
func (s *Server) chooseSquad(w http.ResponseWriter, r *http.Request) {
	var body struct {
		match.SeasonChoice
		DryRun bool `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	u := userFrom(r)
	out, err := s.Match.ChooseSquad(r.Context(), u, body.SeasonChoice, body.DryRun)
	var no *match.SeasonRefusal
	switch {
	case errors.As(err, &no) && no.Stale:
		http.Error(w, no.Msg, 409)
	case errors.As(err, &no):
		http.Error(w, no.Msg, 400)
	case err != nil:
		log.Printf("season reset for %s: %v", u.ID, err)
		http.Error(w, "Something went wrong. Nothing has changed, so try again", 500)
	default:
		writeJSON(w, 200, out)
	}
}
