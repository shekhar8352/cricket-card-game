package match

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// veteran is a player from before the seasons, with no cards.
func veteran(t *testing.T, s *Service, ctx context.Context) store.User {
	t.Helper()
	u := newPlayer(t, s, ctx)
	dbExec(t, s, `DELETE FROM cards WHERE user_id = $1`, u.ID)
	dbExec(t, s, `UPDATE users SET created_at = now() - interval '2 years', training_xp = 700, arena = 'Silver', best_trophies = trophies, best_at = now() WHERE id = $1`, u.ID)
	u, err := s.Store.UserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

var pathOf = map[engine.Role]string{engine.RoleBAT: "power", engine.RoleWK: "gloves", engine.RoleAR: "batting", engine.RoleBOWL: "control"}

// own gives u a card with some history.
func own(t *testing.T, s *Service, ctx context.Context, u store.User, player engine.Card, r engine.Rarity, level int) string {
	t.Helper()
	c, err := s.Store.InsertCard(ctx, u.ID, player.PlayerID, r, level)
	if err != nil {
		t.Fatal(err)
	}
	dbExec(t, s, `UPDATE cards SET xp = 10, path = $2, path_changed = true, captain_rep = 7, fully_trained = true WHERE id = $1`, c.ID, pathOf[player.Role])
	return c.ID.String()
}

// club is a veteran with 20 different cricketers: a full 14 at level 2, but for a
// batter and a bowler at level 6, and six that don't fit.
func club(t *testing.T, s *Service, ctx context.Context) (u store.User, chosen, kept, rest []string) {
	t.Helper()
	u = veteran(t, s, ctx)
	bat, wk, ar, bowl := byRole(t, s, ctx, engine.RoleBAT), byRole(t, s, ctx, engine.RoleWK), byRole(t, s, ctx, engine.RoleAR), byRole(t, s, ctx, engine.RoleBOWL)
	for i, p := range slices.Concat(bat[:5], wk[:2], ar[:3], bowl[:4]) {
		r, level := engine.RarityLegend, 2
		switch {
		case i >= 12:
			r = engine.RarityBronze
		case i >= 8:
			r = engine.RaritySilver
		case i >= 2:
			r = engine.RarityGold
		}
		if i == 0 {
			level = 6
		}
		if i == 10 {
			level = 6 // a Silver bowler
		}
		chosen = append(chosen, own(t, s, ctx, u, p, r, level))
	}
	for _, p := range slices.Concat(bat[5:7], wk[2:3], ar[3:4], bowl[4:6]) {
		rest = append(rest, own(t, s, ctx, u, p, engine.RarityGold, 2))
	}
	return u, chosen, []string{chosen[0], chosen[10]}, rest
}

func choice(number int, chosen, kept, lost []string) SeasonChoice {
	return SeasonChoice{Season: number, CardIDs: chosen, KeepIDs: kept, LoseIDs: lost}
}

// everything is all a player has that a reset can touch.
func everything(t *testing.T, s *Service, u store.User) string {
	t.Helper()
	var out string
	if err := s.Store.Pool.QueryRow(context.Background(), `
		SELECT coalesce((SELECT string_agg(c::text, E'\n' ORDER BY id) FROM cards c WHERE user_id = $1), '')
			|| coalesce((SELECT string_agg(x::text, E'\n' ORDER BY season) FROM user_seasons x WHERE user_id = $1), '')
			|| coalesce((SELECT string_agg(x::text, E'\n' ORDER BY season, card_id) FROM season_cards x WHERE user_id = $1), '')
			|| coalesce((SELECT string_agg(x::text, E'\n' ORDER BY season, goal, key) FROM season_goals x WHERE user_id = $1), '')
			|| coalesce((SELECT string_agg(x::text, E'\n' ORDER BY season) FROM season_legends x WHERE user_id = $1), '')
			|| (SELECT concat_ws(' ', training_xp, trophies, arena, best_trophies, best_at) FROM users WHERE id = $1)
			|| coalesce((SELECT string_agg(id::text || status, E'\n' ORDER BY id) FROM matches WHERE home_user_id = $1), '')`, u.ID).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// refused checks that a choice is turned down for a reason a player can read,
// and that nothing changed.
func refused(t *testing.T, s *Service, ctx context.Context, u store.User, c SeasonChoice, want string, stale bool) {
	t.Helper()
	before := everything(t, s, u)
	for _, dry := range []bool{true, false} {
		_, err := s.ChooseSquad(ctx, u, c, dry)
		var no *SeasonRefusal
		if !errors.As(err, &no) || !strings.Contains(no.Msg, want) || no.Stale != stale {
			t.Errorf("dry run %v: %v (%+v), want %q, stale %v", dry, err, no, want, stale)
		}
	}
	if everything(t, s, u) != before {
		t.Error("a refused choice changed something")
	}
}

func count(t *testing.T, s *Service, sql string, args ...any) (n int) {
	t.Helper()
	if err := s.Store.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func owes(t *testing.T, s *Service, ctx context.Context, u store.User) bool {
	t.Helper()
	_, o, err := s.OwesChoice(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestChooseSquad(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	before := map[uuid.UUID]store.CardRow{}
	for _, c := range mustCards(t, s, ctx, u) {
		before[c.ID] = c
	}
	if !owes(t, s, ctx, u) {
		t.Fatal("a player from before the season owes nothing")
	}
	out, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false)
	if err != nil {
		t.Fatal(err)
	}
	// 18 cards at level 2 with 10 XP hold 90 each: 1,620, of which 20% is 324.
	if want := (SeasonOutcome{Credit: 324, XPDropped: 700, Kept: 2, Reset: 12, Lost: 6, TrophiesBefore: 500, TrophiesAfter: 500}); out != want {
		t.Errorf("outcome %+v, want %+v", out, want)
	}
	if owes(t, s, ctx, u) {
		t.Error("still owes a choice")
	}
	after := mustCards(t, s, ctx, u)
	if len(after) != 14 {
		t.Fatalf("%d cards left, want 14", len(after))
	}
	for _, c := range after {
		id, was := c.ID.String(), before[c.ID]
		if !slices.Contains(chosen, id) {
			t.Fatalf("%s was not chosen but is still there", id)
		}
		if c.Rarity != was.Rarity || c.CaptainRep != 7 || !c.FullyTrained || !c.CreatedAt.Equal(was.CreatedAt) || c.PathChanged {
			t.Errorf("%s: rarity, badge, reputation or age changed, or no path change: %+v", c.Player.Name, c)
		}
		if slices.Contains(kept, id) {
			if c.Level != 6 || c.XP != 10 || c.Path != was.Path || c.KeptSeason != 1 || c.LevelLimit != engine.LevelCap(c.Rarity) {
				t.Errorf("%s should have stayed trained: %+v", c.Player.Name, c)
			}
		} else if c.Level != 1 || c.XP != 0 || c.Path != "" || c.KeptSeason != 0 || c.LevelLimit != 4 {
			t.Errorf("%s should have been reset: %+v", c.Player.Name, c)
		}
	}
	checkBalance(t, s, ctx, u, 324)
	for fate, want := range map[string]int{"lost": 6, "reset": 12, "trained": 2} {
		if n := count(t, s, `SELECT count(*) FROM season_cards WHERE user_id = $1 AND season = 1 AND fate = $2`, u.ID, fate); n != want {
			t.Errorf("%d cards recorded as %s, want %d", n, fate, want)
		}
	}
	// The record is of the cards as they were.
	if n := count(t, s, `SELECT count(*) FROM season_cards WHERE user_id = $1 AND xp = 10 AND path_changed AND captain_rep = 7 AND fully_trained AND level IN (2, 6)`, u.ID); n != 20 {
		t.Errorf("%d of 20 cards recorded as they were", n)
	}
	if n := count(t, s, `SELECT count(*) FROM user_seasons WHERE user_id = $1 AND season = 1 AND NOT auto AND credit = 324 AND xp_dropped = 700`, u.ID); n != 1 {
		t.Errorf("%d right records of the choice, want 1", n)
	}
}

func TestChooseSquadChecksTheRules(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	refused(t, s, ctx, u, choice(1, chosen[1:], kept[1:], append(slices.Clone(rest), chosen[0])), "still have room for", false)
	refused(t, s, ctx, u, choice(1, chosen, []string{chosen[0], chosen[1]}, rest), "one batter or keeper", false)
	refused(t, s, ctx, u, choice(1, chosen, []string{rest[0]}, rest), "one of your 14", false)
	refused(t, s, ctx, u, choice(1, append(slices.Clone(chosen), rest[0]), kept, rest[1:]), "at most", false)
}

func TestResetHappensOnce(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false)
		}()
	}
	wg.Wait()
	worked := 0
	for _, err := range errs {
		var no *SeasonRefusal
		switch {
		case err == nil:
			worked++
		case !errors.As(err, &no) || !no.Stale || !strings.Contains(no.Msg, "already chosen"):
			t.Errorf("got %v, want already chosen", err)
		}
	}
	if worked != 1 {
		t.Errorf("%d choices went through, want 1", worked)
	}
	checkBalance(t, s, ctx, u, 324)
	after := everything(t, s, u)

	// A restart runs every migration again, on a new service.
	migs, _ := filepath.Glob(filepath.Join("..", "..", "migrations", "*.sql"))
	sort.Strings(migs)
	for _, m := range migs {
		if err := s.Store.Migrate(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	s = during(s, 1, 1)
	if owes(t, s, ctx, u) || everything(t, s, u) != after {
		t.Error("a restart undid or repeated the reset")
	}
	refused(t, s, ctx, u, choice(1, chosen, kept, nil), "already chosen", true)
}

// The player confirms a list. A card they haven't seen on it can't be lost.
func TestNewCardStopsTheReset(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	won := own(t, s, ctx, u, byRole(t, s, ctx, engine.RoleBAT)[9], engine.RarityGold, 1)
	refused(t, s, ctx, u, choice(1, chosen, kept, rest), "Your cards have changed. Check the list again", true)
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, append(rest, won)), false); err != nil {
		t.Errorf("with the new card on the list: %v", err)
	}
}

func TestLoseListMustMatch(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	other := newPlayer(t, s, ctx)
	theirs := mustCards(t, s, ctx, other)[0].ID.String()
	const stale = "Your cards have changed"
	refused(t, s, ctx, u, choice(1, chosen, kept, rest[1:]), stale, true)
	refused(t, s, ctx, u, choice(1, chosen, kept, append(slices.Clone(rest), uuid.NewString())), stale, true)
	refused(t, s, ctx, u, choice(1, chosen, kept, append(slices.Clone(rest), theirs)), stale, true)
	refused(t, s, ctx, u, choice(1, append(chosen[:13:13], theirs), kept, append(slices.Clone(rest), chosen[13])), stale, true)
	refused(t, s, ctx, u, choice(1, chosen, []string{theirs}, rest), "one of your 14", false)
	refused(t, s, ctx, u, choice(1, chosen, kept, append(slices.Clone(rest), chosen[0])), stale, true) // kept and lost
	refused(t, s, ctx, u, choice(1, chosen, kept, append(rest[:5:5], rest[0])), stale, true)           // one twice, one missing
	refused(t, s, ctx, u, choice(1, chosen, kept, append(rest[:5:5], "nonsense")), stale, true)
	if _, err := s.Store.CardByID(ctx, uuid.MustParse(theirs)); err != nil {
		t.Errorf("the other player's card: %v", err)
	}
}

// A match can finish and pay a card while the reset is running.
func TestCardWonDuringTheResetSurvives(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	player := byRole(t, s, ctx, engine.RoleBAT)[9].PlayerID
	won := make(chan store.CardRow, 1)
	err := s.Store.ResetForSeason(ctx, u.ID, 1, func(owned []store.CardRow, now store.Balance) (store.ResetPlan, error) {
		if len(owned) != 20 || now != (store.Balance{TrainingXP: 700, Trophies: 500}) {
			t.Errorf("%d cards and %+v, want 20, 700 training XP and 500 trophies", len(owned), now)
		}
		started := make(chan struct{})
		go func() {
			close(started)
			c, err := s.Store.InsertCard(ctx, u.ID, player, engine.RarityGold, 1)
			if err != nil {
				t.Errorf("the win's card: %v", err)
			}
			won <- c
		}()
		<-started
		select { // it has to wait: the player is held until the reset ends
		case c := <-won:
			t.Error("a card arrived in the middle of the reset")
			won <- c
		case <-time.After(150 * time.Millisecond):
		}
		reset := slices.DeleteFunc(parseIDs(chosen), func(id uuid.UUID) bool { return slices.Contains(kept, id.String()) })
		return store.ResetPlan{Lost: parseIDs(rest), Reset: reset, Trained: parseIDs(kept)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c := <-won
	if got := cardRow(t, s, ctx, c.ID); got.Level != 1 {
		t.Errorf("the new card is level %d", got.Level)
	}
	if n := len(mustCards(t, s, ctx, u)); n != 15 {
		t.Errorf("%d cards, want the 14 and the new one", n)
	}
}

// Whatever a plan says, a card it doesn't mention stops the reset.
func TestResetPlanMustCoverEveryCard(t *testing.T) {
	s, ctx := testService(t)
	u, chosen, kept, rest := club(t, s, ctx)
	before := everything(t, s, u)
	for name, p := range map[string]store.ResetPlan{
		"a card missing": {Lost: parseIDs(rest), Reset: parseIDs(chosen[1:])},
		"a card twice":   {Lost: parseIDs(rest), Reset: parseIDs(chosen), Trained: parseIDs(kept)},
		"no such card":   {Lost: append(parseIDs(rest[1:]), uuid.New()), Reset: parseIDs(chosen)},
	} {
		if err := s.Store.ResetForSeason(ctx, u.ID, 1, func([]store.CardRow, store.Balance) (store.ResetPlan, error) { return p, nil }); err == nil {
			t.Errorf("%s: went through", name)
		}
		if everything(t, s, u) != before {
			t.Fatalf("%s: something changed", name)
		}
	}
}

func TestFailureChangesNothing(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	m, _, err := off.CreateBotMatch(ctx, u) // from before the season
	if err != nil {
		t.Fatal(err)
	}
	before := everything(t, s, u)
	drop := failOn(t, s, m.ID, "true") // cancelling this match is the last thing a reset does
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err == nil {
		t.Fatal("the failure was hidden")
	}
	if everything(t, s, u) != before || !owes(t, s, ctx, u) {
		t.Fatal("a failed reset changed something")
	}
	drop()
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Errorf("trying again: %v", err)
	}
	if got := reload(t, s, m.ID).Status; got != StatusCancelled {
		t.Errorf("last season's bot match is %s, want %s", got, StatusCancelled)
	}
}

// Only bot matches nobody has started are cancelled.
func TestOtherMatchesAreNotCancelled(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	playing := botMatchAtCall(t, off, ctx, u) // from before the season
	friend := newPlayer(t, s, ctx)
	room, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, AwayUserID: &friend.ID, Status: StatusLineup, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	theirs, _, err := s.CreateBotMatch(ctx, friend)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[uuid.UUID]string{playing.ID: StatusAwaitingCall, room.ID: StatusLineup, theirs.ID: StatusLineup} {
		if got := reload(t, s, id).Status; got != want {
			t.Errorf("a match that was %s is now %s", want, got)
		}
	}
}

// nextChoice is what the player's page suggests, as they would send it back.
func nextChoice(t *testing.T, s *Service, ctx context.Context, u store.User, number int, kept []string) SeasonChoice {
	t.Helper()
	v, err := s.SeasonFor(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if v.Suggestion == nil {
		t.Fatal("nothing suggested")
	}
	if kept == nil {
		kept = v.Suggestion.KeepIDs
	}
	var lost []string
	for _, c := range mustCards(t, s, ctx, u) {
		if id := c.ID.String(); !slices.Contains(v.Suggestion.CardIDs, id) {
			lost = append(lost, id)
		}
	}
	return choice(number, v.Suggestion.CardIDs, kept, lost)
}

func TestKeptCardIsBarredNextSeason(t *testing.T) {
	s, ctx := testService(t)
	first, second, third := during(s, 1, 1), during(s, 2, 1), during(s, 3, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	if _, err := first.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	v, err := second.SeasonFor(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(slices.Values(v.Barred)); !slices.Equal(got, slices.Sorted(slices.Values(kept))) {
		t.Errorf("season 2 bars %v, want %v", got, kept)
	}
	for _, id := range v.Suggestion.KeepIDs {
		if slices.Contains(kept, id) {
			t.Errorf("season 2 suggests keeping %s trained again", id)
		}
	}
	refused(t, second, ctx, u, choice(2, chosen, kept[:1], nil), "stayed trained last season", false)
	if _, err := second.ChooseSquad(ctx, u, choice(2, chosen, []string{chosen[1]}, nil), false); err != nil {
		t.Fatal(err)
	}
	if c := cardRow(t, second, ctx, uuid.MustParse(kept[0])); c.Level != 1 {
		t.Errorf("the card kept last season is level %d, want it reset", c.Level)
	}
	if _, err := third.ChooseSquad(ctx, u, choice(3, chosen, kept[:1], nil), false); err != nil {
		t.Errorf("season 3: %v", err)
	}
}

func TestMissedSeason(t *testing.T) {
	s, ctx := testService(t)
	third := during(s, 3, 2)
	u, chosen, kept, rest := club(t, s, ctx)
	if _, err := during(s, 1, 1).ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	refused(t, third, ctx, u, choice(2, chosen, nil, nil), "another season", true)
	// Kept in season 1, not in season 2, so it may stay trained in season 3.
	if _, err := third.ChooseSquad(ctx, u, choice(3, chosen, kept, nil), false); err != nil {
		t.Fatal(err)
	}
	if owes(t, third, ctx, u) {
		t.Error("one choice was not enough")
	}
}

func TestNewAccountOwesNothing(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 2)
	u := newPlayer(t, s, ctx)
	if owes(t, s, ctx, u) {
		t.Error("an account made during the season owes a choice")
	}
	all := strsOf(mustCards(t, s, ctx, u))
	refused(t, s, ctx, u, choice(1, all, nil, nil), "don't need to choose", true)
	// Season 2 started an hour ago; the account is from the day before.
	dbExec(t, s, `UPDATE users SET created_at = now() - interval '1 day' WHERE id = $1`, u.ID)
	u, err := s.Store.UserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !owes(t, during(s, 2, 1), ctx, u) {
		t.Error("an account from season 1 owes nothing for season 2")
	}
}

func strsOf(cs []store.CardRow) (out []string) {
	for _, c := range cs {
		out = append(out, c.ID.String())
	}
	return out
}

// The badge reaches the suggestion: of two copies, the one that has it is chosen.
func TestSuggestionKeepsTheBadgeCopy(t *testing.T) {
	s, ctx := testService(t)
	now := during(s, 1, 1)
	u := veteran(t, s, ctx)
	best := slices.MaxFunc(byRole(t, s, ctx, engine.RoleBAT), func(a, b engine.Card) int {
		return engine.Overall(a) - engine.Overall(b)
	})
	var copies []string // the one with the badge is neither the first nor the last
	for range 3 {
		copies = append(copies, own(t, s, ctx, u, best, engine.RarityGold, 1))
	}
	slices.Sort(copies)
	dbExec(t, s, `UPDATE cards SET fully_trained = (id = $1) WHERE user_id = $2`, copies[1], u.ID)
	v, err := now.SeasonFor(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range copies {
		if got := slices.Contains(v.Suggestion.CardIDs, id); got != (i == 1) {
			t.Errorf("copy %d chosen: %v", i, got)
		}
	}
}

func TestCreditOnlyInSeasonOne(t *testing.T) {
	s, ctx := testService(t)
	second := during(s, 2, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	for number, want := range map[int][2]int{1: {season.CreditShare, season.CreditMax}, 2: {}} {
		v, err := during(s, number, 1).SeasonFor(ctx, u)
		if got := [2]int{v.CreditShare, v.CreditMax}; err != nil || got != want {
			t.Errorf("season %d promises %v, %v, want %v", number, got, err, want)
		}
	}
	out, err := second.ChooseSquad(ctx, u, choice(2, chosen, kept, rest), false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Credit != 0 || out.XPDropped != 700 {
		t.Errorf("season 2 gives %+v, want no credit and 700 dropped", out)
	}
	checkBalance(t, s, ctx, u, 0)
}

// onlyLegends is a veteran whose only keeper, all-rounder and bowlers are Legends.
func onlyLegends(t *testing.T, s *Service, ctx context.Context) store.User {
	t.Helper()
	u := veteran(t, s, ctx)
	bat, bowl := byRole(t, s, ctx, engine.RoleBAT), byRole(t, s, ctx, engine.RoleBOWL)
	for _, p := range bat[:3] {
		own(t, s, ctx, u, p, engine.RarityGold, 3)
	}
	for _, p := range []engine.Card{byRole(t, s, ctx, engine.RoleWK)[0], byRole(t, s, ctx, engine.RoleAR)[0], bowl[0], bowl[1]} {
		own(t, s, ctx, u, p, engine.RarityLegend, 9)
	}
	return u
}

func TestOnlyLegendsStillPlays(t *testing.T) {
	s, ctx := testService(t)
	now := during(s, 1, 1)
	u := onlyLegends(t, s, ctx)

	// Nothing is given before the season, only on the way to a choice.
	soon := &Service{Store: &store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: time.Now().Add(24 * time.Hour)}}}
	if v, err := soon.SeasonFor(ctx, u); err != nil || v.Suggestion != nil || len(mustCards(t, s, ctx, u)) != 7 {
		t.Errorf("before the season: %+v, %v", v, err)
	}

	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := now.SeasonFor(ctx, u); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	free := 0
	for _, c := range mustCards(t, s, ctx, u) {
		if c.Rarity == engine.RarityBronze && c.Level == 1 && c.XP == 0 && c.Player.Role != engine.RoleBAT {
			free++
		}
	}
	if n := len(mustCards(t, s, ctx, u)); free != 2 || n != 9 {
		t.Fatalf("%d free cards, %d in all, want 2 and 9", free, n)
	}
	if _, err := now.ChooseSquad(ctx, u, nextChoice(t, now, ctx, u, 1, nil), false); err != nil {
		t.Fatal(err)
	}
	if n := len(mustCards(t, s, ctx, u)); n != 7 {
		t.Errorf("%d cards after the choice, want 7", n)
	}
}

func TestFreeCardsCannotBeFarmed(t *testing.T) {
	s, ctx := testService(t)
	now := during(s, 1, 1)
	u := onlyLegends(t, s, ctx)
	if _, err := now.SeasonFor(ctx, u); err != nil {
		t.Fatal(err)
	}
	var target, free uuid.UUID
	for _, c := range mustCards(t, s, ctx, u) {
		if c.Rarity == engine.RarityBronze {
			free = c.ID
		} else if c.Player.Role == engine.RoleBAT {
			target = c.ID
		}
	}
	const want = "You need that card for your 14"
	if _, _, err := now.Train(ctx, u, target, []uuid.UUID{free}, 0, ""); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("used up a free card: %v, want %q", err, want)
	}
	if _, err := now.PreviewTraining(ctx, u, target, []uuid.UUID{free}, 0, ""); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("previewed using up a free card: %v, want %q", err, want)
	}
	// With another Bronze of that role to spare, it is fuel like any other card.
	extra := own(t, s, ctx, u, byRole(t, s, ctx, cardRow(t, s, ctx, free).Player.Role)[7], engine.RaritySilver, 1)
	if _, _, err := now.Train(ctx, u, target, []uuid.UUID{free}, 0, ""); err != nil {
		t.Errorf("a spare free card, with %s there: %v", extra, err)
	}
}

// Until they choose, players may use up what last season gave them.
func TestTrainingBeforeChoosing(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	dbExec(t, s, `UPDATE users SET training_xp = 5000 WHERE id = $1`, u.ID)
	id := uuid.MustParse(chosen[2]) // a Gold batter
	c, r, err := s.Train(ctx, u, id, nil, 5000, "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Level != 9 || r.LevelLimit != 9 {
		t.Errorf("level %d with a limit of %d before choosing, want 9 and 9", c.Level, r.LevelLimit)
	}
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	dbExec(t, s, `UPDATE users SET training_xp = 5000 WHERE id = $1`, u.ID)
	if c, _, err = s.Train(ctx, u, id, nil, 1000, "power"); err != nil || c.Level != 4 {
		t.Errorf("after choosing: level %d, %v, want 4", c.Level, err)
	}
	if c, _, err = s.Train(ctx, u, uuid.MustParse(kept[0]), nil, 1000, ""); err != nil || c.Level <= 6 {
		t.Errorf("the kept card: level %d, %v, want above 6", c.Level, err)
	}
}

// The help for a mistake is SQL in the deployment notes. This runs it.
func TestLostCardCanBePutBack(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	id := uuid.MustParse(rest[0])
	was := cardRow(t, s, ctx, id)
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	notes, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(notes), "## Putting back a card lost in a season reset")
	if !ok {
		t.Fatal("the notes don't say how")
	}
	_, after, _ = strings.Cut(after, "```sql\n")
	sql, _, _ := strings.Cut(after, "```")
	if !strings.Contains(sql, "<card id>") {
		t.Fatalf("no card id to fill in: %s", sql)
	}
	for range 2 { // a second run does nothing
		dbExec(t, s, strings.ReplaceAll(sql, "<card id>", rest[0]))
	}
	got := cardRow(t, s, ctx, id)
	if got.UserID != u.ID || got.Level != was.Level || got.XP != was.XP || got.Path != was.Path || got.PathChanged != was.PathChanged ||
		!got.FullyTrained || got.CaptainRep != 7 || got.Rarity != was.Rarity || !got.CreatedAt.Equal(was.CreatedAt) {
		t.Errorf("got back %+v, want %+v", got, was)
	}
	if n := len(mustCards(t, s, ctx, u)); n != 15 {
		t.Errorf("%d cards, want 15", n)
	}
}

func TestOldListIsCleared(t *testing.T) {
	s, ctx := testService(t)
	first, second := during(s, 1, 1), during(s, 2, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	other, c2, k2, r2 := club(t, s, ctx)
	if _, err := first.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	if _, err := first.ChooseSquad(ctx, other, choice(1, c2, k2, r2), false); err != nil {
		t.Fatal(err)
	}
	if _, err := second.ChooseSquad(ctx, u, choice(2, chosen, nil, nil), false); err != nil {
		t.Fatal(err)
	}
	const q = `SELECT count(*) FROM season_cards WHERE user_id = $1 AND season = $2`
	if a, b, c := count(t, s, q, u.ID, 1), count(t, s, q, u.ID, 2), count(t, s, q, other.ID, 1); a != 0 || b != 14 || c != 20 {
		t.Errorf("%d old and %d new records, and %d of another player, want 0, 14 and 20", a, b, c)
	}
	if n := count(t, s, `SELECT count(*) FROM user_seasons WHERE user_id = $1`, u.ID); n != 2 {
		t.Errorf("%d seasons on record, want 2", n)
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	before := everything(t, s, u)
	said, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), true)
	if err != nil {
		t.Fatal(err)
	}
	if everything(t, s, u) != before || !owes(t, s, ctx, u) {
		t.Error("a dry run changed something")
	}
	if did, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil || did != said {
		t.Errorf("did %+v (%v), said %+v", did, err, said)
	}
}

func TestSeasonOff(t *testing.T) {
	s, ctx := testService(t)
	u, chosen, kept, rest := club(t, s, ctx)
	before := everything(t, s, u)
	v, err := s.SeasonFor(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if v.Now != nil || v.Next != nil || v.Owes || v.Suggestion != nil || len(v.Barred) != 0 || v.CreditShare != 0 {
		t.Errorf("no seasons, but got %+v", v)
	}
	refused(t, s, ctx, u, choice(1, chosen, kept, rest), "No season", true)
	if everything(t, s, u) != before {
		t.Error("something changed")
	}
}

// The suggestion can be sent back as it is, whatever the player owns.
func TestSuggestionIsAccepted(t *testing.T) {
	s, ctx := testService(t)
	now := during(s, 1, 1)
	for i := range 8 {
		u := veteran(t, s, ctx)
		for _, role := range []engine.Role{engine.RoleBAT, engine.RoleWK, engine.RoleAR, engine.RoleBOWL} {
			ps := byRole(t, s, ctx, role)
			for j := range i * 2 { // from no cards at all, to 56
				own(t, s, ctx, u, ps[(j*7+i)%len(ps)], []engine.Rarity{engine.RarityLegend, engine.RarityGold, engine.RaritySilver, engine.RarityBronze}[(i+j)%4], 1+j%5)
			}
		}
		if _, err := now.ChooseSquad(ctx, u, nextChoice(t, now, ctx, u, 1, nil), false); err != nil {
			t.Errorf("player %d: %v", i, err)
		}
		if _, err := now.DefaultLineup(ctx, u, engine.PitchBalanced); err != nil {
			t.Errorf("player %d can't field a team: %v", i, err)
		}
	}
}

// A saved team that lost cards is repaired from the 14.
func TestSavedTeamSurvivesTheReset(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	seven := []string{chosen[0], chosen[1], rest[0], chosen[5], chosen[7], chosen[10], rest[4]}
	if err := s.Store.SaveSquad(ctx, u.ID, store.SquadRow{CardIDs: parseIDs(seven), BattingOrder: parseIDs(seven),
		BowlingPlan: parseIDs([]string{seven[5], seven[6], seven[5], seven[4], seven[6]}), CaptainID: idPtr(seven[0])}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	req, swaps, ok, err := s.SavedTeam(ctx, u)
	if err != nil || !ok || len(swaps) != 2 {
		t.Fatalf("team %v, swaps %v, ok %v, %v", req.CardIDs, swaps, ok, err)
	}
	for _, id := range req.CardIDs {
		if !slices.Contains(chosen, id) {
			t.Error(fmt.Sprint("the team has a card that is gone: ", id))
		}
	}
}

// Using a card up, a finishing match and the reset can all come at once. One of
// training and choosing wins; the other is refused, and no card is used twice.
func TestTrainingAndChoosingAtOnce(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	chose, trained := 0, 0
	for round := range 20 {
		u, chosen, kept, rest := club(t, s, ctx)
		m := botMatchAtCall(t, off, ctx, u) // from before the season
		var entries []store.MatchXPEntry
		for _, id := range parseIDs(append(slices.Clone(rest), chosen...)) {
			entries = append(entries, store.MatchXPEntry{CardID: id, Rating: 7, XP: 5})
		}
		var wg sync.WaitGroup
		var chooseErr, trainErr, matchErr error
		wg.Add(3)
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration(round%4) * 3 * time.Millisecond) // let training go first sometimes
			_, chooseErr = s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false)
		}()
		go func() {
			defer wg.Done()
			_, _, trainErr = s.Train(ctx, u, uuid.MustParse(chosen[3]), []uuid.UUID{uuid.MustParse(rest[0])}, 0, "")
		}()
		go func() {
			defer wg.Done()
			matchErr = s.Store.RecordMatchXP(ctx, m.ID, u.ID, entries, applyMatchXP)
		}()
		wg.Wait()
		if matchErr != nil {
			t.Fatalf("round %d: match XP: %v", round, matchErr)
		}
		n := len(mustCards(t, s, ctx, u))
		var no *SeasonRefusal
		switch {
		case chooseErr == nil && trainErr != nil && n == 14:
			chose++
		case errors.As(chooseErr, &no) && no.Stale && trainErr == nil && n == 19:
			trained++
		default:
			t.Fatalf("round %d: choosing: %v, training: %v, %d cards left", round, chooseErr, trainErr, n)
		}
	}
	t.Logf("choosing won %d times, training %d", chose, trained)
}
