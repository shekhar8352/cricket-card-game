package match

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// richPlayer is a new player with xp training XP to spend.
func richPlayer(t *testing.T, s *Service, ctx context.Context, xp int) store.User {
	t.Helper()
	u := newPlayer(t, s, ctx)
	dbExec(t, s, `UPDATE users SET training_xp = $2 WHERE id = $1`, u.ID, xp)
	return u
}

func newCard(t *testing.T, s *Service, ctx context.Context, u store.User, r engine.Rarity, level, xp int) uuid.UUID {
	t.Helper()
	c, err := s.Store.InsertCard(ctx, u.ID, "virat-kohli", r, level)
	if err != nil {
		t.Fatal(err)
	}
	dbExec(t, s, `UPDATE cards SET xp = $2 WHERE id = $1`, c.ID, xp)
	return c.ID
}

func checkCard(t *testing.T, s *Service, ctx context.Context, id uuid.UUID, level, xp int) {
	t.Helper()
	c, err := s.Store.CardByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Level != level || c.XP != xp {
		t.Errorf("the card is level %d with %d XP, want level %d with %d", c.Level, c.XP, level, xp)
	}
}

func checkBalance(t *testing.T, s *Service, ctx context.Context, u store.User, want int) {
	t.Helper()
	got, err := s.Store.UserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TrainingXP != want {
		t.Errorf("%d training XP left, want %d", got.TrainingXP, want)
	}
}

func TestServiceTrainWithXPOnly(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	c, r, err := s.Train(ctx, u, id, nil, 150, "power")
	if err != nil {
		t.Fatal(err)
	}
	if r.TrainingXPUsed != 150 || r.TrainingXPLeft != 0 || r.XPGained != 150 || c.Level != 2 {
		t.Errorf("result %+v for a level %d card", r, c.Level)
	}
	checkCard(t, s, ctx, id, 2, 70)
	checkBalance(t, s, ctx, u, 0)
	var logs, sacs int
	if err := s.Store.Pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(cardinality(sacrifice_ids)), 0) FROM training_log WHERE target_card_id = $1 AND xp_gained = 150`, id).Scan(&logs, &sacs); err != nil {
		t.Fatal(err)
	}
	if logs != 1 || sacs != 0 {
		t.Errorf("%d training records with %d sacrifices, want 1 with 0", logs, sacs)
	}
}

func TestServiceTrainChargesOnlyWhatIsUsed(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	id := newCard(t, s, ctx, u, engine.RarityBronze, 4, 300)
	_, r, err := s.Train(ctx, u, id, nil, 150, "power")
	if err != nil {
		t.Fatal(err)
	}
	if r.TrainingXPUsed != 20 || r.TrainingXPLeft != 130 || r.Wasted != 0 {
		t.Errorf("result %+v, want 20 used, 130 left, none wasted", r)
	}
	checkCard(t, s, ctx, id, 5, 0)
	checkBalance(t, s, ctx, u, 130)
}

// Sacrificed cards count first; training XP only fills what they leave.
func TestServiceTrainCardsCountBeforeXP(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	// A copy of the same Legend gives far more than the 20 XP this card needs.
	full, copy1 := newCard(t, s, ctx, u, engine.RarityBronze, 4, 300), newCard(t, s, ctx, u, engine.RarityLegend, 1, 0)
	_, r, err := s.Train(ctx, u, full, []uuid.UUID{copy1}, 150, "power")
	if err != nil {
		t.Fatal(err)
	}
	if r.TrainingXPUsed != 0 || r.LevelAfter != 5 {
		t.Errorf("result %+v, want the card alone to fill it", r)
	}
	checkBalance(t, s, ctx, u, 150)

	// With room to spare, both count and the sacrificed card is gone.
	open, copy2 := newCard(t, s, ctx, u, engine.RarityLegend, 1, 0), newCard(t, s, ctx, u, engine.RarityLegend, 1, 0)
	_, r, err = s.Train(ctx, u, open, []uuid.UUID{copy2}, 100, "power")
	if err != nil {
		t.Fatal(err)
	}
	if r.TrainingXPUsed != 100 || r.TrainingXPLeft != 50 || r.XPGained <= 100 {
		t.Errorf("result %+v, want 100 XP on top of the card's", r)
	}
	checkBalance(t, s, ctx, u, 50)
	if _, err := s.Store.CardByID(ctx, copy2); err == nil {
		t.Error("the sacrificed card is still there")
	}
}

func TestServiceTrainRefusesOverspend(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 100)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	for xp, want := range map[int]string{101: "you have 100 training XP", -1: "training XP can't be negative", 0: "choose cards or training XP to use"} {
		if _, _, err := s.Train(ctx, u, id, nil, xp, "power"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("training with %d XP: %v, want %q", xp, err, want)
		}
		if _, err := s.PreviewTraining(ctx, u, id, nil, xp, "power"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("previewing %d XP: %v, want %q", xp, err, want)
		}
	}
	checkCard(t, s, ctx, id, 1, 0)
	checkBalance(t, s, ctx, u, 100)
}

func TestServiceTrainRefusesOthersCards(t *testing.T) {
	s, ctx := testService(t)
	u, other := richPlayer(t, s, ctx, 150), newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, other, engine.RarityGold, 1, 0)
	if _, _, err := s.Train(ctx, u, id, nil, 150, "power"); err == nil {
		t.Error("trained another player's card")
	}
	checkCard(t, s, ctx, id, 1, 0)
	checkBalance(t, s, ctx, u, 150)
}

// A double tap must not spend the same XP twice.
func TestServiceTrainTwiceAtOnce(t *testing.T) {
	s, ctx := testService(t)
	for round := 0; round < 10; round++ {
		u := richPlayer(t, s, ctx, 150)
		ids := []uuid.UUID{newCard(t, s, ctx, u, engine.RarityGold, 1, 0), newCard(t, s, ctx, u, engine.RarityGold, 1, 0)}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, errs[i] = s.Train(ctx, u, ids[i], nil, 150, "power")
			}()
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("want exactly one session to succeed, got %v and %v", errs[0], errs[1])
		}
		checkBalance(t, s, ctx, u, 0)
	}
}

func TestServicePreviewChangesNothing(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	id, sac := newCard(t, s, ctx, u, engine.RarityLegend, 1, 0), newCard(t, s, ctx, u, engine.RarityBronze, 1, 0)
	p, err := s.PreviewTraining(ctx, u, id, []uuid.UUID{sac}, 150, "power")
	if err != nil {
		t.Fatal(err)
	}
	checkCard(t, s, ctx, id, 1, 0)
	checkCard(t, s, ctx, sac, 1, 0)
	checkBalance(t, s, ctx, u, 150)
	// The real session does what the preview said.
	if _, r, err := s.Train(ctx, u, id, []uuid.UUID{sac}, 150, "power"); err != nil || r != p {
		t.Errorf("trained %+v (%v), previewed %+v", r, err, p)
	}
}

// Training between a match ending and its XP being saved keeps both gains.
func TestServiceMatchXPKeepsTraining(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	entries := []store.MatchXPEntry{{CardID: id, Rating: 7, XP: 20}}
	if _, _, err := s.Train(ctx, u, id, nil, 150, "power"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // a retry never pays twice
		if err := s.Store.RecordMatchXP(ctx, m.ID, u.ID, entries, applyMatchXP); err != nil {
			t.Fatal(err)
		}
	}
	checkCard(t, s, ctx, id, 2, 90) // 150 + 20, less the 80 for level 2
}

// Training and a finishing match lock the same cards in different orders. They
// must wait for each other, never deadlock or lose a gain.
func TestServiceTrainWhileMatchFinishes(t *testing.T) {
	s, ctx := testService(t)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for round := 0; round < 25; round++ {
		u := richPlayer(t, s, ctx, 150)
		a, b := newCard(t, s, ctx, u, engine.RarityGold, 1, 0), newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
		m, _, err := s.CreateBotMatch(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var trainErr, matchErr error
		var r TrainResult
		wg.Add(2)
		go func() { defer wg.Done(); _, r, trainErr = s.Train(ctx, u, a, []uuid.UUID{b}, 150, "power") }()
		go func() {
			defer wg.Done()
			matchErr = s.Store.RecordMatchXP(ctx, m.ID, u.ID, []store.MatchXPEntry{{CardID: b, Rating: 7, XP: 5}, {CardID: a, Rating: 7, XP: 5}}, applyMatchXP)
		}()
		wg.Wait()
		if trainErr != nil || matchErr != nil {
			t.Fatalf("round %d: training: %v, match XP: %v", round, trainErr, matchErr)
		}
		level, xp := applyMatchXP(store.CardRow{Level: 1, Rarity: engine.RarityGold, LevelLimit: 9}, r.XPGained+5)
		checkCard(t, s, ctx, a, level, xp)
		checkBalance(t, s, ctx, u, 0)
	}
}
