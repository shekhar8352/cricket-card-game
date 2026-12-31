package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
)

// called is a match in which the player batted one over for runs.
func called(runs int, captain string) *stats.Sheet {
	x := stats.Tally{Runs: runs, Balls: 6}
	return &stats.Sheet{Bat: [3]stats.Tally{x}, BatVs: [2]stats.Tally{x}, Lines: []stats.Line{{PlayerID: "virat-kohli", Bat: &x, VsPace: &x}},
		Tactics: &stats.Tactics{Captain: captain, CaptainRating: 7, BatPlan: "late_charge", BowlPlan: "captain",
			Trained: []stats.Trained{{Role: "BAT", Path: "technician", Rating: 6}},
			Calls:   []stats.Call{{Bat: true, Mine: "attack", Theirs: "defend", Own: true, Card: "dig_in", Stroke: "pull_party", Tally: x}}}}
}

func TestTacticsEndpoint(t *testing.T) {
	start := time.Now().Add(-season.Length - time.Hour).UTC().Truncate(time.Second) // an hour into Season 2
	s := seasonServer(t, start)
	name, me := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	empty := getJSON(t, s, "/me/tactics", me.Token)
	if empty["matches"] != 0.0 || empty["counted"] != 0.0 || empty["played"] != 0.0 || len(empty["batting"].([]any)) != 0 || len(empty["captains"].([]any)) != 0 {
		t.Errorf("a new player: %v", empty)
	}

	giveMatch(t, s, u.ID, start.Add(-time.Second), "green", "W", called(5, "virat-kohli"))
	giveMatch(t, s, u.ID, start, "green", "L", called(20, "gone-from-the-game"))
	giveMatch(t, s, u.ID, start.Add(season.Length), "flat", "T", called(300, "virat-kohli"))
	giveMatch(t, s, u.ID, start.Add(-time.Hour), "", "", nil) // not filled in yet
	noCalls := called(1, "virat-kohli")
	noCalls.Tactics = nil
	giveMatch(t, s, u.ID, start.Add(-2*time.Hour), "", "W", noCalls)

	for q, want := range map[string][2]float64{ // matches with calls, runs
		"": {3, 325}, "?season=before": {1, 5}, "?season=1": {1, 20}, "?season=2": {1, 300}, "?pitch=green": {2, 25},
		"?pitch=green&season=1": {1, 20}, "?vs=bots": {3, 325}, "?vs=players": {0, 0}, "?bat=second": {3, 325}, "?bat=first": {0, 0},
	} {
		got := getJSON(t, s, "/me/tactics"+q, me.Token)
		runs := 0.0
		for _, x := range got["batting"].([]any) {
			runs += x.(map[string]any)["tally"].(map[string]any)["r"].(float64)
		}
		if got["matches"] != want[0] || runs != want[1] {
			t.Errorf("%q: %v matches and %v runs, want %v", q, got["matches"], runs, want)
		}
		if got["counted"] != 4.0 || got["played"] != 5.0 {
			t.Errorf("%q: %v of %v counted, want 4 of 5 whatever the filter", q, got["counted"], got["played"])
		}
	}
	names := map[string]string{}
	for _, c := range getJSON(t, s, "/me/tactics", me.Token)["captains"].([]any) {
		names[c.(map[string]any)["playerId"].(string)] = c.(map[string]any)["name"].(string)
	}
	if len(names) != 2 || names["virat-kohli"] != "Virat Kohli" || names["gone-from-the-game"] != "" {
		t.Errorf("captains %v", names)
	}
	for _, q := range []string{"season=3", "season=x", "vs=bot", "bat=1", "pitch=mud"} {
		want(t, q, send(t, s, "GET", "/me/tactics?"+q, me.Token, nil), 400)
	}
	want(t, "signed out", send(t, s, "GET", "/me/tactics", "", nil), 401)
}

// Nobody else can see how a player plays.
func TestTacticsArePrivate(t *testing.T) {
	s := testServer(t)
	name, me := signUp(t, s)
	_, other := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	giveMatch(t, s, u.ID, time.Now(), "green", "W", called(5, "rohit-sharma"))
	want(t, "their tactics", send(t, s, "GET", "/users/"+u.ID.String()+"/tactics", other.Token, nil), 404)
	want(t, "another's id", send(t, s, "GET", "/me/tactics/"+u.ID.String(), other.Token, nil), 404)
	for _, q := range []string{"", "?user=" + u.ID.String(), "?id=" + u.ID.String()} {
		if got := getJSON(t, s, "/me/tactics"+q, other.Token); got["matches"] != 0.0 || got["played"] != 0.0 {
			t.Errorf("%q shows another player's matches: %v", q, got)
		}
	}
	if mine := send(t, s, "GET", "/me/tactics", me.Token, nil); !strings.Contains(mine.Body, "rohit-sharma") || !strings.Contains(mine.Body, "dig_in") {
		t.Fatalf("their own page has nothing to hide: %s", mine.Body)
	}
	profile := "/users/" + u.ID.String()
	secrets := []string{"rohit-sharma", "dig_in", "pull_party", "late_charge", "technician"}
	for path, secrets := range map[string][]string{
		profile:             secrets, // their cards have captaincy skills, which are public
		profile + "/splits": append(secrets, "calls", "captain", "tactics", "theirs"),
	} {
		r := send(t, s, "GET", path, other.Token, nil)
		want(t, path, r, 200)
		for _, secret := range secrets {
			if strings.Contains(r.Body, secret) {
				t.Errorf("%s holds %q", path, secret)
			}
		}
	}
}

// After a release that counts more, the page's other tabs go on from the older
// summaries until each match is counted again.
func TestStatsStayWhileCountingAgain(t *testing.T) {
	s := testServer(t)
	name, me := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	giveMatch(t, s, u.ID, at.Add(-time.Hour), "green", "W", called(5, "virat-kohli"))
	giveMatch(t, s, u.ID, at, "flat", "L", called(8, "virat-kohli"))
	before := send(t, s, "GET", "/me/splits", me.Token, nil)
	want(t, "splits", before, 200)
	age := func(user uuid.UUID, version int) {
		if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE match_sheets SET version = $2, data = data - 't' WHERE user_id = $1 AND pitch = 'green'`, user, version); err != nil {
			t.Fatal(err)
		}
	}
	age(u.ID, 1)
	if after := send(t, s, "GET", "/me/splits", me.Token, nil); after.Body != before.Body {
		t.Errorf("the reply changed:\n%s\n%s", before.Body, after.Body)
	}
	if got := getJSON(t, s, "/me/tactics", me.Token); got["matches"] != 1.0 || got["counted"] != 1.0 || got["played"] != 2.0 {
		t.Errorf("tactics: %v matches, %v of %v counted, want 1, 1 of 2", got["matches"], got["counted"], got["played"])
	}
	age(u.ID, 0)
	if got := getJSON(t, s, "/me/splits", me.Token); got["counted"] != 1.0 {
		t.Errorf("a summary too old to read was counted: %v", got["counted"])
	}
}
