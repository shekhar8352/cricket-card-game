package match

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// Service tests against a real Postgres. They run only when
// CRICKET_TEST_DATABASE_URL names a database on this machine whose name
// ends in _test, and skip otherwise. They never read DATABASE_URL.

var (
	dbOnce  sync.Once
	dbStore *store.Store
	dbErr   error
)

func testService(t *testing.T) (*Service, context.Context) {
	t.Helper()
	raw := os.Getenv("CRICKET_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set CRICKET_TEST_DATABASE_URL to a local *_test database to run service tests")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("CRICKET_TEST_DATABASE_URL: %v", err)
	}
	if h := u.Hostname(); h != "localhost" && h != "127.0.0.1" && h != "::1" {
		t.Fatalf("CRICKET_TEST_DATABASE_URL must point at this machine, not %q", h)
	}
	if !strings.HasSuffix(strings.TrimPrefix(u.Path, "/"), "_test") {
		t.Fatalf("CRICKET_TEST_DATABASE_URL must name a database ending in _test")
	}
	ctx := context.Background()
	dbOnce.Do(func() {
		dbStore, dbErr = store.Connect(ctx, raw)
		if dbErr != nil {
			return
		}
		migs, _ := filepath.Glob(filepath.Join("..", "..", "migrations", "*.sql"))
		sort.Strings(migs)
		for _, mig := range migs {
			if dbErr = dbStore.Migrate(ctx, mig); dbErr != nil {
				return
			}
		}
		dbErr = dbStore.Seed(ctx)
	})
	if dbErr != nil {
		t.Fatalf("test database: %v", dbErr)
	}
	return &Service{Store: dbStore}, ctx
}

func dbExec(t *testing.T, s *Service, sql string, args ...any) {
	t.Helper()
	if _, err := s.Store.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// newPlayer registers a user with the starter pack and 500 trophies, so a
// loss moves them too.
func newPlayer(t *testing.T, s *Service, ctx context.Context) store.User {
	t.Helper()
	u, err := s.Store.CreateUser(ctx, "t_"+uuid.NewString()[:12], "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GrantStarter(ctx, u); err != nil {
		t.Fatal(err)
	}
	dbExec(t, s, `UPDATE users SET trophies = 500 WHERE id = $1`, u.ID)
	return u
}

// botMatchAtCall starts a bot match for u and returns it at its first call.
func botMatchAtCall(t *testing.T, s *Service, ctx context.Context, u store.User) store.MatchRow {
	t.Helper()
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	req, err := s.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LockLineup(ctx, u, m.ID, req); err != nil {
		t.Fatal(err)
	}
	m = reload(t, s, m.ID)
	if m.Status != StatusAwaitingCall {
		t.Fatalf("new bot match is %s, want %s", m.Status, StatusAwaitingCall)
	}
	return m
}

func reload(t *testing.T, s *Service, id uuid.UUID) store.MatchRow {
	t.Helper()
	m, err := s.Store.MatchByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func pendingOf(t *testing.T, m store.MatchRow) *Pending {
	t.Helper()
	live, err := liveOf(m)
	if err != nil {
		t.Fatal(err)
	}
	return live.Pending
}

// recordOnly stores side's captain answer to the open decision without
// playing it, as a request that failed after recording would leave it.
func recordOnly(t *testing.T, s *Service, m store.MatchRow, side string) int {
	t.Helper()
	p := pendingOf(t, m)
	if _, err := s.Store.InsertCall(context.Background(), callRow(m.ID, answerRecord(p.Seq, p.Kind, Answer{Side: side, Source: "captain"}))); err != nil {
		t.Fatal(err)
	}
	return p.Seq
}

func trophiesOf(t *testing.T, s *Service, id uuid.UUID) int {
	t.Helper()
	u, err := s.Store.UserByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return u.Trophies
}

func overdue(t *testing.T, s *Service, id uuid.UUID) store.MatchRow {
	t.Helper()
	dbExec(t, s, `UPDATE matches SET call_deadline = now() - interval '1 minute' WHERE id = $1`, id)
	return reload(t, s, id)
}

// failOn makes every update of match id that matches cond (over OLD and NEW)
// fail until the returned func is called.
func failOn(t *testing.T, s *Service, id uuid.UUID, cond string) func() {
	t.Helper()
	fn := "fail_" + strings.ReplaceAll(id.String(), "-", "")
	dbExec(t, s, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger AS $$
BEGIN
  IF NEW.id = '%s' AND (%s) THEN RAISE EXCEPTION 'injected failure'; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql`, fn, id, cond))
	dbExec(t, s, fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON matches FOR EACH ROW EXECUTE FUNCTION %s()`, fn, fn))
	drop := func() {
		dbExec(t, s, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON matches`, fn))
		dbExec(t, s, fmt.Sprintf(`DROP FUNCTION IF EXISTS %s()`, fn))
	}
	t.Cleanup(drop)
	return drop
}

// toChase answers home's calls by captain (and keeps the plan at the break)
// until the chase is waiting for a call.
func toChase(t *testing.T, s *Service, ctx context.Context, u store.User, id uuid.UUID) store.MatchRow {
	t.Helper()
	for i := 0; i < 200; i++ {
		m := reload(t, s, id)
		switch m.Status {
		case StatusAwaitingCall:
			live, err := liveOf(m)
			if err != nil {
				t.Fatal(err)
			}
			if live.Inn.Innings == 1 {
				return m
			}
			if err := s.SubmitCall(ctx, u, id, CallReq{Seq: live.Pending.Seq, Captain: true}); err != nil {
				t.Fatal(err)
			}
		case StatusBreak:
			if err := s.SubmitBreak(ctx, u, id, BreakReq{}); err != nil {
				t.Fatal(err)
			}
		default:
			t.Skipf("match reached %s before the chase", m.Status)
		}
	}
	t.Fatal("never reached the chase")
	return store.MatchRow{}
}

// A call that was recorded but not played (the request failed after the
// insert) is played when the player sends it again.
func TestServiceRecordedCallPlaysOnRetry(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtCall(t, s, ctx, u)
	seq := recordOnly(t, s, m, "home")

	_ = s.SubmitCall(ctx, u, m.ID, CallReq{Seq: seq, Captain: true})

	after := reload(t, s, m.ID)
	if p := pendingOf(t, after); after.Status == StatusAwaitingCall && p != nil && p.Seq == seq {
		t.Fatalf("decision %d is still open after the retry", seq)
	}
}

// When a bot match's call is overdue but the player's call is already
// recorded, the call is played: the player isn't handed to the captain.
func TestServiceOverdueBotMatchPlaysRecordedCall(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtCall(t, s, ctx, u)
	seq := recordOnly(t, s, m, "home")

	if err := s.ResolveDue(ctx, overdue(t, s, m.ID)); err != nil {
		t.Fatal(err)
	}

	after := reload(t, s, m.ID)
	live, err := liveOf(after)
	if err != nil {
		t.Fatal(err)
	}
	if live.handed("home") {
		t.Fatalf("home was handed to the captain (%s) though their call was recorded", live.Handed["home"])
	}
	if after.Status == StatusAwaitingCall && live.Pending != nil && live.Pending.Seq == seq {
		t.Fatalf("decision %d is still open", seq)
	}
}

// Playing a decision and putting a match back both finish even when the
// caller's context is cancelled (a closed tab, a deploy).
func TestServiceResolveIgnoresCancel(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	t.Run("tryResolve", func(t *testing.T) {
		m := botMatchAtCall(t, s, ctx, u)
		seq := recordOnly(t, s, m, "home")
		if err := s.tryResolve(cancelled, m.ID); err != nil {
			t.Fatalf("tryResolve: %v", err)
		}
		if p := pendingOf(t, reload(t, s, m.ID)); p != nil && p.Seq == seq {
			t.Fatalf("decision %d is still open", seq)
		}
	})
	t.Run("handSide", func(t *testing.T) {
		m := botMatchAtCall(t, s, ctx, u)
		if err := s.handSide(cancelled, m.ID, "home", "idle"); err != nil {
			t.Fatalf("handSide: %v", err)
		}
		if st := reload(t, s, m.ID).Status; st == StatusSimulating {
			t.Fatalf("match left in %s", st)
		}
	})
	t.Run("release", func(t *testing.T) {
		m := botMatchAtCall(t, s, ctx, u)
		if won, err := s.Store.TransitionStatus(ctx, m.ID, StatusAwaitingCall, StatusSimulating); err != nil || !won {
			t.Fatalf("lock: %v %v", won, err)
		}
		s.release(cancelled, m.ID, StatusAwaitingCall)
		if st := reload(t, s, m.ID).Status; st != StatusAwaitingCall {
			t.Fatalf("match is %s after release, want %s", st, StatusAwaitingCall)
		}
	})
}

// A result whose final save fails after trophies were applied is never
// played again: a retry would pay the trophies a second time.
func TestServiceFailedSettleIsNotReplayed(t *testing.T) {
	s, ctx := testService(t)
	run := func(t *testing.T, u store.User, m store.MatchRow) {
		t.Helper()
		before := trophiesOf(t, s, u.ID)
		drop := failOn(t, s, m.ID, `NEW.status = 'COMPLETE'`)
		if err := s.ResolveDue(ctx, overdue(t, s, m.ID)); err == nil {
			t.Fatal("the injected failure didn't happen")
		}
		paid := trophiesOf(t, s, u.ID)
		if paid == before {
			t.Skip("this result moved no trophies, so a replay can't be seen")
		}
		drop()
		for i := 0; i < 3; i++ {
			_ = s.ResolveDue(ctx, overdue(t, s, m.ID))
			_ = s.tryResolve(ctx, m.ID)
			_ = s.tryResumeAfterBreak(ctx, m.ID)
		}
		if got := trophiesOf(t, s, u.ID); got != paid {
			t.Fatalf("trophies %d -> %d after the failed save, %d after retries: paid twice", before, paid, got)
		}
	}
	t.Run("settled in the chase", func(t *testing.T) {
		u := newPlayer(t, s, ctx)
		m := toChase(t, s, ctx, u, botMatchAtCall(t, s, ctx, u).ID)
		run(t, u, m)
	})
	t.Run("settled after the break", func(t *testing.T) {
		u := newPlayer(t, s, ctx)
		run(t, u, botMatchAtCall(t, s, ctx, u))
	})
}

// An innings break whose chase failed to start after both sides locked is
// tried again once overdue, instead of sitting at the break.
func TestServiceOverdueBreakRetriesResume(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtCall(t, s, ctx, u)
	for i := 0; i < 200 && m.Status == StatusAwaitingCall; i++ {
		if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: pendingOf(t, m).Seq, Captain: true}); err != nil {
			t.Fatal(err)
		}
		m = reload(t, s, m.ID)
	}
	if m.Status != StatusBreak {
		t.Fatalf("match is %s, want %s", m.Status, StatusBreak)
	}
	drop := failOn(t, s, m.ID, `OLD.status = 'SIMULATING' AND NEW.status <> 'INNINGS_BREAK'`)
	if err := s.SubmitBreak(ctx, u, m.ID, BreakReq{}); err == nil {
		t.Fatal("the injected failure didn't happen")
	}
	if st := reload(t, s, m.ID).Status; st != StatusBreak {
		t.Fatalf("after the failed resume the match is %s, want %s", st, StatusBreak)
	}
	drop()

	if err := s.ResolveDue(ctx, overdue(t, s, m.ID)); err != nil {
		t.Fatal(err)
	}

	if st := reload(t, s, m.ID).Status; st == StatusBreak {
		t.Fatal("the overdue break wasn't resumed")
	}
}
