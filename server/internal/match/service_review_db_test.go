package match

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// botMatchAtReview plays bot matches by captain until one waits on u's review.
func botMatchAtReview(t *testing.T, s *Service, ctx context.Context, u store.User) store.MatchRow {
	t.Helper()
	for i := 0; i < 60; i++ {
		m := botMatchAtCall(t, s, ctx, u)
		for m.Status == StatusAwaitingCall {
			p := pendingOf(t, m)
			if p.Kind == engine.DecisionReview {
				return m
			}
			if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: p.Seq, Captain: true}); err != nil {
				t.Fatal(err)
			}
			m = reload(t, s, m.ID)
		}
	}
	t.Fatal("no review for the player in 60 innings")
	return store.MatchRow{}
}

func rowFor(t *testing.T, s *Service, m store.MatchRow, seq int, side string) (store.CallRow, callPayload) {
	t.Helper()
	rows, err := s.Store.CallsFor(context.Background(), m.ID, seq)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Side == side {
			var p callPayload
			if err := json.Unmarshal(r.Payload, &p); err != nil {
				t.Fatal(err)
			}
			return r, p
		}
	}
	t.Fatalf("no row for %s at decision %d", side, seq)
	return store.CallRow{}, callPayload{}
}

// A player who misses a review in a bot match loses only that review: the
// umpire's call stands, the match plays on, and their next over call still
// waits ten minutes.
func TestServiceReviewTimesOut(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtReview(t, s, ctx, u)
	if wait := time.Until(*m.CallDeadline); wait > 5*time.Minute {
		t.Fatalf("a bot match's review waits %v, want seconds", wait)
	}
	live, err := liveOf(m)
	if err != nil {
		t.Fatal(err)
	}
	seq, call, balls := live.Pending.Seq, live.CloseCall(), len(live.Balls)

	if err := s.ResolveDue(ctx, overdue(t, s, m.ID)); err != nil {
		t.Fatal(err)
	}

	row, p := rowFor(t, s, m, seq, "home")
	if p.Source != "timeout" || row.Kind != "review" || !row.Auto {
		t.Fatalf("the missed review is stored as %s %+v", row.Kind, p)
	}
	after := reload(t, s, m.ID)
	if live, err = liveOf(after); err != nil {
		t.Fatal(err)
	}
	if live.handed("home") {
		t.Fatalf("a missed review handed the match to the captain (%s)", live.Handed["home"])
	}
	if len(live.Balls) <= balls {
		t.Fatalf("%d balls before the timeout, %d after", balls, len(live.Balls))
	}
	if b := live.Balls[balls]; b.Review == nil || b.Review.Reviewed || (b.Dismissal != nil) != call.OnFieldOut {
		t.Fatalf("the umpire's call didn't stand: %+v", b)
	}
	for i := 0; i < 20 && after.Status == StatusAwaitingCall && pendingOf(t, after).Kind != engine.DecisionOver; i++ {
		if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: pendingOf(t, after).Seq, Captain: true}); err != nil {
			t.Fatal(err)
		}
		after = reload(t, s, m.ID)
	}
	if after.Status == StatusAwaitingCall {
		if wait := time.Until(*after.CallDeadline); wait < BotIdle-time.Minute {
			t.Fatalf("the next over call waits only %v, want about %v", wait, BotIdle)
		}
	}
}

// An answer that comes after the timeout is refused as stale, and a second
// answer to the same review as already made or stale: the ball plays once.
func TestServiceReviewLateAnswer(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	yes := true
	m := botMatchAtReview(t, s, ctx, u)
	seq := pendingOf(t, m).Seq
	if err := s.ResolveDue(ctx, overdue(t, s, m.ID)); err != nil {
		t.Fatal(err)
	}
	before := reload(t, s, m.ID)
	if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: seq, Review: &yes}); !errors.Is(err, ErrStaleCall) {
		t.Fatalf("a late answer: %v, want stale", err)
	}
	if after := reload(t, s, m.ID); string(after.BallLog) != string(before.BallLog) || string(after.State) != string(before.State) {
		t.Fatal("a late answer changed the match")
	}

	// In time: stored with the answer, and only once.
	m = botMatchAtReview(t, s, ctx, u)
	seq = pendingOf(t, m).Seq
	if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: seq}); err == nil {
		t.Fatal("a review answer without yes or no was accepted")
	}
	if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: seq, Review: &yes}); err != nil {
		t.Fatal(err)
	}
	if row, p := rowFor(t, s, m, seq, "home"); p.Review == nil || !*p.Review || p.Source != "player" || row.Auto {
		t.Fatalf("stored %+v", p)
	}
	before = reload(t, s, m.ID)
	if err := s.SubmitCall(ctx, u, m.ID, CallReq{Seq: seq, Review: &yes}); !errors.Is(err, ErrStaleCall) {
		t.Fatalf("a second answer: %v, want stale", err)
	}
	if after := reload(t, s, m.ID); string(after.BallLog) != string(before.BallLog) {
		t.Fatal("a second answer changed the match")
	}
}

// Finish-the-match style handovers settle a review that is waiting.
func TestServiceHandOverDuringReview(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtReview(t, s, ctx, u)
	seq := pendingOf(t, m).Seq
	if err := s.handSide(ctx, m.ID, "home", "finish"); err != nil {
		t.Fatal(err)
	}
	after := reload(t, s, m.ID)
	if after.Status == StatusAwaitingCall || after.Status == StatusSimulating {
		t.Fatalf("a finished match is still %s", after.Status)
	}
	if _, p := rowFor(t, s, m, seq, "home"); p.Source != "finish" {
		t.Fatalf("the review is stored as %+v", p)
	}
}

// A tournament match nobody turned up for plays through its reviews.
func TestServiceAutoPlayWithReviews(t *testing.T) {
	s, ctx := testService(t)
	h, a := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	for i := 0; i < 20; i++ {
		m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: h.ID, AwayUserID: &a.ID, Status: StatusLineup,
			Mode: ModeFriendly, Seed: int64(1000 + i)})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.AutoPlay(ctx, m.ID); err != nil {
			t.Fatal(err)
		}
		done := reload(t, s, m.ID)
		if done.Status != StatusComplete {
			t.Fatalf("auto play left the match at %s", done.Status)
		}
		var n int
		if err := s.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM match_calls WHERE match_id = $1 AND kind = 'review'`, m.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
	}
	t.Fatal("no review in 20 matches")
}
