package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// overDecision is a player-vs-player match at its first over decision,
// with the toss won so home bats when homeBats is set.
func overDecision(t *testing.T, homeBats bool) (*match.LiveState, store.MatchRow, store.User, store.User) {
	t.Helper()
	cat := seedcatalog.All()
	for seed := int64(1); seed < 100; seed++ {
		home, away := bot.Generate(seed, 1000, cat).Lineup, bot.Generate(seed+7919, 1000, cat).Lineup
		live, _, err := match.NewLive(seed, home, away, "")
		if err != nil {
			t.Fatal(err)
		}
		if (live.Inn.BatSide == "home") != homeBats {
			continue
		}
		hu, au := store.User{ID: uuid.New()}, store.User{ID: uuid.New()}
		due := time.Now().Add(20 * time.Second)
		m := store.MatchRow{ID: uuid.New(), HomeUserID: hu.ID, AwayUserID: &au.ID, Status: match.StatusAwaitingCall,
			FlowVersion: 2, Seed: seed, CallDeadline: &due, State: mustMarshal(t, live)}
		return live, m, hu, au
	}
	t.Fatal("no seed gave that toss")
	return nil, store.MatchRow{}, store.User{}, store.User{}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// reloaded is a fresh copy of the state, as a request would read it.
func reloaded(t *testing.T, l *match.LiveState) *match.LiveState {
	t.Helper()
	var out match.LiveState
	if err := json.Unmarshal(mustMarshal(t, l), &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func callRowFor(t *testing.T, m store.MatchRow, seq int, side string, call engine.SideCall) store.CallRow {
	return store.CallRow{MatchID: m.ID, Seq: seq, Side: side, Kind: string(engine.DecisionOver),
		Payload: mustMarshal(t, map[string]any{"call": call, "source": "player"})}
}

func hasKey(v any, key string) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if k == key || hasKey(e, key) {
				return true
			}
		}
	case []any:
		for _, e := range x {
			if hasKey(e, key) {
				return true
			}
		}
	}
	return false
}

func TestPendingDTOHidesOpponent(t *testing.T) {
	for _, homeBats := range []bool{true, false} {
		t.Run(fmt.Sprintf("home bats %v", homeBats), func(t *testing.T) {
			live, m, hu, _ := overDecision(t, homeBats)
			p := live.Pending
			bat, bowl := live.Home, live.Away
			if !homeBats {
				bat, bowl = bowl, bat
			}
			// Away has made its call; its parts must not reach home.
			var awayCall engine.SideCall
			if homeBats {
				awayCall = engine.SideCall{Field: engine.FieldAttack, NextBowler: p.NextBowlers[len(p.NextBowlers)-1]}
			} else {
				awayCall = engine.SideCall{Approach: engine.ApproachAttack, Stroke: true}
			}
			rows := []store.CallRow{callRowFor(t, m, p.Seq, "away", awayCall)}

			dto := pendingDTO(m, reloaded(t, live), rows, hu)
			if dto == nil {
				t.Fatal("no pending call shown to home")
			}
			var got map[string]any
			if err := json.Unmarshal(mustMarshal(t, dto), &got); err != nil {
				t.Fatal(err)
			}
			raw := string(mustMarshal(t, dto))
			for _, key := range []string{"field", "approach", "call", "source"} {
				if hasKey(got["opponent"], key) || (key != "approach" && key != "field" && hasKey(got, key)) {
					t.Fatalf("home's view carries %q: %s", key, raw)
				}
			}
			if homeBats && (hasKey(got, "field") || hasKey(got, "nextBowler")) {
				t.Fatalf("the batting side sees a field or next bowler: %s", raw)
			}
			if !homeBats && hasKey(got, "approach") {
				t.Fatalf("the bowling side sees an approach: %s", raw)
			}
			if homeBats {
				if strings.Contains(raw, awayCall.NextBowler) || hasKey(got, "nextBowlers") || hasKey(got, "fields") {
					t.Fatalf("the batting side sees the bowling side's options or call: %s", raw)
				}
				if got["approaches"] == nil {
					t.Fatalf("no approaches for the batting side: %s", raw)
				}
			} else if hasKey(got, "approaches") || got["fields"] == nil || got["nextBowlers"] == nil {
				t.Fatalf("the bowling side's view is wrong: %s", raw)
			}

			role := "bat"
			if !homeBats {
				role = "bowl"
			}
			want := reloaded(t, live).Inn.AutoCall(bat, bowl, role)
			var cc engine.SideCall
			if err := json.Unmarshal(mustMarshal(t, got["captainCall"]), &cc); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cc, want) {
				t.Fatalf("captainCall %+v, want home's own %+v", cc, want)
			}
			if got["opponentAnswered"] != true || got["answered"] != false || got["yourTurn"] != true {
				t.Fatalf("answered %v, opponentAnswered %v, yourTurn %v", got["answered"], got["opponentAnswered"], got["yourTurn"])
			}
			if got["seq"] != float64(p.Seq) || got["kind"] != string(engine.DecisionOver) {
				t.Fatalf("seq %v kind %v", got["seq"], got["kind"])
			}
		})
	}

	// Nothing for someone who isn't in the match, or once it isn't waiting.
	live, m, _, _ := overDecision(t, true)
	if pendingDTO(m, live, nil, store.User{ID: uuid.New()}) != nil {
		t.Fatal("a stranger sees the pending call")
	}
	m.Status = match.StatusBreak
	if pendingDTO(m, live, nil, store.User{ID: m.HomeUserID}) != nil {
		t.Fatal("a pending call shown at the break")
	}
}

func TestCallErrorStatus(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{
		{match.ErrStaleCall, 409},
		{fmt.Errorf("resolving: %w", match.ErrStaleCall), 409},
		{match.ErrNotYourMatch, 403},
		{match.ErrNotYourCall, 400},
		{errors.New("the result isn't settled yet"), 400},
	} {
		if got := callStatus(c.err); got != c.want {
			t.Errorf("%v: %d, want %d", c.err, got, c.want)
		}
	}
}

// The seed decides every captain's call and every ball, so it stays hidden
// until the match is over.
func TestMatchSeedHiddenUntilComplete(t *testing.T) {
	for _, st := range []string{match.StatusLineup, match.StatusAwaitingCall, match.StatusBreak, match.StatusSuperOver, match.StatusSimulating} {
		if got := matchSeed(store.MatchRow{Status: st, Seed: 42}); got != nil {
			t.Errorf("seed at %s = %v, want hidden", st, got)
		}
	}
	if got := matchSeed(store.MatchRow{Status: match.StatusComplete, Seed: 42}); got != int64(42) {
		t.Errorf("seed at COMPLETE = %v, want 42", got)
	}
}

// "How it works" reads the call rules from the model, never hard-coded.
func TestEngineModelHasCallRules(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{}).engineModel(rec, httptest.NewRequest("GET", "/engine/model", nil))
	var body struct {
		Calls map[string]float64 `json:"calls"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"botReadShare": 0.27, "overCallGraceSeconds": 15, "nextBatterGraceSeconds": 8, "botIdleMinutes": 10, "missedInARow": 2}
	if !reflect.DeepEqual(body.Calls, want) {
		t.Fatalf("calls = %v, want %v", body.Calls, want)
	}
}

// Every number behind cards, momentum and reviews is published, so the web
// never hard-codes one.
func TestEngineModelHasPhase3bRules(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{}).engineModel(rec, httptest.NewRequest("GET", "/engine/model", nil))
	var body struct {
		TacticHand map[string]float64 `json:"tacticHand"`
		Momentum   map[string]float64 `json:"momentum"`
		Reviews    map[string]float64 `json:"reviews"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		got, want map[string]float64
	}{
		{"tacticHand", body.TacticHand, map[string]float64{"size": 3, "captainPlayBase": 0.65, "captainPlayTacticsDivisor": 200}},
		{"momentum", body.Momentum, map[string]float64{"max": 3, "runsAbovePar": 3, "runsBelowPar": 3, "wickets": 2,
			"captainPlayBase": 0.6, "captainPlayTacticsDivisor": 250}},
		{"reviews", body.Reviews, map[string]float64{"closeDotShare": 0.10, "umpireWrongOut": 0.22, "umpireWrongNotOut": 0.22, "cueRight": 0.70,
			"appealLbwSpin": 0.6, "appealLbwPace": 0.4, "captainReviewBase": 0.5, "captainReviewTacticsDivisor": 200}},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

// Each over call names the batter on strike for that over: the one who
// faces its first ball.
func TestPendingDTONamesStriker(t *testing.T) {
	for _, homeBats := range []bool{true, false} {
		live, m, hu, au := overDecision(t, homeBats)
		checked := 0
		for live.Pending != nil && checked < 4 {
			p := live.Pending
			answers := map[string]match.Answer{}
			for _, side := range p.Sides {
				answers[side] = match.Answer{Side: side, Source: "captain"}
			}
			want := ""
			if p.Kind == engine.DecisionOver {
				m.State = mustMarshal(t, live)
				for _, u := range []store.User{hu, au} {
					got, _ := pendingDTO(m, reloaded(t, live), nil, u)["striker"].(string)
					if want == "" {
						want = got
					}
					if got == "" || got != want {
						t.Fatalf("over %d: striker %q for one viewer, %q for the other", p.Over+1, want, got)
					}
				}
			}
			step, err := live.Resolve(p.Seq, answers)
			if err != nil {
				t.Fatal(err)
			}
			if want != "" {
				if len(step.Balls) == 0 || step.Balls[0].StrikerID != want {
					t.Fatalf("over %d: named %s on strike, first ball faced by %v", p.Over+1, want, step.Balls)
				}
				checked++
			}
		}
		if checked < 4 {
			t.Fatalf("only %d over calls checked", checked)
		}
	}
}

// A side whose calls went to its captain is told why; the other side's
// handover is not its business.
func TestCaptainPlaysForViewerOnly(t *testing.T) {
	live, m, hu, au := overDecision(t, true)
	if got := captainPlays(m, live, hu); got != "" {
		t.Fatalf("nothing handed yet, got %q", got)
	}
	live.Handed["home"] = "missed"
	if got := captainPlays(m, live, hu); got != "missed" {
		t.Fatalf("home after two missed calls: got %q, want missed", got)
	}
	if got := captainPlays(m, live, au); got != "" {
		t.Fatalf("away sees home's handover: %q", got)
	}
	if got := captainPlays(m, live, store.User{ID: uuid.New()}); got != "" {
		t.Fatalf("a stranger sees a handover: %q", got)
	}
	if got := captainPlays(m, nil, hu); got != "" {
		t.Fatalf("no live state, got %q", got)
	}
}
