package match

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// finishGoals has u finish the first n goals of a season.
func finishGoals(t *testing.T, s *Service, ctx context.Context, u store.User, number, n int) {
	t.Helper()
	for i := range 10 { // no goal asks for more
		keys := map[string]string{}
		for _, g := range season.Goals[:n] {
			keys[g.ID] = fmt.Sprint("match ", i)
		}
		if _, _, err := s.Store.AddGoals(ctx, u.ID, number, keys); err != nil {
			t.Fatal(err)
		}
	}
	p := must(s.Store.GoalProgress(ctx, u.ID))
	if got := season.Finished(p[number]); got != n {
		t.Fatalf("%d goals finished in season %d, want %d", got, number, n)
	}
}

// noLegend checks that a claim is turned down for a reason a player can read,
// and that nothing changed.
func noLegend(t *testing.T, s *Service, ctx context.Context, u store.User, number int, playerID, want string, stale bool) {
	t.Helper()
	before := everything(t, s, u)
	_, err := s.ClaimLegend(ctx, u, number, playerID)
	var no *SeasonRefusal
	if !errors.As(err, &no) || !strings.Contains(no.Msg, want) || no.Stale != stale {
		t.Errorf("season %d, %s: %v (%+v), want %q, stale %v", number, playerID, err, no, want, stale)
	}
	if everything(t, s, u) != before {
		t.Errorf("season %d, %s: a refused claim changed something", number, playerID)
	}
}

// start has a club finish n goals in Season 1 and choose their 14 for Season 2.
func start(t *testing.T, s *Service, ctx context.Context, n int) (u store.User, chosen, kept []string) {
	t.Helper()
	u, chosen, kept, rest := club(t, s, ctx)
	finishGoals(t, s, ctx, u, 1, n)
	if _, err := s.ChooseSquad(ctx, u, choice(2, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	return u, chosen, kept
}

func TestClaimLegend(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 2, 1)
	u, chosen, _ := start(t, s, ctx, season.GoalsNeeded)
	before := map[uuid.UUID]store.CardRow{}
	for _, c := range mustCards(t, s, ctx, u) {
		before[c.ID] = c
	}
	won, err := s.ClaimLegend(ctx, u, 1, "shane-warne")
	if err != nil {
		t.Fatal(err)
	}
	if won.PlayerID != "shane-warne" || won.UserID != u.ID || won.Rarity != engine.RarityLegend || won.Level != 1 || won.XP != 0 || won.Path != "" || won.Player.Name != "Shane Warne" {
		t.Errorf("claimed %+v", won)
	}
	after := mustCards(t, s, ctx, u)
	if len(after) != len(chosen)+1 {
		t.Errorf("%d cards after the claim, want the %d and one more", len(after), len(chosen))
	}
	for _, c := range after {
		if c.ID != won.ID && !reflect.DeepEqual(before[c.ID], c) {
			t.Errorf("the claim changed %s", c.Player.Name)
		}
	}
	if got := must(s.Store.LegendsClaimed(ctx, u.ID)); !maps.Equal(got, map[int]string{1: "shane-warne"}) {
		t.Errorf("claims on record: %v", got)
	}
	if n := count(t, s, `SELECT count(*) FROM season_legends WHERE user_id = $1 AND card_id = $2`, u.ID, won.ID); n != 1 {
		t.Errorf("%d records name the new card, want 1", n)
	}
}

func TestClaimRefused(t *testing.T) {
	s, ctx := testService(t)
	noSeasons := s
	s = during(s, 2, 1)
	u, _, _ := start(t, s, ctx, season.GoalsNeeded)
	noLegend(t, noSeasons, ctx, u, 1, "shane-warne", "No season has started yet", true)
	for _, id := range []string{"ab-de-villiers", "virat-kohli", "nobody", ""} {
		noLegend(t, s, ctx, u, 1, id, "isn't one of Season 1's legends", false)
	}
	for _, n := range []int{0, -4} {
		noLegend(t, s, ctx, u, n, "shane-warne", "There is no Season", false)
	}
	finishGoals(t, s, ctx, u, 2, len(season.Goals))
	noLegend(t, s, ctx, u, 2, "ab-de-villiers", "Season 2 hasn't ended yet", false)
	noLegend(t, s, ctx, u, 5, "shane-warne", "Season 5 hasn't ended yet", false)

	short, _, _ := start(t, s, ctx, season.GoalsNeeded-1)
	noLegend(t, s, ctx, short, 1, "shane-warne", "You finished 15 goals in Season 1. A legend needs 16", false)

	waiting, _, _, _ := club(t, s, ctx)
	finishGoals(t, s, ctx, waiting, 1, season.GoalsNeeded)
	noLegend(t, s, ctx, waiting, 1, "shane-warne", "Choose your 14 for Season 2 first", true)
}

// A button pressed twice, or two tabs open on different legends.
func TestClaimOnce(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 2, 1)
	u, chosen, _ := start(t, s, ctx, season.GoalsNeeded)
	errs := make([]error, 10)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.ClaimLegend(ctx, u, 1, seedcatalog.LegendsOf(1)[i%3].PlayerID)
		}()
	}
	wg.Wait()
	worked := 0
	for _, err := range errs {
		var no *SeasonRefusal
		switch {
		case err == nil:
			worked++
		case !errors.As(err, &no) || !no.Stale || !strings.Contains(no.Msg, "already chosen your legend for Season 1"):
			t.Errorf("got %v, want already chosen", err)
		}
	}
	if worked != 1 {
		t.Errorf("%d claims went through, want 1", worked)
	}
	if n := len(mustCards(t, s, ctx, u)); n != len(chosen)+1 {
		t.Errorf("%d cards, want %d", n, len(chosen)+1)
	}
	if n := count(t, s, `SELECT count(*) FROM season_legends WHERE user_id = $1`, u.ID); n != 1 {
		t.Errorf("%d claims on record, want 1", n)
	}
	// Losing the card doesn't give the choice back.
	dbExec(t, s, `DELETE FROM cards WHERE user_id = $1 AND player_id IN (SELECT player_id FROM season_legends WHERE user_id = $1)`, u.ID)
	noLegend(t, s, ctx, u, 1, "shane-warne", "already chosen your legend for Season 1", true)
}

// The second of two overlapping claims waits for the first, then hears that the
// choice is made.
func TestSecondClaimWaits(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 2, 1)
	u, chosen, _ := start(t, s, ctx, season.GoalsNeeded)
	second := make(chan error, 1)
	if _, err := s.Store.ClaimLegend(ctx, u.ID, 1, "shane-warne", func(map[string]int, int) error {
		go func() {
			_, err := s.ClaimLegend(ctx, u, 1, "jacques-kallis")
			second <- err
		}()
		select {
		case err := <-second:
			t.Errorf("the second claim didn't wait: %v", err)
			second <- err
		case <-time.After(300 * time.Millisecond):
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
	var no *SeasonRefusal
	if err := <-second; !errors.As(err, &no) || !strings.Contains(no.Msg, "already chosen your legend") {
		t.Errorf("the second claim got %v, want already chosen", err)
	}
	if n := len(mustCards(t, s, ctx, u)); n != len(chosen)+1 {
		t.Errorf("%d cards, want %d", n, len(chosen)+1)
	}
}

// A claim and a reset at the same moment: the new card is never one the player
// didn't see on the list they confirmed.
func TestClaimDuringAReset(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 2, 1)
	for range 10 {
		u, chosen, kept, rest := club(t, s, ctx)
		finishGoals(t, s, ctx, u, 1, season.GoalsNeeded)
		var claim, reset error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, claim = s.ClaimLegend(ctx, u, 1, "shane-warne")
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, reset = s.ChooseSquad(ctx, u, choice(2, chosen, kept, rest), false)
		}()
		wg.Wait()
		if reset != nil {
			t.Fatal(reset)
		}
		want := 14
		var no *SeasonRefusal
		if claim == nil {
			want++
		} else if !errors.As(claim, &no) || !strings.Contains(no.Msg, "Choose your 14") {
			t.Fatal(claim)
		}
		if n := len(mustCards(t, s, ctx, u)); n != want {
			t.Errorf("%d cards, want %d (claim: %v)", n, want, claim)
		}
	}
}

func TestClaimLate(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 3, 2) // Season 2 went by without them
	u, chosen, kept, rest := club(t, s, ctx)
	finishGoals(t, s, ctx, u, 1, season.GoalsNeeded)
	noLegend(t, s, ctx, u, 1, "sachin-tendulkar", "Choose your 14 for Season 3 first", true)
	if _, err := s.ChooseSquad(ctx, u, choice(3, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimLegend(ctx, u, 1, "sachin-tendulkar"); err != nil {
		t.Error(err)
	}
	noLegend(t, s, ctx, u, 2, "ab-de-villiers", "You finished 0 goals in Season 2", false)
}

func TestClaimTwoSeasons(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 3, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	finishGoals(t, s, ctx, u, 1, season.GoalsNeeded)
	finishGoals(t, s, ctx, u, 2, season.GoalsNeeded)
	if _, err := s.ChooseSquad(ctx, u, choice(3, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	for n, id := range map[int]string{2: "yuvraj-singh", 1: "jacques-kallis"} {
		if _, err := s.ClaimLegend(ctx, u, n, id); err != nil {
			t.Errorf("season %d: %v", n, err)
		}
	}
	if got := must(s.Store.LegendsClaimed(ctx, u.ID)); !maps.Equal(got, map[int]string{1: "jacques-kallis", 2: "yuvraj-singh"}) {
		t.Errorf("claims on record: %v", got)
	}
	if n := len(mustCards(t, s, ctx, u)); n != 16 {
		t.Errorf("%d cards, want 16", n)
	}
}

// Someone who joined during a season can earn its legend like anyone else.
func TestClaimAfterJoiningMidSeason(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 2, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	dbExec(t, s, `UPDATE users SET created_at = now() - interval '10 days' WHERE id = $1`, u.ID)
	u = must(s.Store.UserByID(ctx, u.ID))
	finishGoals(t, s, ctx, u, 1, season.GoalsNeeded)
	noLegend(t, s, ctx, u, 1, "shane-warne", "Choose your 14 for Season 2 first", true)
	if _, err := s.ChooseSquad(ctx, u, choice(2, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimLegend(ctx, u, 1, "shane-warne"); err != nil {
		t.Error(err)
	}
}

func TestLegendIsACard(t *testing.T) {
	s, ctx := testService(t)
	s2, s3 := during(s, 2, 1), during(s, 3, 1)
	// claimed is a player with Warne and one other bowler, so that Warne has to play.
	claimed := func() (u store.User, chosen []string, warne string) {
		u, chosen, _ = start(t, s2, ctx, season.GoalsNeeded)
		won := must(s2.ClaimLegend(ctx, u, 1, "shane-warne"))
		for _, id := range chosen[11:] {
			dbExec(t, s, `DELETE FROM cards WHERE id = $1`, id)
		}
		return u, chosen[:11], won.ID.String()
	}

	u, chosen, warne := claimed()
	m := botMatchAtCall(t, s2, ctx, u)
	_, cs := savedCards(t, s2, ctx, m.ID, u.ID.String())
	if !slices.ContainsFunc(cs, func(c engine.Card) bool { return c.ID == warne }) {
		t.Fatal("the legend isn't in the team")
	}
	playOut(t, s2, ctx, u, m, nil)
	dbExec(t, s, `DELETE FROM cards WHERE user_id = $1 AND id <> ALL($2::uuid[])`, u.ID, append(slices.Clone(chosen), warne)) // any card it won

	fuel := own(t, s2, ctx, u, byRole(t, s, ctx, engine.RoleBAT)[9], engine.RarityLegend, 3)
	if _, _, err := s2.Train(ctx, u, uuid.MustParse(warne), parseIDs([]string{fuel}), 0, "control"); err != nil {
		t.Fatal(err)
	}
	trained := cardRow(t, s2, ctx, uuid.MustParse(warne))
	if trained.Level < 2 || trained.Path != "control" {
		t.Errorf("after training: level %d, path %q", trained.Level, trained.Path)
	}

	// It takes one of the two Legend places in the next 14, and can stay trained.
	c := nextChoice(t, s3, ctx, u, 3, nil)
	all := slices.Concat(c.CardIDs, c.LoseIDs)
	three := append(slices.Clone(chosen), warne)
	refused(t, s3, ctx, u, choice(3, three, nil, slices.DeleteFunc(slices.Clone(all), func(id string) bool { return slices.Contains(three, id) })), "Legend", false)
	two := slices.DeleteFunc(slices.Clone(three), func(id string) bool { return id == chosen[1] })
	lose := slices.DeleteFunc(slices.Clone(all), func(id string) bool { return slices.Contains(two, id) })
	if _, err := s3.ChooseSquad(ctx, u, choice(3, two, []string{chosen[2], warne}, lose), false); err != nil {
		t.Fatal(err)
	}
	if got := cardRow(t, s3, ctx, uuid.MustParse(warne)); got.Level != trained.Level || got.KeptSeason != 3 {
		t.Errorf("kept legend: level %d, kept in season %d, want level %d and season 3", got.Level, got.KeptSeason, trained.Level)
	}

	// Or it is lost with the others, and doesn't come back.
	u, chosen, warne = claimed()
	c = nextChoice(t, s3, ctx, u, 3, nil)
	two = append(slices.Clone(chosen), own(t, s3, ctx, u, byRole(t, s, ctx, engine.RoleBOWL)[8], engine.RarityBronze, 1))
	if _, err := s3.ChooseSquad(ctx, u, choice(3, two, nil, []string{warne}), false); err != nil {
		t.Fatal(err)
	}
	noLegend(t, s3, ctx, u, 1, "shane-warne", "already chosen your legend for Season 1", true)

	// And it can be used up as fuel.
	u, chosen, warne = claimed()
	own(t, s2, ctx, u, byRole(t, s, ctx, engine.RoleBOWL)[8], engine.RarityBronze, 1)
	checkTraining(t, s2, ctx, u, chosen[0], "", warne)
}

func TestAddGoals(t *testing.T) {
	s, ctx := testService(t)
	u, other := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	add := func(number int, keys, want map[string]string, progress map[string]int) {
		t.Helper()
		got, added, err := s.Store.AddGoals(ctx, u.ID, number, keys)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got, progress) {
			t.Errorf("season %d, %v: progress %v, want %v", number, keys, got, progress)
		}
		if len(added) != len(want) {
			t.Errorf("season %d, %v: moved %v, want %v", number, keys, added, want)
		}
		for _, id := range added {
			if _, ok := want[id]; !ok {
				t.Errorf("season %d, %v: moved %s", number, keys, id)
			}
		}
	}
	type m = map[string]string
	type p = map[string]int
	add(1, nil, nil, p{})
	add(1, m{"win": "a", "captains": "kohli"}, m{"win": "", "captains": ""}, p{"win": 1, "captains": 1})
	add(1, m{"win": "a", "captains": "kohli"}, nil, p{"win": 1, "captains": 1})          // the same match again
	add(1, m{"win": "b", "captains": "kohli"}, m{"win": ""}, p{"win": 2, "captains": 1}) // the same captain
	add(1, m{"win": "c", "captains": "dhoni"}, m{"win": "", "captains": ""}, p{"win": 3, "captains": 2})
	add(1, m{"hold": "c", "nonsense": "c"}, m{"hold": ""}, p{"win": 3, "captains": 2, "hold": 1}) // no such goal
	add(1, m{"hold": "d"}, nil, p{"win": 3, "captains": 2, "hold": 1})                            // finished: once is enough
	add(2, m{"win": "a"}, m{"win": ""}, p{"win": 1})
	if got := must(s.Store.GoalProgress(ctx, u.ID)); len(got) != 2 || got[1]["win"] != 3 || got[2]["win"] != 1 {
		t.Errorf("progress %v", got)
	}
	if got := must(s.Store.GoalProgress(ctx, other.ID)); len(got) != 0 {
		t.Errorf("another player has progress %v", got)
	}
}

func TestGoalsMigrationTwice(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 2, 1)
	u, _, _ := start(t, s, ctx, season.GoalsNeeded)
	if _, err := s.ClaimLegend(ctx, u, 1, "shane-warne"); err != nil {
		t.Fatal(err)
	}
	before := everything(t, s, u)
	if err := s.Store.Migrate(ctx, filepath.Join("..", "..", "migrations", "017_season_goals.sql")); err != nil {
		t.Fatal(err)
	}
	if everything(t, s, u) != before {
		t.Error("running the migration again changed something")
	}
	dbExec(t, s, `DELETE FROM users WHERE id = $1`, u.ID)
	if n := count(t, s, `SELECT (SELECT count(*) FROM season_goals WHERE user_id = $1) + (SELECT count(*) FROM season_legends WHERE user_id = $1)`, u.ID); n != 0 {
		t.Errorf("%d records left of a deleted player", n)
	}
}
