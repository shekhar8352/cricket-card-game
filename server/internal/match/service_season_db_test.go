package match

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// during is the same service an hour into a week of a season.
func during(s *Service, number, week int) *Service {
	since := time.Duration(number-1)*season.Length + time.Duration(week-1)*7*24*time.Hour + time.Hour
	return &Service{Q: s.Q, Store: &store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: time.Now().Add(-since)}}}
}

func cardRow(t *testing.T, s *Service, ctx context.Context, id uuid.UUID) store.CardRow {
	t.Helper()
	c, err := s.Store.CardByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWeekTurnRaisesLevels(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 4, 760)
	for week, want := range map[int][3]int{1: {4, 760, 4}, 2: {6, 40, 6}, 3: {6, 40, 8}, 4: {6, 40, 9}} { // level, XP, limit
		w := during(s, 1, week)
		c := cardRow(t, w, ctx, id)
		if got := [3]int{c.Level, c.XP, c.LevelLimit}; got != want {
			t.Errorf("week %d: level, XP and limit are %v, want %v", week, got, want)
		}
		all, err := w.Store.CardsForUser(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range all {
			if o.ID == id && o.Level != want[0] {
				t.Errorf("week %d: level %d in the player's list, want %d", week, o.Level, want[0])
			}
		}
	}
	var level, xp int
	if err := s.Store.Pool.QueryRow(ctx, `SELECT level, xp FROM cards WHERE id = $1`, id).Scan(&level, &xp); err != nil {
		t.Fatal(err)
	}
	if level != 4 || xp != 760 {
		t.Errorf("reading the card saved level %d with %d XP", level, xp)
	}
}

func TestWeekLimitNeverLowersALevel(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 7, 100)
	if c := cardRow(t, during(s, 1, 1), ctx, id); c.Level != 7 || c.XP != 100 || c.LevelLimit != 7 {
		t.Errorf("a level 7 card reads as level %d with %d XP and a limit of %d in week 1", c.Level, c.XP, c.LevelLimit)
	}
}

func TestKeptCardIgnoresLimit(t *testing.T) {
	s, ctx := testService(t)
	second := during(s, 2, 1)
	u := richPlayer(t, s, ctx, 2000)
	now, last := newCard(t, s, ctx, u, engine.RarityGold, 1, 0), newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	dbExec(t, s, `UPDATE cards SET kept_season = 2 WHERE id = $1`, now)
	dbExec(t, s, `UPDATE cards SET kept_season = 1 WHERE id = $1`, last)
	for _, x := range []struct {
		name                 string
		id                   uuid.UUID
		kept, level, xp, max int
	}{{"kept this season", now, 2, 5, 200, 9}, {"kept last season", last, 1, 4, 520, 4}} {
		c, r, err := second.Train(ctx, u, x.id, nil, 1000, "power")
		if err != nil {
			t.Fatal(err)
		}
		if c.Level != x.level || c.XP != x.xp || r.LevelAfter != x.level || r.LevelLimit != x.max || r.Wasted != 0 || c.KeptSeason != x.kept {
			t.Errorf("%s: level %d with %d XP, kept %d, result %+v", x.name, c.Level, c.XP, c.KeptSeason, r)
		}
	}
	checkBalance(t, s, ctx, u, 0)
}

func TestMatchXPIsSavedAtTheLimit(t *testing.T) {
	s, ctx := testService(t)
	first := during(s, 1, 1)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 4, 300)
	m, err := first.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Store.RecordMatchXP(ctx, m.ID, u.ID, []store.MatchXPEntry{{CardID: id, Rating: 7, XP: 50}}, applyMatchXP); err != nil {
		t.Fatal(err)
	}
	if c := cardRow(t, first, ctx, id); c.Level != 4 || c.XP != 350 {
		t.Errorf("level %d with %d XP in week 1, want level 4 with 350", c.Level, c.XP)
	}
	if c := cardRow(t, during(s, 1, 2), ctx, id); c.Level != 5 || c.XP != 30 {
		t.Errorf("level %d with %d XP in week 2, want level 5 with 30", c.Level, c.XP)
	}
}

// A card that already holds all the XP it can ever use must not take more.
func TestTrainingStopsWhenFull(t *testing.T) {
	s, ctx := testService(t)
	first := during(s, 1, 1)
	u := richPlayer(t, s, ctx, 150)
	id, sac := newCard(t, s, ctx, u, engine.RarityBronze, 4, 300), newCard(t, s, ctx, u, engine.RarityBronze, 1, 0)
	c, r, err := first.Train(ctx, u, id, nil, 150, "power") // 20 XP fills it for good
	if err != nil {
		t.Fatal(err)
	}
	if c.Level != 4 || c.XP != 320 || r.TrainingXPUsed != 20 || r.Wasted != 0 {
		t.Errorf("level %d with %d XP, result %+v, want level 4 with 320 for 20", c.Level, c.XP, r)
	}
	const want = "This card already has all the XP it can use"
	for _, sacs := range [][]uuid.UUID{nil, {sac}} {
		if _, _, err := first.Train(ctx, u, id, sacs, 100, ""); err == nil || err.Error() != want {
			t.Errorf("training a full card: %v, want %q", err, want)
		}
		if _, err := first.PreviewTraining(ctx, u, id, sacs, 100, ""); err == nil || err.Error() != want {
			t.Errorf("previewing a full card: %v, want %q", err, want)
		}
	}
	checkBalance(t, s, ctx, u, 130)
	cardRow(t, first, ctx, sac) // still there
	if c := cardRow(t, during(s, 1, 2), ctx, id); c.Level != 5 || c.XP != 0 {
		t.Errorf("level %d with %d XP in week 2, want level 5 with none", c.Level, c.XP)
	}
}

func TestNoSeasonNoLimit(t *testing.T) {
	s, ctx := testService(t)
	early := &Service{Store: &store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: time.Now().Add(time.Hour)}}}
	for _, svc := range []*Service{s, early} { // no seasons, and none yet
		u := richPlayer(t, s, ctx, 5000)
		for r, xp := range map[engine.Rarity]int{engine.RarityBronze: 800, engine.RaritySilver: 1680, engine.RarityGold: 2880, engine.RarityLegend: 3600} {
			id := newCard(t, s, ctx, u, r, 1, 0)
			if c := cardRow(t, svc, ctx, id); c.LevelLimit != engine.LevelCap(r) {
				t.Errorf("a %s card's limit is %d, want its own maximum, %d", r, c.LevelLimit, engine.LevelCap(r))
			}
			dbExec(t, s, `UPDATE users SET training_xp = 5000 WHERE id = $1`, u.ID)
			c, res, err := svc.Train(ctx, u, id, nil, 5000, "power")
			if err != nil {
				t.Fatal(err)
			}
			if c.Level != engine.LevelCap(r) || c.XP != 0 || res.TrainingXPUsed != xp {
				t.Errorf("%s: level %d with %d XP for %d, want full for %d", r, c.Level, c.XP, res.TrainingXPUsed, xp)
			}
		}
	}
}

// The API runs every migration each time it starts.
func TestSeasonMigrationTwice(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 3, 50)
	if c := cardRow(t, s, ctx, id); c.KeptSeason != 0 {
		t.Errorf("a new card was kept in season %d", c.KeptSeason)
	}
	dbExec(t, s, `UPDATE cards SET kept_season = 1 WHERE id = $1`, id)
	dbExec(t, s, `INSERT INTO user_seasons (user_id, season, auto, credit, xp_dropped) VALUES ($1, 1, false, 100, 20)`, u.ID)
	dbExec(t, s, `INSERT INTO season_cards (user_id, season, card_id, fate, player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at)
		SELECT user_id, 1, id, 'trained', player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at FROM cards WHERE id = $1`, id)
	if err := s.Store.Migrate(ctx, filepath.Join("..", "..", "migrations", "015_seasons.sql")); err != nil {
		t.Fatal(err)
	}
	if c := cardRow(t, s, ctx, id); c.KeptSeason != 1 || c.Level != 3 || c.XP != 50 {
		t.Errorf("the migration changed the card: %+v", c)
	}
	count := func(table string) (n int) {
		if err := s.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, u.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if a, b := count("user_seasons"), count("season_cards"); a != 1 || b != 1 {
		t.Errorf("%d season records and %d card records left, want 1 and 1", a, b)
	}
	// One record per player and season is what makes a reset happen once.
	if _, err := s.Store.Pool.Exec(ctx, `INSERT INTO user_seasons (user_id, season) VALUES ($1, 1)`, u.ID); err == nil {
		t.Error("a second record for the same player and season was accepted")
	}
	dbExec(t, s, `DELETE FROM users WHERE id = $1`, u.ID)
	if a, b := count("user_seasons"), count("season_cards"); a != 0 || b != 0 {
		t.Errorf("%d season records and %d card records outlive their player", a, b)
	}
}
