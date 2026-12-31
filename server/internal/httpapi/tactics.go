package httpapi

import (
	"net/http"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
)

// myTactics answers with the calls, cards, captains and paths of the signed-in
// player's ranked matches added up, as counts. Tactics are only for their owner:
// there is no such answer about anyone else.
func (s *Server) myTactics(w http.ResponseWriter, r *http.Request) {
	ctx, u := r.Context(), userFrom(r)
	matches, ok := s.playedMatches(w, r, u, time.Now(), stats.SheetVersion)
	if !ok {
		return
	}
	out := struct {
		stats.TacticsSplits
		Counted int `json:"counted"` // of Played, whatever the filter
		Played  int `json:"played"`
	}{TacticsSplits: stats.AddUpTactics(matches)}
	var err error
	if out.Counted, out.Played, err = s.Store.SheetCount(ctx, u.ID, stats.SheetVersion); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ids := make([]string, len(out.Captains))
	for i, c := range out.Captains {
		ids[i] = c.PlayerID
	}
	who, err := s.Store.PlayerNames(ctx, ids)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	for i := range out.Captains {
		out.Captains[i].Name = who[out.Captains[i].PlayerID].Name
	}
	writeJSON(w, 200, out)
}
