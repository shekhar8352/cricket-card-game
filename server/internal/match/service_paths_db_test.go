package match

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

const (
	needsPath   = "Choose a training path for this card first"
	hasPath     = "This card already has a training path"
	changedPath = "You have already changed this card's path"
	wrongPath   = "That path is not for this card"
)

func checkPath(t *testing.T, s *Service, ctx context.Context, id uuid.UUID, path string, changed bool) {
	t.Helper()
	c, err := s.Store.CardByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Path != path || c.PathChanged != changed {
		t.Errorf("path %q, change used %v, want %q and %v", c.Path, c.PathChanged, path, changed)
	}
	if got := c.ToEngine().Path; got != path {
		t.Errorf("the card plays with path %q, want %q", got, path)
	}
}

func checkRefusal(t *testing.T, what string, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Errorf("%s: got %v, want %q", what, err, want)
	}
}

func setPath(t *testing.T, s *Service, ctx context.Context, u store.User, id uuid.UUID, path string) store.CardRow {
	t.Helper()
	c, err := s.SetPath(ctx, u, id, path)
	if err != nil {
		t.Fatalf("path %q: %v", path, err)
	}
	return c
}

// A page opened before paths existed sends none. It must lose nothing.
func TestRefusedTrainingSpendsNothing(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	id, sac := newCard(t, s, ctx, u, engine.RarityGold, 1, 0), newCard(t, s, ctx, u, engine.RarityBronze, 1, 0)
	_, _, err := s.Train(ctx, u, id, []uuid.UUID{sac}, 100, "")
	checkRefusal(t, "no path", err, needsPath)
	_, _, err = s.Train(ctx, u, id, []uuid.UUID{sac}, 100, "death") // a bowler's
	checkRefusal(t, "a bowler's path on a batter", err, wrongPath)
	checkCard(t, s, ctx, id, 1, 0)
	checkCard(t, s, ctx, sac, 1, 0)
	checkPath(t, s, ctx, id, "", false)
	checkBalance(t, s, ctx, u, 150)
}

func TestPreviewWorksBeforeAPathIsChosen(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 150)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	r, err := s.PreviewTraining(ctx, u, id, nil, 150, "")
	if err != nil || r.LevelAfter != 2 {
		t.Errorf("preview without a path: %+v, %v", r, err)
	}
	_, err = s.PreviewTraining(ctx, u, id, nil, 150, "death")
	checkRefusal(t, "previewing a bowler's path", err, wrongPath)
}

func TestTrainingSavesTheFirstPath(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 300)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	if _, _, err := s.Train(ctx, u, id, nil, 150, "power"); err != nil {
		t.Fatal(err)
	}
	checkCard(t, s, ctx, id, 2, 70)
	checkPath(t, s, ctx, id, "power", false) // the first pick is free

	_, _, err := s.Train(ctx, u, id, nil, 50, "spin")
	checkRefusal(t, "training with another path", err, hasPath)
	_, err = s.PreviewTraining(ctx, u, id, nil, 50, "spin")
	checkRefusal(t, "previewing another path", err, hasPath)
	for _, path := range []string{"", "power"} { // the card's own path needn't be sent
		if _, _, err := s.Train(ctx, u, id, nil, 50, path); err != nil {
			t.Errorf("training on with path %q: %v", path, err)
		}
	}
	checkPath(t, s, ctx, id, "power", false)
	checkBalance(t, s, ctx, u, 50)
}

// The rating shown after training includes the path being picked.
func TestTrainingResultUsesThePath(t *testing.T) {
	s, ctx := testService(t)
	u := richPlayer(t, s, ctx, 5000)
	id := newCard(t, s, ctx, u, engine.RarityLegend, 1, 0)
	c, err := s.Store.CardByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// Low technique and temperament, so this path pulls clearly ahead.
	c.Player.Attrs = engine.Attributes{Technique: 50, Power: 90, Timing: 90, VsPace: 90, VsSpin: 90, Temperament: 50, Running: 90}
	even, err := planTraining(c, nil, 5000, 5000, "")
	if err != nil {
		t.Fatal(err)
	}
	tech, err := planTraining(c, nil, 5000, 5000, "technician")
	if err != nil {
		t.Fatal(err)
	}
	if tech.OverallBefore != even.OverallBefore || tech.OverallAfter <= even.OverallAfter {
		t.Errorf("technician %+v against even growth %+v", tech, even)
	}
}

func TestPathChangesOnce(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 3, 40)
	setPath(t, s, ctx, u, id, "power")
	checkPath(t, s, ctx, id, "power", false)
	setPath(t, s, ctx, u, id, "power") // picking the same one costs nothing
	checkPath(t, s, ctx, id, "power", false)
	if c := setPath(t, s, ctx, u, id, "spin"); c.Path != "spin" || !c.PathChanged {
		t.Errorf("returned path %q, change used %v", c.Path, c.PathChanged)
	}
	checkPath(t, s, ctx, id, "spin", true)
	setPath(t, s, ctx, u, id, "spin")
	_, err := s.SetPath(ctx, u, id, "power")
	checkRefusal(t, "a second change", err, changedPath)
	checkPath(t, s, ctx, id, "spin", true)
	checkCard(t, s, ctx, id, 3, 40) // level and XP stay
}

func TestPathRefusals(t *testing.T) {
	s, ctx := testService(t)
	u, other := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	id, theirs := newCard(t, s, ctx, u, engine.RarityGold, 1, 0), newCard(t, s, ctx, other, engine.RarityGold, 1, 0)
	for _, path := range []string{"", "death", "nonsense", "Power"} {
		_, err := s.SetPath(ctx, u, id, path)
		checkRefusal(t, "path "+path, err, wrongPath)
	}
	if _, err := s.SetPath(ctx, u, theirs, "power"); !errors.Is(err, store.ErrNotOwned) {
		t.Errorf("another player's card: %v", err)
	}
	if _, err := s.PathOptions(ctx, u, theirs); !errors.Is(err, store.ErrNotOwned) {
		t.Errorf("another player's options: %v", err)
	}
	if _, err := s.SetPath(ctx, u, uuid.New(), "power"); err == nil {
		t.Error("set a path on a card that doesn't exist")
	}
	checkPath(t, s, ctx, id, "", false)
	checkPath(t, s, ctx, theirs, "", false)
}

// A fully trained card can't be trained, but can still take a path.
func TestPathAtLevelLimit(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityLegend, 10, 0)
	setPath(t, s, ctx, u, id, "power")
	setPath(t, s, ctx, u, id, "technician")
	checkPath(t, s, ctx, id, "technician", true)
	checkCard(t, s, ctx, id, 10, 0)
}

// Two taps at once must not use the one change twice.
func TestPathChangeTwiceAtOnce(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	for round := 0; round < 20; round++ {
		id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
		setPath(t, s, ctx, u, id, "power")
		to := []string{"spin", "pace"}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range to {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = s.SetPath(ctx, u, id, to[i])
			}()
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("want exactly one change to succeed, got %v and %v", errs[0], errs[1])
		}
		won := 0
		if errs[0] != nil {
			won = 1
		}
		checkPath(t, s, ctx, id, to[won], true)
	}
}

func TestPathOptions(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	for _, level := range []int{1, 10} {
		id := newCard(t, s, ctx, u, engine.RarityLegend, level, 0)
		got, err := s.PathOptions(ctx, u, id)
		if err != nil {
			t.Fatal(err)
		}
		c, err := s.Store.CardByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"", "power", "technician", "pace", "spin"}
		if len(got) != len(want) {
			t.Fatalf("options %+v, want %v", got, want)
		}
		for i, o := range got {
			e := c.ToEngine()
			e.Path = want[i]
			now := engine.Overall(e)
			e.Level = 10
			if o.ID != want[i] || o.Now != now || o.Full != engine.Overall(e) {
				t.Errorf("level %d option %d is %+v, want %s %d %d", level, i, o, want[i], now, engine.Overall(e))
			}
			if level == 1 && o.Now != got[0].Now {
				t.Errorf("a level 1 card rates %d on %q, want %d on every path", o.Now, o.ID, got[0].Now)
			}
		}
	}
}

// A match keeps the cards it was started with.
func TestLockedTeamKeepsOldPath(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	req, err := s.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.UUID{}
	for _, x := range parseIDs(req.CardIDs) {
		if c, err := s.Store.CardByID(ctx, x); err == nil && c.Player.Role == engine.RoleBAT {
			id = x
		}
	}
	setPath(t, s, ctx, u, id, "power")
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LockLineup(ctx, u, m.ID, req); err != nil {
		t.Fatal(err)
	}
	setPath(t, s, ctx, u, id, "spin")
	teams, err := s.Store.Lineups(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	var cards []engine.Card
	for _, l := range teams {
		if l.UserID == u.ID.String() {
			if err := json.Unmarshal(l.Snapshot, &cards); err != nil {
				t.Fatal(err)
			}
		}
	}
	if c := engine.CardByID(cards, id.String()); c == nil || c.Path != "power" {
		t.Errorf("the match's card is %+v, want it still on the power path", c)
	}
}

func TestMatchXPKeepsPath(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	setPath(t, s, ctx, u, id, "power")
	setPath(t, s, ctx, u, id, "pace")
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.RecordMatchXP(ctx, m.ID, u.ID, []store.MatchXPEntry{{CardID: id, Rating: 7, XP: 90}}, applyMatchXP); err != nil {
		t.Fatal(err)
	}
	checkCard(t, s, ctx, id, 2, 10)
	checkPath(t, s, ctx, id, "pace", true)
}

// The API runs every migration each time it starts.
func TestPathMigrationTwice(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	checkPath(t, s, ctx, id, "", false) // a new card has none
	setPath(t, s, ctx, u, id, "power")
	setPath(t, s, ctx, u, id, "spin")
	if err := s.Store.Migrate(ctx, filepath.Join("..", "..", "migrations", "014_training_paths.sql")); err != nil {
		t.Fatal(err)
	}
	checkPath(t, s, ctx, id, "spin", true)
}
