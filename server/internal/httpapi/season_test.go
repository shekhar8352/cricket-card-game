package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// seasonServer is a server an hour into Season 1.
func seasonServer(t *testing.T, start time.Time) *Server {
	t.Helper()
	s := testServer(t)
	return New(&store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: start}}, nil, nil, "test-secret")
}

func listOf(v any) (out []string) {
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestSeasonEndpoint(t *testing.T) {
	start := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	s := seasonServer(t, start)
	name, me := signUp(t, s)
	got := getJSON(t, s, "/season", me.Token)
	if got["owes"] != false || got["now"] == nil || got["suggestion"] != nil {
		t.Errorf("a new account: %v", got)
	}
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE users SET created_at = now() - interval '1 year', training_xp = 90 WHERE username = $1`, name); err != nil {
		t.Fatal(err)
	}
	got = getJSON(t, s, "/season", me.Token)
	now := got["now"].(map[string]any)
	next := now["nextLimit"].(map[string]any)
	if got["owes"] != true || now["number"] != 1.0 || now["week"] != 1.0 || now["levelLimit"] != 4.0 || next["level"] != 6.0 ||
		next["at"] != start.Add(7*24*time.Hour).Format(time.RFC3339) || now["end"] != start.Add(season.Length).Format(time.RFC3339) ||
		got["next"] != nil || got["creditShare"] != 20.0 || got["creditMax"] != 1200.0 || got["trainingXp"] != 90.0 {
		t.Errorf("got %v", got)
	}
	if b, ok := got["barred"].([]any); !ok || len(b) != 0 {
		t.Errorf("barred is %v, want an empty list", got["barred"])
	}
	mine := getJSON(t, s, "/me", me.Token)["season"].(map[string]any)
	if mine["owes"] != true || mine["now"].(map[string]any)["number"] != 1.0 {
		t.Errorf("/me has %v", mine)
	}

	sug := got["suggestion"].(map[string]any)
	cards, keep := listOf(sug["cardIds"]), listOf(sug["keepIds"])
	all := cardIDsOf(t, s, me.Token)
	in := map[string]bool{}
	for _, id := range cards {
		in[id] = true
	}
	lose := []string{}
	for _, id := range all {
		if !in[id] {
			lose = append(lose, id)
		}
	}
	body := map[string]any{"season": 1, "cardIds": cards, "keepIds": keep, "loseIds": lose, "auto": true, "dryRun": true}
	r := send(t, s, "POST", "/season/choose", me.Token, body)
	want(t, "dry run", r, 200)
	var out map[string]any
	if err := json.Unmarshal([]byte(r.Body), &out); err != nil {
		t.Fatal(err)
	}
	if out["xpDropped"] != 90.0 || out["lost"] != float64(len(lose)) || out["kept"] != float64(len(keep)) || out["reset"] != float64(len(cards)-len(keep)) {
		t.Errorf("dry run says %v", out)
	}

	bad := map[string]any{"season": 1, "cardIds": cards[1:], "keepIds": []string{}, "loseIds": append(lose, cards[0])}
	want(t, "a card there is room for", send(t, s, "POST", "/season/choose", me.Token, bad), 400)
	stale := map[string]any{"season": 1, "cardIds": cards[1:], "keepIds": []string{}, "loseIds": lose}
	want(t, "a card missing", send(t, s, "POST", "/season/choose", me.Token, stale), 409)
	want(t, "not JSON for a choice", send(t, s, "POST", "/season/choose", me.Token, "x"), 400)
	want(t, "signed out", send(t, s, "POST", "/season/choose", "", body), 401)

	body["dryRun"] = false
	want(t, "choose", send(t, s, "POST", "/season/choose", me.Token, body), 200)
	want(t, "choose again", send(t, s, "POST", "/season/choose", me.Token, body), 409)
	got = getJSON(t, s, "/season", me.Token)
	if got["owes"] != false || got["suggestion"] != nil {
		t.Errorf("after choosing: %v", got)
	}
	var auto bool
	if err := s.Store.Pool.QueryRow(context.Background(), `SELECT auto FROM user_seasons us JOIN users u ON u.id = us.user_id WHERE username = $1`, name).Scan(&auto); err != nil || !auto {
		t.Errorf("auto %v, %v, want it on record", auto, err)
	}
}

func cardIDsOf(t *testing.T, s *Server, token string) (out []string) {
	t.Helper()
	r := send(t, s, "GET", "/cards", token, nil)
	want(t, "cards", r, 200)
	var cs []map[string]any
	if err := json.Unmarshal([]byte(r.Body), &cs); err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		out = append(out, c["id"].(string))
	}
	return out
}

// Before a season the page can already show what a player would be offered.
func TestSeasonAnnounced(t *testing.T) {
	start := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	s := seasonServer(t, start)
	_, me := signUp(t, s)
	got := getJSON(t, s, "/season", me.Token)
	next, _ := got["next"].(map[string]any)
	if got["now"] != nil || got["owes"] != false || next["number"] != 1.0 || next["startsAt"] != start.Format(time.RFC3339) || got["suggestion"] == nil || got["creditShare"] != 20.0 {
		t.Errorf("got %v", got)
	}
	if mine := getJSON(t, s, "/me", me.Token)["season"].(map[string]any); mine["next"] == nil || mine["now"] != nil {
		t.Errorf("/me has %v", mine)
	}
	want(t, "choosing early", send(t, s, "POST", "/season/choose", me.Token, map[string]any{"season": 1}), 409)
}

func TestSeasonEndpointOff(t *testing.T) {
	s := testServer(t)
	_, me := signUp(t, s)
	for _, got := range []map[string]any{getJSON(t, s, "/season", me.Token), getJSON(t, s, "/me", me.Token)["season"].(map[string]any)} {
		if got["now"] != nil || got["next"] != nil || got["owes"] != false || got["suggestion"] != nil {
			t.Errorf("no seasons, but got %v", got)
		}
	}
	want(t, "choose", send(t, s, "POST", "/season/choose", me.Token, map[string]any{"season": 1}), 409)
}

// A player who owes a choice is told so, whichever way they try to play.
func TestChooseBeforePlaying(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-time.Hour))
	name, me := signUp(t, s)
	_, friend := signUp(t, s) // a new account, which owes nothing
	r := send(t, s, "POST", "/rooms", friend.Token, nil)
	want(t, "a new account's room", r, 201)
	var room map[string]any
	if err := json.Unmarshal([]byte(r.Body), &room); err != nil {
		t.Fatal(err)
	}
	r = send(t, s, "POST", "/matches", me.Token, map[string]any{"mode": "bot"})
	want(t, "a new account's bot match", r, 201)
	var bot map[string]any
	if err := json.Unmarshal([]byte(r.Body), &bot); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE users SET created_at = now() - interval '1 year' WHERE username = $1`, name); err != nil {
		t.Fatal(err)
	}
	code := map[string]any{"code": room["roomCode"]}
	for path, body := range map[string]any{
		"/matches": map[string]any{"mode": "bot"}, "/rooms": nil, "/rooms/join": code, "/join": code,
		"/matches/" + bot["id"].(string) + "/lineup": map[string]any{"cardIds": []string{}},
	} {
		r := send(t, s, "POST", path, me.Token, body)
		want(t, path, r, 409)
		if got := strings.TrimSpace(r.Body); got != "Choose your 14 for Season 1 first" {
			t.Errorf("%s says %q", path, got)
		}
	}
	want(t, "ranked against a player", send(t, s, "POST", "/matches", me.Token, map[string]any{"mode": "pvp"}), 409)
}

// The rules page tells players about seasons once one is announced, not before.
func TestSeasonRules(t *testing.T) {
	rules := func(start time.Time) map[string]any {
		s := &Server{Store: &store.Store{Season: season.Calendar{Start: start}}}
		got, _ := getJSON(t, s, "/engine/model", "")["season"].(map[string]any)
		return got
	}
	day := 24 * time.Hour
	if got := rules(time.Time{}); got != nil {
		t.Errorf("no seasons: %v", got)
	}
	if got := rules(time.Now().Add(30 * day)); got != nil {
		t.Errorf("not announced yet: %v", got)
	}
	got := rules(time.Now().Add(10 * day))
	if got == nil || got["now"] != nil || got["next"].(map[string]any)["number"] != 1.0 {
		t.Fatalf("announced: %v", got)
	}
	got = rules(time.Now().Add(-8 * day))
	if got == nil || got["now"].(map[string]any)["week"] != 2.0 || got["next"] != nil {
		t.Fatalf("in week 2: %v", got)
	}
	b, _ := json.Marshal(map[string]any{"weeks": got["weeks"], "size": got["size"], "limits": got["weekLimits"], "roles": got["rolePlaces"],
		"rarities": got["rarityPlaces"], "share": got["creditShare"], "max": got["creditMax"], "legends": got["botLegends"]})
	want := `{"legends":2,"limits":[4,6,8],"max":1200,"rarities":{"Bronze":2,"Gold":6,"Legend":2,"Silver":4},"roles":{"AR":3,"BAT":5,"BOWL":4,"WK":2},"share":20,"size":14,"weeks":6}`
	if string(b) != want {
		t.Errorf("the rules are %s, want %s", b, want)
	}
}
