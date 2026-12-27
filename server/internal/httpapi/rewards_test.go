package httpapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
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
	check("train", train(map[string]any{"trainingXp": 60}, 200), 60, 40)
	train(map[string]any{"trainingXp": 41}, 400)
	train(map[string]any{}, 400) // no cards and no XP
	if got := getJSON(t, s, "/me", me.Token)["trainingXp"]; got != 40.0 {
		t.Errorf("%v training XP left, want 40", got)
	}
}

func TestEngineModelHasTrainingRules(t *testing.T) {
	p, _ := getJSON(t, &Server{}, "/engine/model", "")["progression"].(map[string]any)
	if p["growthShare"] != 40.0 || p["winTrainingXP"] != 150.0 {
		t.Errorf("growthShare %v, winTrainingXP %v, want 40 and 150", p["growthShare"], p["winTrainingXP"])
	}
	if hasKey(p, "levelBonus") {
		t.Error("the rules still give the old +2 per level")
	}
}
