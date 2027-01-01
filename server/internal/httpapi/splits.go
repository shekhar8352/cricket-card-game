package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// sheetFilter reads the Stats page's filters. One left out, or empty, means
// everything.
func sheetFilter(q url.Values, cal season.Calendar, now time.Time) (f store.SheetFilter, err error) {
	either := func(name, yes, no string) (*bool, error) {
		switch v := q.Get(name); v {
		case "":
			return nil, nil
		case yes, no:
			b := v == yes
			return &b, nil
		default:
			return nil, fmt.Errorf("%s must be %s or %s", name, yes, no)
		}
	}
	if f.VsBot, err = either("vs", "bots", "players"); err != nil {
		return f, err
	}
	if f.BatFirst, err = either("bat", "first", "second"); err != nil {
		return f, err
	}
	f.Pitch = q.Get("pitch")
	if f.Pitch != "" && !slices.ContainsFunc(engine.Pitches, func(p engine.PitchDef) bool { return string(p.Code) == f.Pitch }) {
		return f, errors.New("unknown pitch")
	}
	switch v := q.Get("season"); v {
	case "":
	case "before":
		f.To = cal.Start // zero without seasons: every match is before one
	default:
		n, err := strconv.Atoi(v)
		if latest, _ := cal.At(now); err != nil || n < 1 || n > latest.Number {
			return f, errors.New("unknown season")
		}
		f.From, f.To = cal.Dates(n)
	}
	return f, nil
}

func (s *Server) mySplits(w http.ResponseWriter, r *http.Request) { s.splits(w, r, userFrom(r)) }

func (s *Server) userSplits(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "bad id", 400)
		return
	}
	u, err := s.Store.UserByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "player not found", 404)
		return
	} else if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.splits(w, r, u)
}

// playedMatches reads a player's ranked matches that fit the request's filters,
// oldest first, from summaries of version oldest or later. When it can't, it
// answers the request itself and returns false.
func (s *Server) playedMatches(w http.ResponseWriter, r *http.Request, u store.User, now time.Time, oldest int) ([]stats.Played, bool) {
	filter, err := sheetFilter(r.URL.Query(), s.Store.Season, now)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return nil, false
	}
	rows, err := s.Store.Sheets(r.Context(), u.ID, filter, oldest)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return nil, false
	}
	matches := make([]stats.Played, len(rows))
	for i, x := range rows {
		matches[i] = stats.Played{At: x.PlayedAt, VsBot: x.VsBot, BatFirst: x.BatFirst, Pitch: x.Pitch, Outcome: x.Outcome}
		if err := json.Unmarshal(x.Data, &matches[i].Sheet); err != nil {
			http.Error(w, err.Error(), 500)
			return nil, false
		}
	}
	return matches, true
}

// splits answers with a player's ranked matches added up, as counts. Anyone may
// see them, so nothing of the player's tactics belongs here.
func (s *Server) splits(w http.ResponseWriter, r *http.Request, u store.User) {
	ctx, now := r.Context(), time.Now()
	matches, ok := s.playedMatches(w, r, u, now, stats.SheetReadable)
	if !ok {
		return
	}
	var err error
	out := struct {
		stats.Splits
		Username string `json:"username"`
		Counted  int    `json:"counted"` // of Played, whatever the filter
		Played   int    `json:"played"`
		Seasons  []int  `json:"seasons"` // so far, newest first
	}{Splits: stats.AddUp(matches), Username: store.PublicName(u.Username), Seasons: s.seasonsSoFar(now)}
	if out.Counted, out.Played, err = s.Store.SheetCount(ctx, u.ID, stats.SheetReadable); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ids := make([]string, len(out.Cricketers))
	for i, c := range out.Cricketers {
		ids[i] = c.PlayerID
	}
	who, err := s.Store.PlayerNames(ctx, ids)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	for i := range out.Cricketers {
		c := &out.Cricketers[i]
		p := who[c.PlayerID]
		c.Name, c.Country, c.Role = p.Name, p.Country, string(p.Role)
	}
	writeJSON(w, 200, out)
}

// seasonsSoFar lists the seasons that have started, newest first.
func (s *Server) seasonsSoFar(now time.Time) []int {
	out := []int{}
	latest, _ := s.Store.Season.At(now)
	for n := latest.Number; n > 0; n-- {
		out = append(out, n)
	}
	return out
}
