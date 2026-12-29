package httpapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

func getJSON(t *testing.T, s *Server, path, token string) map[string]any {
	t.Helper()
	r := send(t, s, "GET", path, token, nil)
	want(t, path, r, 200)
	var out map[string]any
	if err := json.Unmarshal([]byte(r.Body), &out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

func TestTrainingXPIsShownOnlyToItsPlayer(t *testing.T) {
	s, ctx := testServer(t), context.Background()
	name, me := signUp(t, s)
	_, viewer := signUp(t, s)
	u, err := s.Store.UserByName(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if got := getJSON(t, s, "/me", me.Token)["trainingXp"]; got != 0.0 {
		t.Errorf("a new player has %v training XP, want 0", got)
	}

	m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, IsBot: true, Status: match.StatusComplete, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	path := "/matches/" + m.ID.String()
	if got := getJSON(t, s, path, me.Token)["trainingXpEarned"]; got != 0.0 {
		t.Errorf("an unpaid match shows %v training XP, want 0", got)
	}
	if err := s.Store.InsertReward(ctx, u.ID, m.ID, store.Reward{CardIDs: []uuid.UUID{}, TrainingXP: 150}); err != nil {
		t.Fatal(err)
	}
	if got := getJSON(t, s, path, me.Token)["trainingXpEarned"]; got != 150.0 {
		t.Errorf("the match shows %v training XP, want 150", got)
	}
	body := getJSON(t, s, "/me", me.Token)
	if body["trainingXp"] != 150.0 {
		t.Errorf("/me shows %v training XP, want 150", body["trainingXp"])
	}
	if hasKey(body["user"], "trainingXp") || hasKey(getJSON(t, s, "/users/"+u.ID.String(), viewer.Token), "trainingXp") {
		t.Error("other players can see a training XP balance")
	}
}

func TestCardsShowTheFullyTrainedBadge(t *testing.T) {
	s, ctx := testServer(t), context.Background()
	name, _ := signUp(t, s)
	u, err := s.Store.UserByName(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := s.Store.CardsForUser(ctx, u.ID)
	if err != nil || len(cs) < 2 {
		t.Fatalf("%d starter cards, %v", len(cs), err)
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE cards SET fully_trained = true WHERE id = $1`, cs[0].ID); err != nil {
		t.Fatal(err)
	}
	for i, wantBadge := range []bool{true, false} {
		c, err := s.Store.CardByID(ctx, cs[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := mapCard(c)["fullyTrained"]; got != wantBadge {
			t.Errorf("card %d: fullyTrained %v, want %v", i, got, wantBadge)
		}
	}
}

// The app shows how far a card can level up now, and whether it stayed trained.
func TestCardsShowTheirLevelLimit(t *testing.T) {
	c := store.CardRow{Rarity: engine.RarityGold, Level: 4, LevelLimit: 6, KeptSeason: 2}
	got := mapCard(c)
	if got["levelLimit"] != 6 || got["keptSeason"] != 2 || got["levelCap"] != 9 {
		t.Errorf("levelLimit %v, keptSeason %v, levelCap %v, want 6, 2 and 9", got["levelLimit"], got["keptSeason"], got["levelCap"])
	}
}

func TestTrainEndpointSpendsXP(t *testing.T) {
	s, ctx := testServer(t), context.Background()
	name, me := signUp(t, s)
	u, err := s.Store.UserByName(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE users SET training_xp = 100 WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	cs, err := s.Store.CardsForUser(ctx, u.ID)
	if err != nil || len(cs) == 0 {
		t.Fatalf("%d cards, %v", len(cs), err)
	}
	path := "/cards/" + cs[0].ID.String() + "/train"
	train := func(body map[string]any, status int) map[string]any {
		t.Helper()
		r := send(t, s, "POST", path, me.Token, body)
		want(t, "train", r, status)
		var out struct {
			Result map[string]any `json:"result"`
		}
		_ = json.Unmarshal([]byte(r.Body), &out)
		return out.Result
	}
	check := func(what string, r map[string]any, used, left float64) {
		t.Helper()
		if r["trainingXpUsed"] != used || r["trainingXpLeft"] != left {
			t.Errorf("%s: used %v, left %v, want %v and %v", what, r["trainingXpUsed"], r["trainingXpLeft"], used, left)
		}
	}
	check("preview", train(map[string]any{"trainingXp": 60, "dryRun": true}, 200), 60, 40)
	train(map[string]any{"trainingXp": 60}, 400) // no path yet
	path1 := ""
	for _, p := range engine.Paths() {
		if p.Role == cs[0].Player.Role {
			path1 = p.ID
		}
	}
	check("train", train(map[string]any{"trainingXp": 60, "path": path1}, 200), 60, 40)
	train(map[string]any{"trainingXp": 41}, 400)
	train(map[string]any{}, 400) // no cards and no XP
	if got := getJSON(t, s, "/me", me.Token)["trainingXp"]; got != 40.0 {
		t.Errorf("%v training XP left, want 40", got)
	}
}

func TestPathEndpoints(t *testing.T) {
	s, ctx := testServer(t), context.Background()
	name, me := signUp(t, s)
	_, other := signUp(t, s)
	u, err := s.Store.UserByName(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Store.InsertCard(ctx, u.ID, "virat-kohli", engine.RarityLegend, 10)
	if err != nil {
		t.Fatal(err)
	}
	base := "/cards/" + c.ID.String()

	opts, _ := getJSON(t, s, base+"/paths", me.Token)["options"].([]any)
	if len(opts) != 5 {
		t.Fatalf("%d options for a batter, want 5", len(opts))
	}
	for _, k := range []string{"id", "now", "full"} {
		if !hasKey(opts[1], k) {
			t.Errorf("an option has no %q: %v", k, opts[1])
		}
	}

	put := func(token string, body any, status int) map[string]any {
		t.Helper()
		r := send(t, s, "PUT", base+"/path", token, body)
		want(t, "set path", r, status)
		var out struct {
			Card map[string]any `json:"card"`
		}
		_ = json.Unmarshal([]byte(r.Body), &out)
		return out.Card
	}
	if got := put(me.Token, map[string]any{"path": "power"}, 200); got["path"] != "power" || got["pathChanged"] != false {
		t.Errorf("first pick: path %v, change used %v", got["path"], got["pathChanged"])
	}
	if got := put(me.Token, map[string]any{"path": "spin"}, 200); got["path"] != "spin" || got["pathChanged"] != true {
		t.Errorf("the change: path %v, change used %v", got["path"], got["pathChanged"])
	}
	put(me.Token, map[string]any{"path": "pace"}, 400)
	put(me.Token, "not an object", 400)
	put(other.Token, map[string]any{"path": "pace"}, 400)
	want(t, "another player's options", send(t, s, "GET", base+"/paths", other.Token, nil), 400)
	want(t, "signed out", send(t, s, "PUT", base+"/path", "", map[string]any{"path": "pace"}), 401)
	want(t, "bad id", send(t, s, "PUT", "/cards/x/path", me.Token, map[string]any{"path": "pace"}), 400)
	want(t, "bad id", send(t, s, "GET", "/cards/x/paths", me.Token, nil), 400)
}

func TestEngineModelHasTrainingRules(t *testing.T) {
	p, _ := getJSON(t, &Server{Store: &store.Store{}}, "/engine/model", "")["progression"].(map[string]any)
	if p["growthShare"] != 40.0 || p["winTrainingXP"] != 150.0 {
		t.Errorf("growthShare %v, winTrainingXP %v, want 40 and 150", p["growthShare"], p["winTrainingXP"])
	}
	paths, _ := p["paths"].([]any)
	if len(paths) != 12 {
		t.Fatalf("%d training paths, want 12", len(paths))
	}
	for _, k := range []string{"id", "role", "name", "blurb", "skills", "main", "other"} {
		if !hasKey(paths[0], k) {
			t.Errorf("a path has no %q", k)
		}
	}
	if hasKey(p, "levelBonus") {
		t.Error("the rules still give the old +2 per level")
	}
}

// The scouting report compares an opponent's trained skills with the engine's
// matchup limits, so a match has to send them, not only the untrained ones.
func TestMatchCardsShowTrainedSkills(t *testing.T) {
	s, ctx := testServer(t), context.Background()
	name, me := signUp(t, s)
	u, err := s.Store.UserByName(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, IsBot: true, Status: match.StatusLineup, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Under the "Strong vs pace" limit untrained, over it once trained.
	c := engine.Card{ID: "bot", PlayerID: "opener", Name: "Opener", Role: engine.RoleBAT, Rarity: engine.RarityGold, Level: 9, Growth: engine.GrowthGap, Path: "pace"}
	c.Attrs.VsPace = engine.MatchupStrongAtLeast - 8
	trained := engine.Effective(c).VsPace
	if trained < engine.MatchupStrongAtLeast {
		t.Fatalf("trained to only %d, so this shows nothing", trained)
	}
	l := store.LineupRow{MatchID: m.ID, UserID: u.ID.String(), CardIDs: []uuid.UUID{}, BattingOrder: []uuid.UUID{}, BowlingPlan: []uuid.UUID{}, Snapshot: mustMarshal(t, []engine.Card{c})}
	if err := s.Store.UpsertLineup(ctx, l); err != nil {
		t.Fatal(err)
	}
	body := getJSON(t, s, "/matches/"+m.ID.String(), me.Token)
	lineup, _ := body["homeLineup"].(map[string]any)
	cards, _ := lineup["cards"].([]any)
	if len(cards) != 1 {
		t.Fatalf("no line-up in the match: %v", body["homeLineup"])
	}
	card := cards[0].(map[string]any)
	eff, _ := card["effective"].(map[string]any)
	if eff["vs_pace"] != float64(trained) {
		t.Errorf("trained skill against pace is %v, want %d", eff["vs_pace"], trained)
	}
	if base := card["attrs"].(map[string]any)["vs_pace"]; base != float64(c.Attrs.VsPace) {
		t.Errorf("untrained skill against pace is %v, want %d", base, c.Attrs.VsPace)
	}
}
