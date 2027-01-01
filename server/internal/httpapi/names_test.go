package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/tournament"
)

// A player who signed up with an email address is shown to others by the part
// before the @, and still sees and signs in with the whole of it.
func TestEmailNamesStayPrivate(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	local := "mail-" + uuid.NewString()[:8]
	address := local + "@example.com"
	r := send(t, s, "POST", "/auth/register", "", fields{"username": address, "password": "first-pass"})
	want(t, "sign up", r, 201)
	mine := r.Token
	me, err := s.Store.UserByName(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	other, theirs := player(t, s)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := s.Store.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(`UPDATE users SET trophies = 90000 WHERE id = $1`, me.ID) // onto the leaderboard
	t.Cleanup(func() { exec(`UPDATE users SET trophies = 0 WHERE id = $1`, me.ID) })
	boards, start := ownSeasons(t)
	giveMatch(t, s, me.ID, start, "green", "W", playedMatch(70, 1, 40))
	var played []string
	for _, pair := range [][2]store.User{{me, other}, {other, me}} { // at home and away
		m := between(t, s, store.MatchRow{Status: match.StatusComplete, Mode: match.ModeRanked}, pair[0], pair[1], secretResult)
		for _, u := range pair {
			if err := s.Store.UpsertLineup(ctx, store.LineupRow{MatchID: m.ID, UserID: u.ID.String(), CardIDs: []uuid.UUID{}, BattingOrder: []uuid.UUID{}, BowlingPlan: []uuid.UUID{}, Snapshot: []byte("[]")}); err != nil {
				t.Fatal(err)
			}
		}
		played = append(played, "/matches/"+m.ID.String())
	}

	// A tournament named for its host, as new ones are and as older ones were.
	var tour struct{ ID, Code, Name string }
	r = send(t, s, "POST", "/tournaments", mine, fields{"name": ""})
	want(t, "new tournament", r, 201)
	if err := json.Unmarshal([]byte(r.Body), &tour); err != nil {
		t.Fatal(err)
	}
	var saved string
	if err := s.Store.Pool.QueryRow(ctx, `SELECT name FROM tournaments WHERE id = $1`, tour.ID).Scan(&saved); err != nil || saved != local+"'s Cup" {
		t.Errorf("the tournament is saved as %q, %v", saved, err)
	}
	want(t, "join", send(t, s, "POST", "/join", theirs, fields{"code": tour.Code}), 200)
	honours, _ := json.Marshal(tournament.Honours{Champion: me.ID, RunnerUp: other.ID, Placings: []uuid.UUID{me.ID, other.ID},
		Awards: []tournament.Award{{Code: "x", UserID: me.ID, Username: address}}})
	exec(`UPDATE tournaments SET name = $2, status = 'COMPLETE', awards = $3 WHERE id = $1`, tour.ID, address+"'s Cup", honours)
	cup := between(t, s, store.MatchRow{Status: match.StatusComplete, Mode: "tournament", TournamentID: ptr(uuid.MustParse(tour.ID))}, me, other, secretResult)

	for _, path := range append(played, "/leaderboard", "/users/"+me.ID.String(), "/users/"+me.ID.String()+"/splits", "/me/stats",
		"/tournaments", "/tournaments/"+tour.ID, "/matches/"+cup.ID.String(), "/matches", "/records?season=1") {
		on := s
		if strings.HasPrefix(path, "/records") {
			on = boards
		}
		r := send(t, on, "GET", path, theirs, nil)
		want(t, path, r, 200)
		if strings.Contains(r.Body, "@example") {
			i := strings.Index(r.Body, "@example")
			t.Errorf("%s shows the address: …%s", path, r.Body[max(0, i-60):i+12])
		}
		if !strings.Contains(r.Body, local) {
			t.Errorf("%s doesn't show %s at all", path, local)
		}
	}

	for _, path := range []string{"/me", "/me/stats"} {
		if r := send(t, s, "GET", path, mine, nil); !strings.Contains(r.Body, `"username":"`+address+`"`) {
			t.Errorf("%s: their own page has lost the whole name: %.300s", path, r.Body)
		}
	}
	if r := signIn(t, s, address, "first-pass"); r.Status != 200 || !strings.Contains(r.Body, address) {
		t.Errorf("sign in with the address: %d", r.Status)
	}
	if r := signIn(t, s, local, "first-pass"); r.Status != 401 {
		t.Errorf("sign in with the part others see: %d, want 401", r.Status)
	}
}

func ptr[T any](v T) *T { return &v }
