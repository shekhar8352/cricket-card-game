package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// recordsKey is a set of matches to compare players over. It is made from the
// filter as read, not as typed, so there are only a few.
type recordsKey struct {
	from, to int64
	vs       string
}

// comparison is what the boards need, the same for whoever asks.
type comparison struct {
	standings       []stats.Standing
	names           map[string]engine.Card
	counted, played int  // everyone's ranked matches, whatever the filter
	filling         bool // older matches are still being counted
}

// recordRow is a player on a board. Which figures it has depends on the board.
type recordRow struct {
	Place     int        `json:"place"`
	ID        uuid.UUID  `json:"id"`
	Username  string     `json:"username"`
	Me        bool       `json:"me"`
	Matches   int        `json:"matches"`
	Runs      int        `json:"runs"`
	Balls     int        `json:"balls"`
	Wickets   int        `json:"wickets"`
	Sixes     int        `json:"sixes,omitempty"`
	By        int        `json:"by,omitempty"`        // won by this many runs
	Cricketer *cricketer `json:"cricketer,omitempty"` // whose score or spell it was
}

type cricketer struct {
	Name string `json:"name"`
}

type recordBoard struct {
	Key   string      `json:"key"`
	Top   []recordRow `json:"top"`
	You   *recordRow  `json:"you,omitempty"`   // when you have a place outside Top
	Needs int         `json:"needs,omitempty"` // matches you lack for a place by rate
}

// records answers with the boards that compare all players over their ranked
// matches. Every signed-in player may see them, so they say nothing about how
// anyone plays and hold no match ids.
func (s *Server) records(w http.ResponseWriter, r *http.Request) {
	now, q := time.Now(), r.URL.Query()
	filter, err := sheetFilter(url.Values{"season": q["season"], "vs": q["vs"]}, s.Store.Season, now)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	key := recordsKey{from: filter.From.Unix(), to: filter.To.Unix(), vs: q.Get("vs")}
	c, err := s.compared.get(r.Context(), key, func(ctx context.Context) (comparison, error) { return s.compare(ctx, filter) })
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	me := userFrom(r).ID
	latest, _ := s.Store.Season.At(now)
	out := struct {
		Boards  []recordBoard `json:"boards"`
		Needed  int           `json:"needed"` // matches for a place by rate
		Counted int           `json:"counted"`
		Played  int           `json:"played"`
		Filling bool          `json:"filling"` // the rest of played is still being counted
		Season  int           `json:"season"`  // the one running, or 0
		Seasons []int         `json:"seasons"` // so far, newest first
	}{Needed: stats.RecordMatches, Counted: c.counted, Played: c.played, Filling: c.filling, Season: latest.Number, Seasons: s.seasonsSoFar(now)}
	for _, b := range stats.Boards(c.standings, me) {
		board := recordBoard{Key: b.Key, Top: make([]recordRow, len(b.Top)), Needs: b.Needs}
		for i, p := range b.Top {
			board.Top[i] = c.row(b.Key, p, me)
		}
		if b.You != nil {
			you := c.row(b.Key, *b.You, me)
			board.You = &you
		}
		out.Boards = append(out.Boards, board)
	}
	writeJSON(w, 200, out)
}

func (s *Server) compare(ctx context.Context, f store.SheetFilter) (c comparison, err error) {
	filled := s.Match.SheetsFilled() // asked first, so that "filled" means all of it is in the standings
	if c.standings, err = s.Store.Standings(ctx, f); err != nil {
		return c, err
	}
	if c.counted, c.played, err = s.Store.SheetsCounted(ctx); err != nil {
		return c, err
	}
	c.filling = !filled && c.counted < c.played
	var ids []string
	for _, p := range c.standings {
		for _, f := range []*stats.Feat{p.Score, p.Spell} {
			if f != nil {
				ids = append(ids, f.PlayerID)
			}
		}
	}
	c.names, err = s.Store.PlayerNames(ctx, ids)
	return c, err
}

// row is a place on the board called key, with the figures it goes by.
func (c comparison) row(key string, p stats.Place, me uuid.UUID) recordRow {
	s := p.Standing
	r := recordRow{Place: p.Place, ID: s.UserID, Username: s.Username, Me: s.UserID == me, Matches: s.Matches}
	switch key {
	case "total":
		r.Runs, r.Wickets = s.Total.Runs, s.Total.Wickets
	case "score":
		r.Runs, r.Balls, r.Cricketer = s.Score.Runs, s.Score.Balls, &cricketer{c.names[s.Score.PlayerID].Name}
	case "spell":
		r.Wickets, r.Runs, r.Cricketer = s.Spell.Wickets, s.Spell.Runs, &cricketer{c.names[s.Spell.PlayerID].Name}
	case "win":
		r.By = s.Win.By
	case "runs":
		r.Runs = s.Runs
	case "wickets":
		r.Wickets = s.OppWickets
	case "sixes":
		r.Sixes = s.Sixes
	case "rate":
		r.Runs, r.Balls = s.Runs, s.Balls
	case "economy":
		r.Runs, r.Balls = s.OppRuns, s.OppBalls
	}
	return r
}

// keepFor is how long an answer that reads everyone's matches is used again.
const keepFor = time.Minute

// recent keeps slow answers for a minute. Requests for the same one while it
// loads wait for it together. A failure goes to those waiting and isn't kept.
type recent[K comparable, V any] struct {
	mu   sync.Mutex
	kept map[K]*answer[V]
}

type answer[V any] struct {
	done chan struct{} // closed once the rest is set
	at   time.Time     // zero while loading
	v    V
	err  error
}

func (r *recent[K, V]) get(ctx context.Context, key K, load func(context.Context) (V, error)) (V, error) {
	r.mu.Lock()
	a := r.kept[key]
	if a == nil || !a.at.IsZero() && time.Since(a.at) > keepFor {
		a = &answer[V]{done: make(chan struct{})}
		if r.kept == nil {
			r.kept = map[K]*answer[V]{}
		}
		r.kept[key] = a
		// Not ended by the request that happened to come first.
		loading, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		go func() {
			defer cancel()
			v, err := load(loading)
			r.mu.Lock()
			defer r.mu.Unlock()
			a.v, a.err, a.at = v, err, time.Now()
			if err != nil {
				delete(r.kept, key)
			}
			close(a.done)
		}()
	}
	r.mu.Unlock()
	select {
	case <-a.done:
		return a.v, a.err
	case <-ctx.Done():
		var none V
		return none, ctx.Err()
	}
}
