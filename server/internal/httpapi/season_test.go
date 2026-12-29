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
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE users SET created_at = now() - interval '1 year', training_xp = 90, trophies = 5400, arena = 'Hall of Fame' WHERE username = $1`, name); err != nil {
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
	if tr, _ := got["trophies"].(map[string]any); tr["before"] != 5400.0 || tr["after"] != 3100.0 {
		t.Errorf("trophies are %v, want 5400 to 3100", got["trophies"])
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
	if out["xpDropped"] != 90.0 || out["lost"] != float64(len(lose)) || out["kept"] != float64(len(keep)) || out["reset"] != float64(len(cards)-len(keep)) ||
		out["trophiesBefore"] != 5400.0 || out["trophiesAfter"] != 3100.0 {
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
	if got["owes"] != false || got["suggestion"] != nil || got["trophies"] != nil {
		t.Errorf("after choosing: %v", got)
	}
	hist := getJSON(t, s, "/me/trophies", me.Token)
	pts := hist["history"].([]any)
	if len(pts) != 1 || hist["start"] != 5400.0 {
		t.Fatalf("trophy history %v from %v, want only the reset", pts, hist["start"])
	}
	if p := pts[0].(map[string]any); p["season"] != 1.0 || p["trophies"] != 3100.0 || p["delta"] != -2300.0 || p["matchId"] != "" {
		t.Errorf("the reset shows as %v", p)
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
		if got["now"] != nil || got["next"] != nil || got["owes"] != false || got["suggestion"] != nil || got["trophies"] != nil || got["goals"] != nil || len(got["claims"].([]any)) != 0 {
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
	b, _ = json.Marshal(got["trophies"])
	want = `{"botCeiling":4600,` +
		`"examples":[{"lead":-200,"loss":-14,"win":46},{"lead":0,"loss":-30,"win":30},{"lead":100,"loss":-38,"win":22},{"lead":200,"loss":-46,"win":14},{"lead":400,"loss":-55,"win":5}],` +
		`"exchange":60,"maxMeetings":3,"meetingHours":24,"placementSteps":[400,300,220,160,120],"resetCap":5000,"resetLine":1200,` +
		`"starts":[{"after":600,"before":600},{"after":1200,"before":1200},{"after":1600,"before":2000},{"after":2100,"before":3000},{"after":2600,"before":4000},{"after":3100,"before":5000},{"after":3100,"before":17000}],"streakBelow":1800}`
	if string(b) != want {
		t.Errorf("the trophy rules are %s, want %s", b, want)
	}
}

// What /me promises for the next win is what a match pays: no streak trophies
// in placements, or from 1,800 trophies in a season.
func TestStreakPromise(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-time.Hour))
	name, me := signUp(t, s)
	set := func(sql string) {
		t.Helper()
		if _, err := s.Store.Pool.Exec(context.Background(), sql, name); err != nil {
			t.Fatal(err)
		}
	}
	set(`INSERT INTO matches (home_user_id, is_bot, status, seed, mode, winner_user_id, completed_at)
		SELECT id, true, 'COMPLETE', 1, 'ranked', id, now() FROM users, generate_series(1, 2) WHERE username = $1`)
	check := func(what string, s *Server, pays bool, bonus float64) {
		t.Helper()
		got := getJSON(t, s, "/me", me.Token)["streak"].(map[string]any)
		if got["current"] != 2.0 || got["pays"] != pays || got["nextWinBonus"] != bonus || got["nextWinBoosted"] != true {
			t.Errorf("%s: %v, want pays %v and a bonus of %v", what, got, pays, bonus)
		}
	}
	check("a new account", s, true, 4)
	set(`UPDATE users SET trophies = 1800 WHERE username = $1`)
	check("1,800 trophies", s, false, 0)
	off := New(&store.Store{Pool: s.Store.Pool}, nil, nil, "test-secret")
	check("1,800 trophies outside a season", off, true, 4)
	set(`UPDATE users SET trophies = 900, created_at = now() - interval '1 year' WHERE username = $1`)
	check("a choice owed, so placements come next", s, false, 0)
	set(`INSERT INTO user_seasons (user_id, season, trophies_before, trophies_start, placed) SELECT id, 1, 900, 900, 4 FROM users WHERE username = $1`)
	check("in placements", s, false, 0)
	set(`UPDATE user_seasons SET placed = 5 WHERE user_id = (SELECT id FROM users WHERE username = $1)`)
	check("placed", s, true, 4)
}

func TestStakesEndpoint(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-time.Hour))
	name, me := signUp(t, s)
	match := func(mode string) map[string]any {
		r := send(t, s, "POST", "/matches", me.Token, map[string]any{"mode": mode})
		want(t, "new match", r, 201)
		var m map[string]any
		if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	first := match("bot")
	st, _ := first["stakes"].(map[string]any)
	if st["win"].(float64) < 25 || st["win"].(float64) > 35 || st["loss"] != 0.0 || st["streak"] != 0.0 || st["placement"] != 0.0 {
		t.Errorf("a new account plays for %v", st)
	}
	if p, ok := getJSON(t, s, "/me", me.Token)["season"].(map[string]any)["placement"]; !ok || p != nil {
		t.Errorf("placement %v, want null", p)
	}

	if _, err := s.Store.Pool.Exec(context.Background(), `
		WITH u AS (UPDATE users SET trophies = 2500, arena = 'Legend' WHERE username = $1 RETURNING id)
		INSERT INTO user_seasons (user_id, season, trophies_before, trophies_start, placed) SELECT id, 1, 3800, 2500, 1 FROM u`, name); err != nil {
		t.Fatal(err)
	}
	p, _ := getJSON(t, s, "/me", me.Token)["season"].(map[string]any)["placement"].(map[string]any)
	if p["played"] != 1.0 || p["of"] != 5.0 || p["step"] != 300.0 {
		t.Errorf("placement %v, want 1 of 5 and 300 next", p)
	}
	m := match("pvp")
	st, _ = m["stakes"].(map[string]any)
	if m["isBot"] != true || st["win"] != 300.0 || st["loss"] != -300.0 || st["placement"] != 2.0 {
		t.Errorf("a player match in placements is against a bot %v for %v", m["isBot"], st)
	}
	if got := getJSON(t, s, "/matches/"+m["id"].(string), me.Token)["stakes"].(map[string]any); got["win"] != 300.0 {
		t.Errorf("the match page has %v", got)
	}

	off := testServer(t)
	_, you := signUp(t, off)
	r := send(t, off, "POST", "/matches", you.Token, map[string]any{"mode": "bot"})
	if !strings.Contains(r.Body, `"stakes":null`) {
		t.Error("stakes outside a season")
	}
}

func TestOpenMatchEndpoint(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-time.Hour))
	_, me := signUp(t, s)
	if v, ok := getJSON(t, s, "/me", me.Token)["openMatch"]; !ok || v != nil {
		t.Errorf("open match %v, want null", v)
	}
	r := send(t, s, "POST", "/matches", me.Token, map[string]any{"mode": "bot"})
	want(t, "a new match", r, 201)
	var first, again map[string]any
	if err := json.Unmarshal([]byte(r.Body), &first); err != nil {
		t.Fatal(err)
	}
	r = send(t, s, "POST", "/matches", me.Token, map[string]any{"mode": "bot"})
	want(t, "the open match", r, 200)
	if err := json.Unmarshal([]byte(r.Body), &again); err != nil {
		t.Fatal(err)
	}
	open, _ := getJSON(t, s, "/me", me.Token)["openMatch"].(map[string]any)
	if again["id"] != first["id"] || open["id"] != first["id"] || open["status"] != "LINEUP_PENDING" {
		t.Errorf("made %v, asked again %v, open %v", first["id"], again["id"], open)
	}
}

func TestSeasonBoardEndpoint(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-time.Hour))
	set := func(name, sql string) {
		t.Helper()
		if _, err := s.Store.Pool.Exec(context.Background(), sql, name); err != nil {
			t.Fatal(err)
		}
	}
	newName, fresh := signUp(t, s)
	oldName, old := signUp(t, s)
	set(newName, `UPDATE users SET trophies = 800000, best_trophies = 800000 WHERE username = $1`)
	set(oldName, `UPDATE users SET trophies = 900000, best_trophies = 900000, created_at = now() - interval '1 year', hof_founder = true WHERE username = $1`)
	t.Cleanup(func() {
		for _, n := range []string{newName, oldName} {
			set(n, `UPDATE users SET trophies = 0, best_trophies = 0 WHERE username = $1`)
		}
	})
	onBoard := func() (out []string) {
		r := send(t, s, "GET", "/leaderboard", fresh.Token, nil)
		want(t, "leaderboard", r, 200)
		var rows []struct{ Username string }
		if err := json.Unmarshal([]byte(r.Body), &rows); err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Username == newName || r.Username == oldName {
				out = append(out, r.Username)
			}
		}
		return out
	}
	account := func(tok string) map[string]any {
		return getJSON(t, s, "/me/stats", tok)["account"].(map[string]any)
	}
	if got := onBoard(); len(got) != 1 || got[0] != newName {
		t.Errorf("the board has %v, want only the new account", got)
	}
	a := account(old.Token)
	if rank, ok := a["rank"]; !ok || rank != nil || a["season"] != 1.0 || a["founder"] != true {
		t.Errorf("not placed: rank %v, season %v, founder %v", rank, a["season"], a["founder"])
	}
	if a = account(fresh.Token); a["rank"] != 1.0 || a["season"] != 1.0 || a["founder"] != false {
		t.Errorf("new account: rank %v, season %v, founder %v", a["rank"], a["season"], a["founder"])
	}
	set(oldName, `INSERT INTO user_seasons (user_id, season, placed) SELECT id, 1, 5 FROM users WHERE username = $1`)
	if got := onBoard(); len(got) != 2 || got[0] != oldName || account(old.Token)["rank"] != 1.0 {
		t.Errorf("after placements the board has %v", got)
	}

	off := testServer(t)
	r := send(t, off, "GET", "/me/stats", old.Token, nil)
	if !strings.Contains(r.Body, `"season":null`) {
		t.Error("a season in the account outside a season")
	}
}

// earned signs a player up who finished the first n goals of Season 1, which is over.
func earned(t *testing.T, s *Server, n int) (name string, me reply) {
	t.Helper()
	name, me = signUp(t, s)
	for _, g := range season.Goals[:n] {
		if _, err := s.Store.Pool.Exec(context.Background(), `INSERT INTO season_goals (user_id, season, goal, key)
			SELECT id, 1, $2, n::text FROM users, generate_series(1, $3) n WHERE username = $1`, name, g.ID, g.Times); err != nil {
			t.Fatal(err)
		}
	}
	return name, me
}

func TestSeasonLegendEndpoint(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-season.Length-time.Hour)) // Season 2
	name, me := earned(t, s, 16)
	_, short := earned(t, s, 15)
	mine := getJSON(t, s, "/me", me.Token)["season"].(map[string]any)
	if g, _ := mine["goals"].(map[string]any); g["done"] != 0.0 || g["need"] != 16.0 || g["total"] != 24.0 {
		t.Errorf("/me has goals %v", mine["goals"])
	}
	if c, _ := mine["claims"].([]any); len(c) != 1 || c[0] != 1.0 {
		t.Errorf("/me has claims %v, want Season 1", mine["claims"])
	}
	page := getJSON(t, s, "/season", me.Token)
	to, _ := page["toClaim"].([]any)
	if len(to) != 1 {
		t.Fatalf("to claim: %v", page["toClaim"])
	}
	one := to[0].(map[string]any)
	cards := one["legends"].([]any)
	if one["season"] != 1.0 || len(cards) != 3 || len(one["owned"].([]any)) != 0 {
		t.Errorf("to claim: %v", one)
	}
	if c := cards[2].(map[string]any); c["playerId"] != "shane-warne" || c["id"] != "shane-warne" || c["overall"] != 87.0 || c["level"] != 1.0 || c["retired"] != true || c["rarity"] != "Legend" {
		t.Errorf("the bowler is %v", c)
	}

	claim := func(token string, body any) reply { return send(t, s, "POST", "/season/legend", token, body) }
	body := map[string]any{"season": 1, "playerId": "shane-warne"}
	want(t, "signed out", claim("", body), 401)
	want(t, "not JSON for a claim", claim(me.Token, "x"), 400)
	want(t, "one goal short", claim(short.Token, body), 400)
	want(t, "another season's legend", claim(me.Token, map[string]any{"season": 1, "playerId": "ab-de-villiers"}), 400)
	want(t, "a season under way", claim(me.Token, map[string]any{"season": 2, "playerId": "ab-de-villiers"}), 400)
	r := claim(me.Token, body)
	want(t, "claim", r, 200)
	var c map[string]any
	if err := json.Unmarshal([]byte(r.Body), &c); err != nil || c["playerId"] != "shane-warne" || c["retired"] != true || c["id"] == "shane-warne" {
		t.Errorf("claimed %v, %v", c, err)
	}
	r = claim(me.Token, map[string]any{"season": 1, "playerId": "jacques-kallis"})
	want(t, "claim again", r, 409)
	if got := strings.TrimSpace(r.Body); got != "You have already chosen your legend for Season 1" {
		t.Errorf("claiming again says %q", got)
	}
	if mine := getJSON(t, s, "/me", me.Token)["season"].(map[string]any); len(mine["claims"].([]any)) != 0 {
		t.Errorf("claims left: %v", mine["claims"])
	}
	found := false
	for _, id := range cardIDsOf(t, s, me.Token) {
		found = found || id == c["id"]
	}
	if !found {
		t.Error("the card isn't in the collection")
	}

	owing, late := earned(t, s, 16)
	if _, err := s.Store.Pool.Exec(context.Background(), `UPDATE users SET created_at = now() - interval '1 year' WHERE username = $1`, owing); err != nil {
		t.Fatal(err)
	}
	want(t, "before choosing the 14", claim(late.Token, body), 409)

	// Marks for finished seasons, on the account and to everyone else.
	id := getJSON(t, s, "/me", me.Token)["user"].(map[string]any)["id"].(string)
	for path, token := range map[string]string{"/me/stats": me.Token, "/users/" + id: short.Token} {
		b, _ := json.Marshal(getJSON(t, s, path, token)["account"].(map[string]any)["goalMarks"])
		if string(b) != `[{"all":false,"season":1}]` {
			t.Errorf("%s (%s) has marks %s", path, name, b)
		}
	}
	_, full := earned(t, s, 24)
	for token, want := range map[string]string{full.Token: `[{"all":true,"season":1}]`, short.Token: `[]`} {
		if b, _ := json.Marshal(getJSON(t, s, "/me/stats", token)["account"].(map[string]any)["goalMarks"]); string(b) != want {
			t.Errorf("marks %s, want %s", b, want)
		}
	}
}

// Goals of the weeks to come aren't on the season page, only when they open.
func TestLaterWeeksHidden(t *testing.T) {
	s := seasonServer(t, time.Now().Add(-8*24*time.Hour)) // week 2
	_, me := signUp(t, s)
	r := send(t, s, "GET", "/season", me.Token, nil)
	want(t, "season", r, 200)
	for _, g := range season.Goals {
		if shown := strings.Contains(r.Body, `"`+g.Text+`"`); shown != (g.Week <= 2) {
			t.Errorf("week %d's %q shown: %v", g.Week, g.Text, shown)
		}
	}
	var page struct {
		Weeks []struct {
			Week    int
			OpensAt string
			Goals   []map[string]any
		}
	}
	if err := json.Unmarshal([]byte(r.Body), &page); err != nil || len(page.Weeks) != 6 {
		t.Fatalf("%d weeks, %v", len(page.Weeks), err)
	}
	if g := page.Weeks[1].Goals[0]; g["id"] != "captains" || g["text"] != "Win with different captains" || g["now"] != 0.0 || g["of"] != 4.0 {
		t.Errorf("week 2 starts with %v", g)
	}
	if !strings.Contains(r.Body, `"goals":null`) {
		t.Error("later weeks have no goals: null")
	}
}

func TestSeasonGoalRules(t *testing.T) {
	for first, start := range map[string]time.Time{
		"sachin-tendulkar": time.Now().Add(10 * 24 * time.Hour),        // Season 1 is announced
		"ab-de-villiers":   time.Now().Add(-season.Length - time.Hour), // Season 2
	} {
		s := &Server{Store: &store.Store{Season: season.Calendar{Start: start}}}
		got, _ := getJSON(t, s, "/engine/model", "")["season"].(map[string]any)
		goals, _ := got["goals"].(map[string]any)
		list, _ := goals["list"].([]any)
		if goals["need"] != 16.0 || len(list) != 24 {
			t.Fatalf("goals %v", goals)
		}
		if g := list[4].(map[string]any); g["id"] != "captains" || g["week"] != 2.0 || g["times"] != 4.0 || g["text"] != "Win with different captains" {
			t.Errorf("the fifth goal is %v", g)
		}
		legends, _ := got["legends"].([]any)
		if len(legends) != 3 || legends[0].(map[string]any)["playerId"] != first {
			t.Errorf("legends %v, want %s first", legends, first)
		}
	}
}

func TestCardsShowRetired(t *testing.T) {
	for id, want := range map[string]bool{"shane-warne": true, "virat-kohli": false} {
		if got := mapCard(store.CardRow{PlayerID: id})["retired"]; got != want {
			t.Errorf("%s: retired %v, want %v", id, got, want)
		}
	}
}
