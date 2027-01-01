package httpapi

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

func TestSplitsQuery(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	now := start.Add(season.Length + time.Hour) // Season 2
	cal := season.Calendar{Start: start}
	yes, no := true, false
	is := func(got, want *bool) bool {
		return got == nil && want == nil || got != nil && want != nil && *got == *want
	}
	for q, want := range map[string]store.SheetFilter{
		"":                                {},
		"season=&vs=&pitch=&bat=":         {},
		"tab=batting":                     {},
		"season=before":                   {To: start},
		"season=1":                        {From: start, To: start.Add(season.Length)},
		"season=2":                        {From: start.Add(season.Length), To: start.Add(2 * season.Length)},
		"vs=bots":                         {VsBot: &yes},
		"vs=players":                      {VsBot: &no},
		"bat=first":                       {BatFirst: &yes},
		"bat=second":                      {BatFirst: &no},
		"pitch=dusty":                     {Pitch: "dusty"},
		"vs=players&bat=first&pitch=flat": {VsBot: &no, BatFirst: &yes, Pitch: "flat"},
	} {
		v, _ := url.ParseQuery(q)
		got, err := sheetFilter(v, cal, now)
		if err != nil || !got.From.Equal(want.From) || !got.To.Equal(want.To) || got.Pitch != want.Pitch || !is(got.VsBot, want.VsBot) || !is(got.BatFirst, want.BatFirst) {
			t.Errorf("%q: got %+v, %v", q, got, err)
		}
	}
	for _, q := range []string{"season=0", "season=3", "season=-1", "season=x", "season=1.5", "vs=bot", "bat=1", "pitch=mud", "pitch=Green"} {
		v, _ := url.ParseQuery(q)
		if _, err := sheetFilter(v, cal, now); err == nil {
			t.Errorf("%q was accepted", q)
		}
	}
	// Without seasons there is no season to ask for, and everything is before one.
	if got, err := sheetFilter(url.Values{"season": {"before"}}, season.Calendar{}, now); err != nil || !got.To.IsZero() {
		t.Errorf("before, without seasons: %+v, %v", got, err)
	}
	if _, err := sheetFilter(url.Values{"season": {"1"}}, season.Calendar{}, now); err == nil {
		t.Error("season 1 was accepted without seasons")
	}
}

// giveMatch puts a finished ranked match on a player's record, with its sheet
// unless old.
func giveMatch(t *testing.T, s *Server, user uuid.UUID, at time.Time, pitch, outcome string, sheet *stats.Sheet) {
	t.Helper()
	ctx := context.Background()
	m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: user, IsBot: true, Status: "COMPLETE", Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE matches SET created_at = $2, result = '{}' WHERE id = $1`, m.ID, at); err != nil {
		t.Fatal(err)
	}
	if sheet == nil {
		return
	}
	data, _ := json.Marshal(sheet)
	if err := s.Store.SaveSheet(ctx, store.SheetRow{UserID: user, MatchID: m.ID, PlayedAt: at, VsBot: true, Pitch: pitch, Outcome: outcome, Data: data, Marks: sheet.Marks()}); err != nil {
		t.Fatal(err)
	}
}

func TestSplitsEndpoint(t *testing.T) {
	start := time.Now().Add(-season.Length - time.Hour).UTC().Truncate(time.Second) // an hour into Season 2
	s := seasonServer(t, start)
	name, me := signUp(t, s)
	_, other := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}

	got := getJSON(t, s, "/me/splits", me.Token)
	if got["username"] != name || got["counted"] != 0.0 || got["played"] != 0.0 || len(got["cricketers"].([]any)) != 0 || got["total"].(map[string]any)["matches"] != 0.0 {
		t.Errorf("a new player: %v", got)
	}
	if ns := got["seasons"].([]any); len(ns) != 2 || ns[0] != 2.0 || ns[1] != 1.0 {
		t.Errorf("seasons %v, want 2 and 1", ns)
	}

	// A cricketer who has left the catalogue keeps their numbers and name.
	bat := func(player string, runs int) *stats.Sheet {
		x := &stats.Tally{Runs: runs, Balls: 10}
		return &stats.Sheet{Bat: [3]stats.Tally{*x}, BatVs: [2]stats.Tally{*x}, Lines: []stats.Line{{PlayerID: player, Bat: x, VsPace: x}}}
	}
	var retired string
	if err := s.Store.Pool.QueryRow(context.Background(), `INSERT INTO players (id, name, country, role, bat_hand, bowl_type, base_rarity, attrs, traits)
		SELECT 'retired-splits-test', 'Retired Tester', country, role, bat_hand, bowl_type, base_rarity, attrs, traits FROM players LIMIT 1
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name RETURNING id`).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := s.Store.Pool.Exec(context.Background(), `DELETE FROM players WHERE id = $1`, retired); err != nil {
			t.Error(err)
		}
	})
	giveMatch(t, s, u.ID, start.Add(-time.Second), "green", "W", bat(retired, 5))
	giveMatch(t, s, u.ID, start, "green", "L", bat("virat-kohli", 20))
	giveMatch(t, s, u.ID, start.Add(season.Length), "flat", "T", bat("virat-kohli", 300))
	giveMatch(t, s, u.ID, start.Add(-time.Hour), "", "", nil) // not filled in yet

	runs := func(path string) float64 {
		t.Helper()
		got := getJSON(t, s, path, me.Token)
		if got["counted"] != 3.0 || got["played"] != 4.0 {
			t.Errorf("%s: %v of %v counted, want 3 of 4 whatever the filter", path, got["counted"], got["played"])
		}
		n, _ := got["total"].(map[string]any)["bat"].(map[string]any)["r"].(float64)
		return n
	}
	for q, want := range map[string]float64{"": 325, "?season=before": 5, "?season=1": 20, "?season=2": 300, "?pitch=green": 25, "?pitch=green&season=1": 20, "?vs=players": 0, "?bat=second": 325, "?bat=first": 0} {
		if n := runs("/me/splits" + q); n != want {
			t.Errorf("%q: %v runs, want %v", q, n, want)
		}
	}
	names := map[string]bool{}
	for _, c := range getJSON(t, s, "/me/splits", me.Token)["cricketers"].([]any) {
		names[c.(map[string]any)["name"].(string)] = true
	}
	if len(names) != 2 || !names["Retired Tester"] || !names["Virat Kohli"] {
		t.Errorf("names %v", names)
	}

	// Anyone signed in can see them.
	theirs := getJSON(t, s, "/users/"+u.ID.String()+"/splits?season=1", other.Token)
	if theirs["username"] != name || theirs["total"].(map[string]any)["lost"] != 1.0 {
		t.Errorf("from another player: %v", theirs)
	}
	want(t, "a season to come", send(t, s, "GET", "/me/splits?season=3", me.Token, nil), 400)
	want(t, "an unknown pitch", send(t, s, "GET", "/users/"+u.ID.String()+"/splits?pitch=mud", me.Token, nil), 400)
	want(t, "a bad id", send(t, s, "GET", "/users/x/splits", me.Token, nil), 400)
	want(t, "an unknown player", send(t, s, "GET", "/users/"+uuid.NewString()+"/splits", me.Token, nil), 404)
	want(t, "signed out", send(t, s, "GET", "/me/splits", "", nil), 401)
}

func TestSplitsWithoutSeasons(t *testing.T) {
	s := testServer(t)
	_, me := signUp(t, s)
	if ns, ok := getJSON(t, s, "/me/splits", me.Token)["seasons"].([]any); !ok || len(ns) != 0 {
		t.Errorf("seasons %v, want an empty list", ns)
	}
}
