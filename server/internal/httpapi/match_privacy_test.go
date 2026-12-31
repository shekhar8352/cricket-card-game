package httpapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/tournament"
	"nhooyr.io/websocket"
)

// A finished match with one over's calls in it.
const (
	secretCall   = `"approach":"attack"`
	secretResult = `{"winner":"home","innings":[{"battingSide":"home","runs":40,"wickets":2,"balls":30,"calls":[{"over":0,"approach":"attack","field":"defend"}]},{"battingSide":"away","runs":30,"wickets":7,"balls":28}]}`
)

// player signs somebody up and returns them with their token.
func player(t *testing.T, s *Server) (store.User, string) {
	t.Helper()
	name, r := signUp(t, s)
	u, err := s.Store.UserByName(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return u, r.Token
}

// between puts a match between two players in the database.
func between(t *testing.T, s *Server, m store.MatchRow, home, away store.User, result string) store.MatchRow {
	t.Helper()
	ctx := context.Background()
	m.HomeUserID, m.AwayUserID, m.Seed = home.ID, &away.ID, 1
	m, err := s.Store.InsertMatch(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE matches SET result = NULLIF($2, '')::jsonb WHERE id = $1`, m.ID, result); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMatchOnlyForItsPlayers(t *testing.T) {
	s := testServer(t)
	home, homeToken := player(t, s)
	away, awayToken := player(t, s)
	_, stranger := player(t, s)
	m := between(t, s, store.MatchRow{Status: match.StatusComplete}, home, away, secretResult)

	for _, page := range []string{"", "/scorecard"} {
		path := "/matches/" + m.ID.String() + page
		for who, token := range map[string]string{"home": homeToken, "away": awayToken} {
			if r := send(t, s, "GET", path, token, nil); r.Status != 200 || !strings.Contains(strings.ReplaceAll(r.Body, " ", ""), secretCall) {
				t.Errorf("%s opens %q: %d", who, page, r.Status)
			}
		}
		unknown := send(t, s, "GET", "/matches/"+uuid.NewString()+page, stranger, nil)
		got := send(t, s, "GET", path, stranger, nil)
		if got.Status != 404 || got.Body != unknown.Body {
			t.Errorf("a stranger opens %q: %d %.60q, want the same as an unknown match, %q", page, got.Status, got.Body, unknown.Body)
		}
	}
}

// Opening a match can move it on. A stranger's visit must not.
func TestStrangerChangesNothing(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	host, hostToken := player(t, s)
	_, stranger := player(t, s)
	m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: host.ID, Status: match.StatusWaitingRoom, Seed: 1, Mode: "friendly"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE matches SET created_at = now() - interval '1 day' WHERE id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	status := func() string {
		got, err := s.Store.MatchByID(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Status
	}
	send(t, s, "GET", "/matches/"+m.ID.String(), stranger, nil)
	if got := status(); got != match.StatusWaitingRoom {
		t.Errorf("a stranger's visit left the room %s", got)
	}
	send(t, s, "GET", "/matches/"+m.ID.String(), hostToken, nil)
	if got := status(); got == match.StatusWaitingRoom {
		t.Error("the host's visit should close a room this old")
	}
}

func TestTournamentMatchForItsPlayers(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	home, homeToken := player(t, s)
	away, awayToken := player(t, s)
	third, thirdToken := player(t, s)
	tour, err := s.Store.InsertTournament(ctx, store.TournamentRow{Code: strings.ToUpper(uuid.NewString()[:6]), Name: "Cup", HostUserID: home.ID, Status: tournament.StatusLeague})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []store.User{away, third} {
		if _, err := s.Store.Pool.Exec(ctx, `INSERT INTO tournament_players (tournament_id, user_id) VALUES ($1, $2)`, tour.ID, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	m := between(t, s, store.MatchRow{Status: match.StatusComplete, Mode: "tournament", TournamentID: &tour.ID}, home, away, secretResult)
	for who, x := range map[string]struct {
		token string
		want  int
	}{"home": {homeToken, 200}, "away": {awayToken, 200}, "someone else in the tournament": {thirdToken, 404}} {
		if r := send(t, s, "GET", "/matches/"+m.ID.String(), x.token, nil); r.Status != x.want {
			t.Errorf("%s: %d, want %d", who, r.Status, x.want)
		}
	}
}

func TestLiveNeedsAPlayer(t *testing.T) {
	s := testServer(t)
	home, homeToken := player(t, s)
	away, awayToken := player(t, s)
	_, stranger := player(t, s)
	m := between(t, s, store.MatchRow{Status: match.StatusComplete}, home, away, secretResult)
	srv := httptest.NewServer(s.Router())
	defer srv.Close()

	// watch opens the live feed: the status it is refused with, or its first message.
	watch := func(id string, protocols ...string) (int, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c, res, err := websocket.Dial(ctx, srv.URL+"/matches/"+id+"/live", &websocket.DialOptions{Subprotocols: protocols})
		if err != nil {
			if res == nil {
				t.Fatal(err)
			}
			return res.StatusCode, ""
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		if len(protocols) > 0 && c.Subprotocol() != "bearer" {
			t.Errorf("the server answered with the protocol %q; browsers need the one they asked for", c.Subprotocol())
		}
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return 101, strings.ReplaceAll(string(b), " ", "")
	}
	for who, token := range map[string]string{"home": homeToken, "away": awayToken} {
		if code, first := watch(m.ID.String(), "bearer", token); code != 101 || !strings.Contains(first, `"type":"state"`) || !strings.Contains(first, secretCall) {
			t.Errorf("%s: %d %.80s", who, code, first)
		}
	}
	for _, x := range []struct {
		who, id   string
		protocols []string
		want      int
	}{
		{"signed out", m.ID.String(), nil, 401},
		{"no token", m.ID.String(), []string{"bearer"}, 401},
		{"a made-up token", m.ID.String(), []string{"bearer", "a.b.c"}, 401},
		{"a stranger", m.ID.String(), []string{"bearer", stranger}, 404},
		{"an unknown match", uuid.NewString(), []string{"bearer", stranger}, 404},
	} {
		if code, first := watch(x.id, x.protocols...); code != x.want || first != "" {
			t.Errorf("%s: %d %.80s, want %d", x.who, code, first, x.want)
		}
	}
}

// Match ids are for the match's own players: other people's replies have none.
func TestPublicRepliesHaveNoMatchIds(t *testing.T) {
	s := testServer(t)
	home, homeToken := player(t, s)
	_, stranger := player(t, s)
	giveMatch(t, s, home.ID, time.Now(), "green", "W", &stats.Sheet{})
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE matches SET result = $2 WHERE home_user_id = $1`, home.ID, secretResult); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.Store.Pool.QueryRow(context.Background(), `SELECT id::text FROM matches WHERE home_user_id = $1`, home.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.UpsertLineup(context.Background(), store.LineupRow{MatchID: uuid.MustParse(id), UserID: home.ID.String(), CardIDs: []uuid.UUID{}, BattingOrder: []uuid.UUID{}, BowlingPlan: []uuid.UUID{}, Snapshot: []byte("[]")}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/users/" + home.ID.String(), "/users/" + home.ID.String() + "/splits", "/leaderboard"} {
		r := send(t, s, "GET", path, stranger, nil)
		if want(t, path, r, 200); strings.Contains(r.Body, id) || strings.Contains(r.Body, "matchId") {
			t.Errorf("%s gives away a match id: %.300s", path, r.Body)
		}
	}
	// Your own best totals still open their match.
	if r := send(t, s, "GET", "/me/stats", homeToken, nil); !strings.Contains(r.Body, id) {
		t.Errorf("/me/stats has lost the match: %.300s", r.Body)
	}
}
