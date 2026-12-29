package match

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/matchmaking"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

var seasonTrophies = filepath.Join("..", "..", "migrations", "016_season_trophies.sql")

// star is a club player in the Hall of Fame.
func star(t *testing.T, s *Service, ctx context.Context) (u store.User, c SeasonChoice) {
	t.Helper()
	u, chosen, kept, rest := club(t, s, ctx)
	dbExec(t, s, `UPDATE users SET trophies = 5400, arena = 'Hall of Fame', best_trophies = 5400, best_at = now() - interval '1 day' WHERE id = $1`, u.ID)
	return userNow(t, s, ctx, u), choice(1, chosen, kept, rest)
}

func userNow(t *testing.T, s *Service, ctx context.Context, u store.User) store.User {
	t.Helper()
	return must(s.Store.UserByID(ctx, u.ID))
}

// result records a finished ranked match and pays its trophies.
func result(t *testing.T, s *Service, ctx context.Context, u store.User, delta int, at time.Time) {
	t.Helper()
	m := must(s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, IsBot: true, Status: StatusLineup, Seed: 1}))
	dbExec(t, s, `UPDATE matches SET status = 'COMPLETE', trophy_delta_home = $2, completed_at = $3 WHERE id = $1`, m.ID, delta, at)
	add := func(now store.TrophyState) (int, bool) { return trophy.Apply(now.Trophies, delta), false }
	if _, _, err := s.Store.ApplyTrophies(ctx, u.ID, add, resolveArena); err != nil {
		t.Fatal(err)
	}
}

func standing(u store.User) string {
	return fmt.Sprint(u.Trophies, u.Arena, u.BestTrophies, u.BestAt)
}

func TestResetLowersTrophies(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, c := star(t, s, ctx)
	out, err := s.ChooseSquad(ctx, u, c, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.TrophiesBefore != 5400 || out.TrophiesAfter != 3100 {
		t.Errorf("outcome says %d to %d, want 5400 to 3100", out.TrophiesBefore, out.TrophiesAfter)
	}
	got := userNow(t, s, ctx, u)
	if got.Trophies != 3100 || got.Arena != "Legend" || got.BestTrophies != 5400 || !got.BestAt.Equal(*u.BestAt) {
		t.Errorf("%s, want 3100 in Legend with the best untouched", standing(got))
	}
	row, err := s.Store.SeasonRow(ctx, u.ID, 1)
	if err != nil || row == nil || row.Season != 1 || row.Before != 5400 || row.Start != 3100 || row.Placed != 0 || time.Since(row.ChosenAt) > time.Minute {
		t.Errorf("season record %+v, %v", row, err)
	}
	if row, err := s.Store.SeasonRow(ctx, u.ID, 2); row != nil || err != nil {
		t.Errorf("a record for a season not chosen for: %+v, %v", row, err)
	}
	refused(t, s, ctx, u, c, "already chosen", true)
	if now := userNow(t, s, ctx, u); standing(now) != standing(got) {
		t.Errorf("a second choice made it %s", standing(now))
	}
}

func TestDryRunShowsTrophies(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, c := star(t, s, ctx)
	before := everything(t, s, u)
	out, err := s.ChooseSquad(ctx, u, c, true)
	if err != nil || out.TrophiesBefore != 5400 || out.TrophiesAfter != 3100 {
		t.Errorf("dry run %+v, %v", out, err)
	}
	if everything(t, s, u) != before {
		t.Error("a dry run changed something")
	}
	v, err := s.SeasonFor(ctx, u)
	if err != nil || v.Trophies == nil || *v.Trophies != (SeasonTrophies{Before: 5400, After: 3100}) {
		t.Errorf("the page gets %+v, %v", v.Trophies, err)
	}
	must(s.ChooseSquad(ctx, u, c, false))
	if v, err = s.SeasonFor(ctx, userNow(t, s, ctx, u)); err != nil || v.Trophies != nil {
		t.Errorf("with nothing to choose the page gets %+v, %v", v.Trophies, err)
	}
}

// Every start of the API runs the migrations and NormalizeRanks, whose replay of
// the history knows nothing of resets.
func TestRestartMovesNothing(t *testing.T) {
	s, ctx := testService(t)
	in := during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	dbExec(t, s, `UPDATE users SET trophies = 0, arena = 'Bronze' WHERE id = $1`, u.ID)
	old := time.Now().Add(-48 * time.Hour)
	for i := range 100 {
		result(t, s, ctx, u, 30, old.Add(time.Duration(i)*time.Minute))
	}
	must(in.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false)) // 3,000 to 2,100
	result(t, s, ctx, u, 400, time.Now())
	result(t, s, ctx, u, 300, time.Now())
	before := userNow(t, s, ctx, u)
	if before.Trophies != 2800 || before.BestTrophies != 3000 {
		t.Fatalf("set up at %s, want 2800 with a best of 3000", standing(before))
	}
	migs, _ := filepath.Glob(filepath.Join("..", "..", "migrations", "*.sql"))
	slices.Sort(migs)
	for name, svc := range map[string]*Service{"in the season": in, "with seasons switched off": s} {
		for range 2 {
			for _, m := range migs {
				if err := s.Store.Migrate(ctx, m); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := svc.NormalizeRanks(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if after := userNow(t, s, ctx, u); standing(after) != standing(before) {
			t.Errorf("%s: a restart made %s into %s", name, standing(before), standing(after))
		}
	}
}

// A player with no reset is brought in line as before.
func TestNormalizeRanksStillRaisesTheBest(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	dbExec(t, s, `UPDATE users SET trophies = 0 WHERE id = $1`, u.ID)
	for i, d := range []int{500, 400, -300} {
		result(t, s, ctx, u, d, time.Now().Add(time.Duration(i-10)*time.Minute))
	}
	dbExec(t, s, `UPDATE users SET best_trophies = 600, arena = 'Bronze' WHERE id = $1`, u.ID)
	must(during(s, 1, 1).NormalizeRanks(ctx))
	if got := userNow(t, s, ctx, u); got.BestTrophies != 900 || got.Arena != "Silver" {
		t.Errorf("%s, want a best of 900 and Silver", standing(got))
	}
}

func TestFounderBadgeOnce(t *testing.T) {
	s, ctx := testService(t)
	legend, near := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	dbExec(t, s, `UPDATE users SET best_trophies = 5000 WHERE id = $1`, legend.ID)
	dbExec(t, s, `UPDATE users SET best_trophies = 4999 WHERE id = $1`, near.ID)
	sql, err := os.ReadFile(seasonTrophies)
	if err != nil {
		t.Fatal(err)
	}
	tx := must(s.Store.Pool.Begin(ctx))
	defer tx.Rollback(ctx) // the test database keeps its column
	badge := func(id uuid.UUID) (has bool) {
		if err := tx.QueryRow(ctx, `SELECT hof_founder FROM users WHERE id = $1`, id).Scan(&has); err != nil {
			t.Fatal(err)
		}
		return has
	}
	for _, q := range []string{`ALTER TABLE users DROP COLUMN hof_founder`, string(sql)} {
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if !badge(legend.ID) || badge(near.ID) {
		t.Errorf("badges %v at 5000 and %v at 4999, want only the first", badge(legend.ID), badge(near.ID))
	}
	// Reaching 5,000 later doesn't earn it.
	for _, q := range []string{`UPDATE users SET best_trophies = 6000`, string(sql)} {
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if badge(near.ID) {
		t.Error("the second start gave a badge")
	}
}

func TestFounderIsRead(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	if u.Founder {
		t.Error("a new account has the badge")
	}
	dbExec(t, s, `UPDATE users SET hof_founder = true WHERE id = $1`, u.ID)
	if !userNow(t, s, ctx, u).Founder {
		t.Error("the badge isn't read")
	}
}

// redisLog stands in for Redis and keeps what it was asked.
type redisLog struct {
	longWait
	asked *[]string
}

func (r redisLog) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		*r.asked = append(*r.asked, strings.Trim(fmt.Sprint(cmd.Args()), "[]"))
		return nil
	}
}

func TestSearchIsCancelledByTheReset(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, c := star(t, s, ctx)
	other := newPlayer(t, s, ctx)
	search := func(home store.User) uuid.UUID {
		return must(s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: home.ID, Status: StatusMatching, Seed: 1})).ID
	}
	mine, theirs := search(u), search(other)
	var asked []string
	r := redis.NewClient(&redis.Options{})
	r.AddHook(redisLog{asked: &asked})
	s.Q = matchmaking.New(r)

	must(s.ChooseSquad(ctx, u, c, true))
	if len(asked) != 0 || reload(t, s, mine).Status != StatusMatching {
		t.Errorf("a dry run asked Redis for %v and left the search %s", asked, reload(t, s, mine).Status)
	}
	must(s.ChooseSquad(ctx, u, c, false))
	if a, b := reload(t, s, mine).Status, reload(t, s, theirs).Status; a != "CANCELLED" || b != StatusMatching {
		t.Errorf("the player's search is %s and the other's %s", a, b)
	}
	want := []string{
		"zrem mm:queue:Hall of Fame " + u.ID.String(),
		"zadd lb:trophies 3100 " + u.ID.String(),
	}
	if !slices.Equal(asked, want) {
		t.Errorf("Redis was asked %q, want %q", asked, want)
	}
}

// The help for a mistake is SQL in the deployment notes. This runs it.
func TestTrophiesCanBePutBack(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, c := star(t, s, ctx)
	other, c2 := star(t, s, ctx)
	must(s.ChooseSquad(ctx, u, c, false))
	must(s.ChooseSquad(ctx, other, c2, false))
	result(t, s, ctx, u, 400, time.Now()) // what was won since is kept
	notes, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(notes), "## Putting back trophies lost in a season reset")
	if !ok {
		t.Fatal("the notes don't say how")
	}
	_, after, _ = strings.Cut(after, "```sql\n")
	sql, _, _ := strings.Cut(after, "```")
	if !strings.Contains(sql, "<name>") || !strings.Contains(sql, "<season>") {
		t.Fatalf("nothing to fill in: %s", sql)
	}
	for range 2 { // a second run does nothing
		dbExec(t, s, strings.NewReplacer("<name>", u.Username, "<season>", "1").Replace(sql))
	}
	must(s.NormalizeRanks(ctx)) // the restart the notes ask for
	if got := userNow(t, s, ctx, u); got.Trophies != 5800 || got.Arena != "Hall of Fame" || got.BestTrophies != 5800 {
		t.Errorf("%s, want 5400 + 400 in the Hall of Fame", standing(got))
	}
	if got := userNow(t, s, ctx, other); got.Trophies != 3100 {
		t.Errorf("someone else is at %d", got.Trophies)
	}
}

// at puts a player on a total, in the arena it reaches.
func at(t *testing.T, s *Service, ctx context.Context, u store.User, trophies int) store.User {
	t.Helper()
	dbExec(t, s, `UPDATE users SET trophies = $2, arena = $3, best_trophies = greatest(best_trophies, $2) WHERE id = $1`, u.ID, trophies, trophy.ArenaFor(trophies).Name)
	return userNow(t, s, ctx, u)
}

// over ends a match with this winner ("home", "away" or "tie") and returns it
// and what it says about the result.
func over(t *testing.T, s *Service, ctx context.Context, m store.MatchRow, winner string) (store.MatchRow, ResultExtras) {
	t.Helper()
	if err := s.finishMatch(ctx, m, engine.MatchResult{Winner: winner}, engine.Lineup{}, engine.Lineup{}); err != nil {
		t.Fatal(err)
	}
	m = reload(t, s, m.ID)
	var r storedResult
	if err := json.Unmarshal(m.Result, &r); err != nil {
		t.Fatal(err)
	}
	return m, r.Extras
}

func botOf(t *testing.T, m store.MatchRow) (p bot.Profile) {
	t.Helper()
	if err := json.Unmarshal(m.BotProfile, &p); err != nil || !m.IsBot {
		t.Fatalf("no bot in %+v: %v", m, err)
	}
	return p
}

// Matches made outside a season keep the old rules, also once one is announced.
func TestOldRulesOutsideASeason(t *testing.T) {
	off, ctx := testService(t)
	soon := &Service{Store: &store.Store{Pool: off.Store.Pool}}
	soon.Store.Season.Start = time.Now().Add(24 * time.Hour)
	for name, s := range map[string]*Service{"no season": off, "announced": soon} {
		u := at(t, s, ctx, newPlayer(t, s, ctx), 6000)
		streak := 0
		for i, w := range []string{"home", "home", "home", "away", "tie", "home"} {
			m := freshBot(t, s, ctx, u)
			foe := botOf(t, m).Trophies
			if foe < 5000 {
				t.Errorf("%s: the bot is held at %d", name, foe)
			}
			if st, err := s.StakesFor(ctx, m, u); st != nil || err != nil {
				t.Errorf("%s: stakes %+v, %v, want none", name, st, err)
			}
			want := 0
			switch w {
			case "home":
				streak++
				want = trophy.Delta(u.Trophies, foe, true) + trophy.StreakBonus(streak)
			case "away":
				streak, want = 0, trophy.Delta(u.Trophies, foe, false)
			default:
				streak = 0
			}
			m, ex := over(t, s, ctx, m, w)
			now := userNow(t, s, ctx, u)
			if now.Trophies-u.Trophies != want || *m.TrophyDeltaHome != want || ex.StreakBonus["home"] != max(0, trophy.StreakBonus(streak)) || len(ex.Placement) > 0 {
				t.Errorf("%s, match %d: %+d with %+v, want %+d", name, i, now.Trophies-u.Trophies, ex, want)
			}
			u = now
		}
	}
}

// While a match is being settled the trophies have moved and it isn't marked as
// finished yet, so stakes worked out then would be for the new totals.
func TestNoStakesWhileSettling(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 4)
	u := newPlayer(t, s, ctx)
	m := freshBot(t, s, ctx, u)
	if st := must(s.StakesFor(ctx, m, u)); st == nil {
		t.Fatal("no stakes before the match")
	}
	m.Status = StatusSimulating
	if st := must(s.StakesFor(ctx, m, u)); st != nil {
		t.Errorf("stakes %+v while the match is settled", st)
	}
}

func TestStakesAreWhatIsPaid(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 4)
	rng := rand.New(rand.NewSource(1))
	u, other := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	for i := range 40 {
		if i%5 == 0 {
			u = at(t, s, ctx, u, []int{10, 1790, 5200, 900}[i/5%4])
		}
		m := store.MatchRow{}
		if i < 30 {
			m = freshBot(t, s, ctx, u)
			if foe := botOf(t, m).Trophies; foe > trophy.BotCeiling+30 {
				t.Errorf("a bot has %d trophies", foe)
			}
		} else {
			other = at(t, s, ctx, other, max(0, u.Trophies+rng.Intn(400)-200))
			m = reload(t, s, between(t, s, ctx, u, other, ModeRanked, int64(i)))
		}
		mine := must(s.StakesFor(ctx, m, u))
		if mine == nil || mine.Win < 1 || mine.Loss > 0 || mine.Placement != 0 || mine.Streak > 0 && u.Trophies >= trophy.StreakBelow {
			t.Fatalf("stakes %+v at %d", mine, u.Trophies)
		}
		theirs := &Stakes{}
		if !m.IsBot {
			theirs = must(s.StakesFor(ctx, m, other))
		}
		w := []string{"home", "home", "away"}[rng.Intn(3)]
		m, ex := over(t, s, ctx, m, w)
		now, foe := userNow(t, s, ctx, u), userNow(t, s, ctx, other)
		want, wantFoe := mine.Win, theirs.Loss
		if w == "away" {
			want, wantFoe = mine.Loss, theirs.Win
		} else if ex.StreakBonus["home"] != mine.Streak {
			t.Errorf("match %d: a streak bonus of %d, shown as %d", i, ex.StreakBonus["home"], mine.Streak)
		}
		if got := now.Trophies - u.Trophies; got != want || *m.TrophyDeltaHome != want {
			t.Errorf("match %d at %d: %+d, shown as %+d", i, u.Trophies, got, want)
		}
		if got := foe.Trophies - other.Trophies; !m.IsBot && (got != wantFoe || *m.TrophyDeltaAway != wantFoe) {
			t.Errorf("match %d: %+d for the other player, shown as %+d", i, got, wantFoe)
		}
		u, other = now, foe
	}
	// Nothing at stake, or nothing known yet.
	for _, m := range []store.MatchRow{
		reload(t, s, between(t, s, ctx, u, other, ModeFriendly, 1)),
		must(s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, Status: StatusMatching, Seed: 1})),
		reload(t, s, between(t, s, ctx, other, newPlayer(t, s, ctx), ModeRanked, 1)),
	} {
		if st, err := s.StakesFor(ctx, m, u); st != nil || err != nil {
			t.Errorf("%s %s has stakes %+v, %v", m.Mode, m.Status, st, err)
		}
	}
}

// started is a player with this many trophies who has just chosen their 14.
func started(t *testing.T, s *Service, ctx context.Context, trophies int) store.User {
	t.Helper()
	u, chosen, kept, rest := club(t, s, ctx)
	at(t, s, ctx, u, trophies)
	must(s.ChooseSquad(ctx, u, choice(seasonNow(s).Number, chosen, kept, rest), false))
	return userNow(t, s, ctx, u)
}

func seasonNow(s *Service) *SeasonNow {
	return SeasonDates(s.Store.Season, time.Now()).Now
}

func placement(t *testing.T, s *Service, ctx context.Context, u store.User) *PlacementNow {
	t.Helper()
	return must(s.SeasonState(ctx, u)).Placement
}

func TestPlacements(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	for _, results := range [][]string{
		{"home", "away", "home", "home", "away"},
		{"away", "home", "tie", "away", "home", "home"},
	} {
		u := started(t, s, ctx, 3000) // starts at 2,100
		start, played, sum := u.Trophies, 0, 0
		for _, w := range results {
			step := trophy.PlacementSteps[played]
			if p := placement(t, s, ctx, u); p == nil || *p != (PlacementNow{Played: played, Of: 5, Step: step}) {
				t.Fatalf("placement %+v after %d", p, played)
			}
			m := freshBot(t, s, ctx, u)
			if foe := botOf(t, m).Trophies; foe < u.Trophies-30 || foe > u.Trophies+30 {
				t.Errorf("a bot with %d for a player with %d", foe, u.Trophies)
			}
			if st := must(s.StakesFor(ctx, m, u)); *st != (Stakes{Win: step, Loss: -step, Placement: played + 1}) {
				t.Errorf("stakes %+v for placement %d", st, played+1)
			}
			m, ex := over(t, s, ctx, m, w)
			now := userNow(t, s, ctx, u)
			want := map[string]int{"home": step, "away": -step, "tie": 0}[w]
			if now.Trophies-u.Trophies != want || *m.TrophyDeltaHome != want {
				t.Errorf("placement %d, %s: %+d, want %+d", played+1, w, now.Trophies-u.Trophies, want)
			}
			if w != "tie" {
				played++
				if ex.Placement["home"] != played {
					t.Errorf("the result calls placement %d %v", played, ex.Placement)
				}
			} else if len(ex.Placement) > 0 {
				t.Errorf("a tie counts as placement %v", ex.Placement)
			}
			if ex.StreakBonus["home"] != 0 {
				t.Errorf("a streak bonus of %d in a placement", ex.StreakBonus["home"])
			}
			sum += *m.TrophyDeltaHome
			u = now
		}
		if u.Trophies-start != sum {
			t.Errorf("the matches add up to %+d, the total moved %+d", sum, u.Trophies-start)
		}
		if p := placement(t, s, ctx, u); p != nil {
			t.Errorf("still in placements: %+v", p)
		}
		if st := must(s.StakesFor(ctx, freshBot(t, s, ctx, u), u)); st.Placement != 0 || st.Win > 40 {
			t.Errorf("the sixth match has %+v at stake", st)
		}
	}
}

func TestPlacementNeverDropsTwoArenas(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := started(t, s, ctx, 1100)
	u = at(t, s, ctx, u, 1100)
	sum := 0
	for range 5 {
		m := freshBot(t, s, ctx, u)
		st := must(s.StakesFor(ctx, m, u))
		m, _ = over(t, s, ctx, m, "away")
		now := userNow(t, s, ctx, u)
		if now.Trophies-u.Trophies != st.Loss || *m.TrophyDeltaHome != st.Loss {
			t.Errorf("%+d at %d, shown as %+d", now.Trophies-u.Trophies, u.Trophies, st.Loss)
		}
		sum += *m.TrophyDeltaHome
		u = now
	}
	if u.Trophies != 400 || sum != -700 || u.Arena != "Silver" {
		t.Errorf("five losses from 1100: %s, the matches say %+d, want 400 in Silver and -700", standing(u), sum)
	}
}

func TestPlacementsAreAgainstBots(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := started(t, s, ctx, 1000)
	if m, _, err := s.CreatePvPMatch(ctx, u); err != nil || !m.IsBot || m.Status != StatusLineup {
		t.Errorf("a player match in placements gives %+v, %v", m, err)
	}
}

// A player who comes back late has cards at level 1, so their bots are held back
// as in week 1.
func TestPlacementBotsStayAtWeekOne(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 5)
	u := started(t, s, ctx, 5000)
	strongest := func() (level, legends int) {
		for range 60 {
			m := freshBot(t, s, ctx, u)
			_, team := sideOf(t, s, ctx, m.ID, "bot")
			n := 0
			for _, c := range team {
				level = max(level, c.Level)
				if c.Rarity == engine.RarityLegend {
					n++
				}
			}
			legends = max(legends, n)
		}
		return level, legends
	}
	if level, legends := strongest(); level != 4 || legends > 2 {
		t.Errorf("placement bots reach level %d with %d Legends, want 4 and at most 2", level, legends)
	}
	dbExec(t, s, `UPDATE user_seasons SET placed = 5 WHERE user_id = $1`, u.ID)
	if level, _ := strongest(); level <= 4 {
		t.Errorf("ordinary bots in week 5 reach only level %d", level)
	}
}

// A match against a bot made for the old total would pay far too much.
func TestMatchFromBeforeTheResetPaysNothing(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	u = at(t, s, ctx, u, 5400)
	m := botMatchAtCall(t, off, ctx, u)
	dbExec(t, s, `UPDATE matches SET created_at = now() - interval '2 hours' WHERE id = $1`, m.ID)
	m = reload(t, s, m.ID)
	must(s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false))
	before := userNow(t, s, ctx, u)
	if st := must(s.StakesFor(ctx, m, before)); st != nil && *st != (Stakes{}) {
		t.Errorf("stakes %+v, want nothing", st)
	}
	m, ex := over(t, s, ctx, m, "home")
	after := userNow(t, s, ctx, u)
	if standing(after) != standing(before) || *m.TrophyDeltaHome != 0 || ex.StreakBonus["home"] != 0 {
		t.Errorf("%s became %s, recorded as %+d", standing(before), standing(after), *m.TrophyDeltaHome)
	}
	if p := placement(t, s, ctx, after); p == nil || p.Played != 0 {
		t.Errorf("placements %+v, want none played", p)
	}
	if n := len(mustCards(t, s, ctx, u)); n != 15 || after.TrainingXP != before.TrainingXP+150 {
		t.Errorf("%d cards and %+d training XP, want the win's card and 150", n, after.TrainingXP-before.TrainingXP)
	}
}

// The same for one made during a season and finished in the next.
func TestMatchAcrossTwoSeasons(t *testing.T) {
	s, ctx := testService(t)
	first, second := during(s, 1, 5), during(s, 2, 1)
	u := started(t, first, ctx, 3000)
	m := botMatchAtCall(t, first, ctx, u)
	dbExec(t, s, `UPDATE matches SET created_at = $2 WHERE id = $1`, m.ID, seasonNow(second).Start.Add(-time.Hour))
	dbExec(t, s, `UPDATE user_seasons SET chosen_at = $2 WHERE user_id = $1`, u.ID, seasonNow(second).Start.Add(-24*time.Hour))
	m = reload(t, s, m.ID)
	if st := must(second.StakesFor(ctx, m, u)); st == nil || st.Placement != 1 {
		t.Errorf("before the second reset the stakes are %+v, want placement 1", st)
	}
	must(second.ChooseSquad(ctx, u, nextChoice(t, second, ctx, u, 2, nil), false))
	before := userNow(t, s, ctx, u)
	over(t, second, ctx, m, "home")
	if after := userNow(t, s, ctx, u); after.Trophies != before.Trophies || placement(t, second, ctx, u).Played != 0 {
		t.Errorf("%d became %d, placements %+v", before.Trophies, after.Trophies, placement(t, second, ctx, u))
	}
}

func TestNewAccountHasNoPlacements(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := newPlayer(t, s, ctx)
	if p := placement(t, s, ctx, u); p != nil {
		t.Errorf("placements %+v", p)
	}
	if st := must(s.StakesFor(ctx, freshBot(t, s, ctx, u), u)); st.Placement != 0 || st.Win > 40 {
		t.Errorf("stakes %+v, want an ordinary match", st)
	}
	old := veteran(t, s, ctx) // has yet to choose
	if p := placement(t, s, ctx, old); p != nil {
		t.Errorf("placements %+v before the choice", p)
	}
}

// Each result takes the next step, whichever order they land in.
func TestPlacementsEndingTogether(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := started(t, s, ctx, 5000)
	var ms []store.MatchRow
	for range 5 {
		ms = append(ms, freshBot(t, s, ctx, u))
	}
	// One match at a time can be open, so this takes some put back.
	for _, m := range ms {
		dbExec(t, s, `UPDATE matches SET status = $2 WHERE id = $1`, m.ID, StatusLineup)
	}
	var wg sync.WaitGroup
	for _, m := range ms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.finishMatch(ctx, m, engine.MatchResult{Winner: "home"}, engine.Lineup{}, engine.Lineup{}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var moved []int
	for _, m := range ms {
		moved = append(moved, *reload(t, s, m.ID).TrophyDeltaHome)
	}
	slices.Sort(moved)
	if got := userNow(t, s, ctx, u).Trophies; got != 4300 || !slices.Equal(moved, []int{120, 160, 220, 300, 400}) || placement(t, s, ctx, u) != nil {
		t.Errorf("five wins from 3100 at once: %d by %v, placements %+v", got, moved, placement(t, s, ctx, u))
	}
}

// These seasons start in 2099, so the accounts of other tests aren't on their board.
func TestSeasonBoard(t *testing.T) {
	s, ctx := testService(t)
	now := season.Season{Number: 99, Week: 2, Start: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)}
	placed := at(t, s, ctx, newPlayer(t, s, ctx), 3280)
	partly := at(t, s, ctx, newPlayer(t, s, ctx), 4000)
	absent := at(t, s, ctx, newPlayer(t, s, ctx), 17000)
	fresh := at(t, s, ctx, newPlayer(t, s, ctx), 150)
	dbExec(t, s, `INSERT INTO user_seasons (user_id, season, placed) VALUES ($1, 99, 5), ($2, 99, 4), ($3, 98, 5)`, placed.ID, partly.ID, absent.ID)
	dbExec(t, s, `UPDATE users SET created_at = '2099-01-01' WHERE id = $1`, fresh.ID)
	t.Cleanup(func() {
		dbExec(t, s, `UPDATE users SET created_at = now() WHERE id = $1`, fresh.ID)
		dbExec(t, s, `DELETE FROM user_seasons WHERE season IN (98, 99)`)
	})

	names := func(arena string) (out []string) {
		for _, u := range must(s.Store.Leaderboard(ctx, now, arena, 50)) {
			out = append(out, u.Username)
		}
		return out
	}
	if got := names(""); !slices.Equal(got, []string{placed.Username, fresh.Username}) {
		t.Errorf("the board has %v, want the placed player and the new one", got)
	}
	if got := names("Bronze"); !slices.Equal(got, []string{fresh.Username}) {
		t.Errorf("the Bronze board has %v", got)
	}
	if n := must(s.Store.CountUsers(ctx, now)); n != 2 {
		t.Errorf("%d players on the board, want 2", n)
	}
	for u, want := range map[uuid.UUID]int{placed.ID: 1, fresh.ID: 2, partly.ID: 0, absent.ID: 0} {
		got := must(s.Store.Rank(ctx, now, u))
		if want == 0 && got != nil || want > 0 && (got == nil || *got != want) {
			t.Errorf("rank %v, want %d (0 for none)", got, want)
		}
	}
}

func TestBoardWithoutASeason(t *testing.T) {
	s, ctx := testService(t)
	u := at(t, s, ctx, newPlayer(t, s, ctx), 900000)
	dbExec(t, s, `INSERT INTO user_seasons (user_id, season, placed) VALUES ($1, 98, 2)`, u.ID)
	t.Cleanup(func() {
		dbExec(t, s, `UPDATE users SET trophies = 0, best_trophies = 0, arena = 'Bronze' WHERE id = $1`, u.ID)
	})
	all := count(t, s, `SELECT count(*) FROM users`)
	if n := must(s.Store.CountUsers(ctx, season.Season{})); n != all {
		t.Errorf("%d players, want all %d", n, all)
	}
	if top := must(s.Store.Leaderboard(ctx, season.Season{}, "", 1)); len(top) != 1 || top[0].ID != u.ID {
		t.Error("the player with the most trophies isn't first")
	}
	if r := must(s.Store.Rank(ctx, season.Season{}, u.ID)); r == nil || *r != 1 {
		t.Errorf("rank %v, want 1", r)
	}
	if n := len(must(s.Store.AllUsers(ctx))); n != min(all, 10000) {
		t.Errorf("AllUsers has %d of %d", n, all)
	}
}
