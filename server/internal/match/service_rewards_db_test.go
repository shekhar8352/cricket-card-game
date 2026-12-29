package match

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

var rewardsMigration = filepath.Join("..", "..", "migrations", "013_ratings_and_rewards.sql")

func countCards(t *testing.T, s *Service, ctx context.Context, u store.User) int {
	t.Helper()
	cs, err := s.Store.CardsForUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return len(cs)
}

// payWin pays u for winning a new bot match and returns the match's reward,
// how many cards u gained and u's training XP afterwards.
func payWin(t *testing.T, s *Service, ctx context.Context, u store.User, milestones []trophy.Arena) (store.Reward, int, int) {
	t.Helper()
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	before := countCards(t, s, ctx, u)
	if err := s.grantRewards(ctx, u, m.ID, false, milestones); err != nil {
		t.Fatal(err)
	}
	r, err := s.Store.RewardsForMatch(ctx, u.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.Store.UserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return r, countCards(t, s, ctx, u) - before, after.TrainingXP
}

func TestServiceWinPaysOneCardAndXP(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	r, gained, balance := payWin(t, s, ctx, u, nil)
	if gained != 1 || balance != 150 {
		t.Errorf("a win paid %d cards and %d XP, want 1 and 150", gained, balance)
	}
	if len(r.CardIDs) != 1 || r.TrainingXP != 150 {
		t.Errorf("the match's reward is %d cards and %d XP, want 1 and 150", len(r.CardIDs), r.TrainingXP)
	}
	// The next win adds to the balance.
	if _, _, balance = payWin(t, s, ctx, u, nil); balance != 300 {
		t.Errorf("two wins left %d XP, want 300", balance)
	}
}

func TestServiceMilestoneStillPays(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	r, gained, balance := payWin(t, s, ctx, u, []trophy.Arena{*trophy.NextAfter("Bronze")})
	if gained != 2 || len(r.CardIDs) != 2 || balance != 150 || r.TrainingXP != 150 {
		t.Errorf("a win with a milestone paid %d cards (%d recorded) and %d XP (%d recorded), want 2 and 150", gained, len(r.CardIDs), balance, r.TrainingXP)
	}
}

// A match that paid nothing, such as a loss, has an empty reward.
func TestServiceNoReward(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	r, err := s.Store.RewardsForMatch(ctx, u.ID, uuid.New())
	if err != nil || len(r.CardIDs) != 0 || r.TrainingXP != 0 {
		t.Errorf("reward %+v, error %v, want nothing", r, err)
	}
}

func TestServiceRewardIsAllOrNothing(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	// No such match, so the record can't be saved and nothing may be credited.
	if err := s.Store.InsertReward(ctx, u.ID, uuid.New(), store.Reward{CardIDs: []uuid.UUID{}, TrainingXP: 150}); err == nil {
		t.Fatal("saved a reward for a match that doesn't exist")
	}
	if after, err := s.Store.UserByID(ctx, u.ID); err != nil || after.TrainingXP != 0 {
		t.Errorf("credited %d XP without a record (%v)", after.TrainingXP, err)
	}
}

// The API runs every migration each time it starts. Only cards that were
// fully trained when the badge arrived have it.
func TestServiceBadgeGivenOnce(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	c, err := s.Store.InsertCard(ctx, u.ID, "virat-kohli", engine.RarityLegend, engine.LevelCap(engine.RarityLegend))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.Migrate(ctx, rewardsMigration); err != nil {
		t.Fatal(err)
	}
	if c, err = s.Store.CardByID(ctx, c.ID); err != nil || c.FullyTrained {
		t.Errorf("badge %v after a restart, want none (%v)", c.FullyTrained, err)
	}
}

func TestServiceBadgeBackfill(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	sql, err := os.ReadFile(rewardsMigration)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) // the test database keeps its column
	if _, err := tx.Exec(ctx, `ALTER TABLE cards DROP COLUMN fully_trained`); err != nil {
		t.Fatal(err)
	}
	type key struct {
		rarity engine.Rarity
		below  int
	}
	ids := map[key]uuid.UUID{}
	for _, r := range []engine.Rarity{engine.RarityBronze, engine.RaritySilver, engine.RarityGold, engine.RarityLegend} {
		for below := 0; below <= 1; below++ {
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO cards (user_id, player_id, rarity, level) VALUES ($1,'virat-kohli',$2,$3) RETURNING id`,
				u.ID, string(r), engine.LevelCap(r)-below).Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids[key{r, below}] = id
		}
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	for k, id := range ids {
		var badge bool
		if err := tx.QueryRow(ctx, `SELECT fully_trained FROM cards WHERE id=$1`, id).Scan(&badge); err != nil {
			t.Fatal(err)
		}
		if badge != (k.below == 0) {
			t.Errorf("%s card %d below its level limit: badge %v", k.rarity, k.below, badge)
		}
	}
}

// Whole matches between two players: a ranked win pays its winner once, and
// losses, ties and friendlies pay nothing.
func TestServiceOnlyRankedWinsPay(t *testing.T) {
	s, ctx := testService(t)
	balance := func(u store.User) int {
		t.Helper()
		got, err := s.Store.UserByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.TrainingXP
	}
	for _, mode := range []string{"ranked", ModeFriendly} {
		h, a := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
		m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: h.ID, AwayUserID: &a.ID, Status: StatusLineup, Mode: mode, Seed: 7})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.AutoPlay(ctx, m.ID); err != nil {
			t.Fatal(err)
		}
		done := reload(t, s, m.ID)
		if done.Status != StatusComplete {
			t.Fatalf("the %s match stopped at %s", mode, done.Status)
		}
		for _, u := range []store.User{h, a} {
			want := 0
			if mode == "ranked" && done.WinnerUserID != nil && *done.WinnerUserID == u.ID {
				want = 150
			}
			if got := balance(u); got != want {
				t.Errorf("%s match: a player has %d training XP, want %d", mode, got, want)
			}
		}
		if mode == "ranked" && done.WinnerUserID == nil {
			t.Error("the ranked match was tied, so no win was checked")
		}
	}
}
