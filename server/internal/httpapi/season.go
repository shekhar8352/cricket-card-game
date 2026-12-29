package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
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

// refuseSeason answers with why a season choice was turned down: 409 if the page
// is out of date, 400 for a rule. Anything else is a fault, logged as what.
func refuseSeason(w http.ResponseWriter, err error, what string, u store.User) {
	var no *match.SeasonRefusal
	switch {
	case errors.As(err, &no) && no.Stale:
		http.Error(w, no.Msg, 409)
	case errors.As(err, &no):
		http.Error(w, no.Msg, 400)
	default:
		log.Printf("%s for %s: %v", what, u.ID, err)
		http.Error(w, "Something went wrong. Nothing has changed, so try again", 500)
	}
}

// getSeason is all the season page needs: the choice of 14, the goals and the
// legends.
func (s *Server) getSeason(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	v, err := s.Match.SeasonFor(r.Context(), u)
	if err != nil {
		log.Printf("season for %s: %v", u.ID, err)
		http.Error(w, "server error", 500)
		return
	}
	toClaim := []map[string]any{}
	for _, c := range v.ToClaim {
		toClaim = append(toClaim, map[string]any{"season": c.Season, "legends": legendCards(c.Legends), "owned": c.Owned})
	}
	writeJSON(w, 200, struct {
		match.SeasonView
		Legends []map[string]any `json:"legends"`
		ToClaim []map[string]any `json:"toClaim"`
	}{v, legendCards(v.Legends), toClaim})
}

// legendCards are retired legends as the cards a player would get. Nobody owns
// these, so their id is the cricketer's.
func legendCards(cs []engine.Card) []map[string]any {
	out := []map[string]any{}
	for _, c := range cs {
		m := mapCard(store.CardRow{PlayerID: c.PlayerID, Rarity: c.Rarity, Level: 1, LevelLimit: engine.LevelCap(c.Rarity), Player: c})
		m["id"] = c.PlayerID
		delete(m, "createdAt")
		out = append(out, m)
	}
	return out
}

// claimLegend gives a player the retired legend they chose for a season's goals.
func (s *Server) claimLegend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Season   int    `json:"season"`
		PlayerID string `json:"playerId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	u := userFrom(r)
	card, err := s.Match.ClaimLegend(r.Context(), u, body.Season, body.PlayerID)
	if err != nil {
		refuseSeason(w, err, "legend", u)
		return
	}
	writeJSON(w, 200, mapCard(card))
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
	if err != nil {
		refuseSeason(w, err, "season reset", u)
		return
	}
	writeJSON(w, 200, out)
}
