package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

type recordsReply struct {
	Boards []struct {
		Key   string
		Top   []map[string]any
		You   map[string]any
		Needs int
	}
	Needed, Counted, Played, Season int
	Filling                         bool
	Seasons                         []int
}

func records(t *testing.T, s *Server, query, token string) (out recordsReply, body string) {
	t.Helper()
	r := send(t, s, "GET", "/records"+query, token, nil)
	want(t, "records"+query, r, 200)
	if err := json.Unmarshal([]byte(r.Body), &out); err != nil {
		t.Fatal(err)
	}
	return out, r.Body
}

// ownSeasons is a server whose seasons began long ago, at a moment of its own, so
// that season 1 holds only the matches one test puts in it.
func ownSeasons(t *testing.T) (*Server, time.Time) {
	start := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(rand.Intn(24*365*25)) * time.Hour)
	return seasonServer(t, start), start
}

// The page says that matches are still being added only while the job has some to
// do. One that can't ever be counted must not keep it saying so.
func TestRecordsFilling(t *testing.T) {
	s, start := ownSeasons(t)
	u, token := player(t, s)
	giveMatch(t, s, u.ID, start, "green", "W", playedMatch(50, 1, 40))
	if _, err := s.Store.Pool.Exec(context.Background(), `DELETE FROM match_sheets WHERE user_id = $1`, u.ID); err != nil {
		t.Fatal(err) // its match has no balls to count again
	}
	if got, _ := records(t, s, "", token); !got.Filling || got.Counted >= got.Played {
		t.Errorf("before the job: filling %v, %d of %d", got.Filling, got.Counted, got.Played)
	}
	f := s.Match.NewSheetFiller()
	for range 1000 {
		if f.Step(context.Background(), 500) {
			break
		}
	}
	if got, _ := records(t, s, "?vs=bots", token); got.Filling || got.Counted >= got.Played { // another question, so not kept
		t.Errorf("after the job: filling %v, %d of %d", got.Filling, got.Counted, got.Played)
	}
}

// playedMatch is a match of 30 balls a side in which Kohli scored runs, a cricketer
// who has left the game took wickets, and the other side made opp.
func playedMatch(runs, wickets, opp int) *stats.Sheet {
	s := called(0, "rohit-sharma")
	s.Bat = [3]stats.Tally{{Runs: runs, Balls: 30, Wickets: 2, Sixes: runs / 20}}
	s.Bowl = [3]stats.Tally{{Runs: opp, Balls: 30, Wickets: wickets}}
	s.Lines = []stats.Line{{PlayerID: "virat-kohli", Bat: &stats.Tally{Runs: runs, Balls: 20}},
		{PlayerID: "left-the-game", Bowl: &stats.Tally{Runs: 7, Balls: 6, Wickets: wickets}}}
	return s
}

func TestRecordsEndpoint(t *testing.T) {
	s, start := ownSeasons(t)
	ctx := context.Background()
	if _, err := s.Store.Pool.Exec(ctx, `INSERT INTO players (id, name, country, role, bat_hand, bowl_type, base_rarity, attrs, traits)
		SELECT 'left-the-game', 'Gone Bowler', country, role, bat_hand, bowl_type, base_rarity, attrs, traits FROM players WHERE id = 'virat-kohli'
		ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	// Twelve players, the last with the lowest figures. The first two are on the rate boards.
	var us []store.User
	var tokens []string
	for i := range 12 {
		u, token := player(t, s)
		us, tokens = append(us, u), append(tokens, token)
		n := 1
		if i < 2 {
			n = stats.RecordMatches
		}
		for j := range n {
			giveMatch(t, s, u.ID, start.Add(time.Duration(i*20+j)*time.Minute), "green", "W", playedMatch(80-i, 2-min(i, 1), 40+i))
		}
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE match_sheets SET bat_first = true WHERE user_id = $1`, us[0].ID); err != nil {
		t.Fatal(err)
	}

	got, body := records(t, s, "?season=1", tokens[11])
	row := func(key string, i int) map[string]any {
		t.Helper()
		for _, b := range got.Boards {
			if b.Key == key && i < 0 {
				return b.You
			} else if b.Key == key && i < len(b.Top) {
				return b.Top[i]
			}
		}
		t.Fatalf("%s has no row %d", key, i)
		return nil
	}
	kohli, gone := map[string]any{"name": "Virat Kohli"}, map[string]any{"name": "Gone Bowler"}
	for key, w := range map[string]map[string]any{
		"total":   {"runs": 80.0, "balls": 0.0, "wickets": 2.0},
		"score":   {"runs": 80.0, "balls": 20.0, "wickets": 0.0, "cricketer": kohli},
		"spell":   {"runs": 7.0, "balls": 0.0, "wickets": 2.0, "cricketer": gone},
		"win":     {"runs": 0.0, "balls": 0.0, "wickets": 0.0, "by": 40.0},
		"runs":    {"runs": 800.0, "balls": 0.0, "wickets": 0.0},
		"wickets": {"runs": 0.0, "balls": 0.0, "wickets": 20.0},
		"sixes":   {"runs": 0.0, "balls": 0.0, "wickets": 0.0, "sixes": 40.0},
		"rate":    {"runs": 800.0, "balls": 300.0, "wickets": 0.0},
		"economy": {"runs": 400.0, "balls": 300.0, "wickets": 0.0},
	} {
		w["place"], w["id"], w["username"], w["me"], w["matches"] = 1.0, us[0].ID.String(), us[0].Username, false, 10.0
		if g, _ := json.Marshal(row(key, 0)); string(g) != string(mustMarshal(t, w)) {
			t.Errorf("%s:\n got %s\nwant %s", key, g, mustMarshal(t, w))
		}
	}
	if len(got.Boards) != 9 {
		t.Errorf("%d boards", len(got.Boards))
	}
	if you := row("total", -1); you["place"] != 12.0 || you["me"] != true || you["runs"] != 69.0 || you["id"] != us[11].ID.String() {
		t.Errorf("your own place: %v", you)
	}
	for _, b := range got.Boards {
		wantNeeds := 0
		if b.Key == "rate" || b.Key == "economy" {
			wantNeeds = 9
		}
		if b.Needs != wantNeeds || len(b.Top) > 10 {
			t.Errorf("%s: needs %d, %d rows", b.Key, b.Needs, len(b.Top))
		}
	}
	if got.Needed != 10 || got.Played == 0 || got.Counted > got.Played {
		t.Errorf("needed %d, %d of %d counted", got.Needed, got.Counted, got.Played)
	}

	// Another player, within the same minute.
	got, _ = records(t, s, "?season=1", tokens[0])
	if row("total", 0)["me"] != true || row("total", 1)["me"] != false || row("total", -1) != nil {
		t.Errorf("as the leader: %v, you %v", row("total", 0), row("total", -1))
	}

	// Nothing about how anybody played, and no way into their matches.
	for _, secret := range []string{"rohit-sharma", "dig_in", "pull_party", "late_charge", "captain", "calls", "tactic", "matchId", "left-the-game"} {
		if strings.Contains(body, secret) {
			t.Errorf("the reply holds %q", secret)
		}
	}
	rows, err := s.Store.Pool.Query(ctx, `SELECT match_id FROM match_sheets WHERE user_id = $1`, us[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body, id.String()) {
			t.Errorf("the reply holds a match id")
		}
	}
}

func TestRecordsFilters(t *testing.T) {
	s, _ := ownSeasons(t)
	u, token := player(t, s)
	_, end := s.Store.Season.Dates(1)
	giveMatch(t, s, u.ID, end.Add(-time.Second), "green", "W", playedMatch(50, 1, 40))
	giveMatch(t, s, u.ID, end, "green", "W", playedMatch(60, 1, 40)) // made as season 2 starts
	runs := func(q string) []float64 {
		out := []float64{}
		got, _ := records(t, s, q, token)
		for _, r := range got.Boards[0].Top {
			if r["me"] == true {
				out = append(out, r["runs"].(float64))
			}
		}
		return out
	}
	for q, want := range map[string][]float64{"?season=1": {50}, "?season=2": {60}, "?season=3": {}, "?season=1&vs=bots": {50}, "?season=1&vs=players": {}} {
		if got := runs(q); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	// The Stats page's other filters mean nothing here.
	if got := runs("?season=1&bat=first&pitch=flat"); !slices.Equal(got, []float64{50}) {
		t.Errorf("with the Stats page's filters: %v", got)
	}
	for _, q := range []string{"season=0", "season=x", "season=99999", "vs=bot"} {
		want(t, q, send(t, s, "GET", "/records?"+q, token, nil), 400)
	}
	want(t, "signed out", send(t, s, "GET", "/records", "", nil), 401)

	got, _ := records(t, s, "", token)
	now, _ := s.Store.Season.At(time.Now())
	page := getJSON(t, s, "/me/splits", token)["seasons"].([]any)
	if got.Season != now.Number || len(got.Seasons) != len(page) || float64(got.Seasons[0]) != page[0] {
		t.Errorf("season %d of %d, the Stats page lists %d", got.Season, len(got.Seasons), len(page))
	}
	before := New(&store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: time.Now().Add(time.Hour)}}, nil, nil, "test-secret")
	if got, body := records(t, before, "", token); got.Season != 0 || !strings.Contains(body, `"seasons":[]`) {
		t.Errorf("before season 1: %d, %v", got.Season, got.Seasons)
	}
}

func TestRecentOneQueryForMany(t *testing.T) {
	var r recent[string, int]
	var loads atomic.Int32
	open := make(chan struct{})
	load := func(context.Context) (int, error) { <-open; return int(loads.Add(1)), nil }
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, err := r.get(context.Background(), "a", load); v != 1 || err != nil {
				t.Errorf("got %d, %v", v, err)
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	close(open)
	wg.Wait()
	if v, _ := r.get(context.Background(), "b", load); v != 2 {
		t.Errorf("another key gave %d", v)
	}
	r.kept["a"].at = time.Now().Add(-keepFor - time.Second)
	if v, _ := r.get(context.Background(), "a", load); v != 3 {
		t.Errorf("a minute later: %d, want it loaded again", v)
	}
}

func TestRecentForgetsFailures(t *testing.T) {
	var r recent[string, int]
	broken := errors.New("no database")
	if _, err := r.get(context.Background(), "a", func(context.Context) (int, error) { return 0, broken }); !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
	if v, err := r.get(context.Background(), "a", func(context.Context) (int, error) { return 7, nil }); v != 7 || err != nil {
		t.Errorf("after a failure: %d, %v", v, err)
	}
}

// Somebody closing the page while it loads doesn't spoil it for those waiting.
func TestRecentOutlivesTheFirstToAsk(t *testing.T) {
	var r recent[string, int]
	started, open := make(chan struct{}), make(chan struct{})
	load := func(ctx context.Context) (int, error) { close(started); <-open; return 5, ctx.Err() }
	first, leave := context.WithCancel(context.Background())
	gone := make(chan error)
	go func() { _, err := r.get(first, "a", load); gone <- err }()
	<-started
	second := make(chan string)
	go func() { v, err := r.get(context.Background(), "a", load); second <- fmt.Sprint(v, err) }()
	leave()
	if err := <-gone; !errors.Is(err, context.Canceled) {
		t.Errorf("the one who left got %v", err)
	}
	close(open)
	if got := <-second; got != "5 <nil>" {
		t.Errorf("the one who stayed got %s", got)
	}
}
