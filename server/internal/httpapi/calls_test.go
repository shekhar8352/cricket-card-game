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
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// overDecision is a player-vs-player match at its first over decision,
// with the toss won so home bats when homeBats is set.
func overDecision(t *testing.T, homeBats bool) (*match.LiveState, store.MatchRow, store.User, store.User) {
	t.Helper()
	return overDecisionFrom(t, 1, homeBats)
}

// overDecisionFrom is overDecision, trying seeds from first on.
func overDecisionFrom(t *testing.T, first int64, homeBats bool) (*match.LiveState, store.MatchRow, store.User, store.User) {
	t.Helper()
	cat := seedcatalog.All()
	for seed := first; seed < first+99; seed++ {
		home, away := bot.Generate(seed, 1000, cat, bot.Limits{}).Lineup, bot.Generate(seed+7919, 1000, cat, bot.Limits{}).Lineup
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

			dto := pendingDTO(m, reloaded(t, live), rows, hu, true)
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
	if pendingDTO(m, live, nil, store.User{ID: uuid.New()}, true) != nil {
		t.Fatal("a stranger sees the pending call")
	}
	m.Status = match.StatusBreak
	if pendingDTO(m, live, nil, store.User{ID: m.HomeUserID}, true) != nil {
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
	(&Server{Store: &store.Store{}}).engineModel(rec, httptest.NewRequest("GET", "/engine/model", nil))
	var body struct {
		Calls map[string]float64 `json:"calls"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"botReadShare": 0.27, "overCallGraceSeconds": 15, "nextBatterGraceSeconds": 8, "reviewGraceSeconds": 8, "reviewAppealSeconds": 5, "botIdleMinutes": 10, "missedInARow": 2}
	if !reflect.DeepEqual(body.Calls, want) {
		t.Fatalf("calls = %v, want %v", body.Calls, want)
	}
}

// The rules page shows how strong bots are in each arena from the model.
func TestEngineModelHasArenaBoost(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{Store: &store.Store{}}).engineModel(rec, httptest.NewRequest("GET", "/engine/model", nil))
	var body struct {
		ArenaBoost map[string]float64 `json:"arenaBoost"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{}
	for _, a := range trophy.Arenas {
		want[a.Name] = bot.ArenaBoost(a.Name)
	}
	if !reflect.DeepEqual(body.ArenaBoost, want) {
		t.Fatalf("arenaBoost = %v, want %v", body.ArenaBoost, want)
	}
}

// Every number behind cards, momentum and reviews is published, so the web
// never hard-codes one.
func TestEngineModelHasPhase3bRules(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{Store: &store.Store{}}).engineModel(rec, httptest.NewRequest("GET", "/engine/model", nil))
	var body struct {
		TacticHand map[string]float64 `json:"tacticHand"`
		Momentum   map[string]float64 `json:"momentum"`
		Reviews    map[string]float64 `json:"reviews"`
		Odds       map[string]float64 `json:"oddsPreview"`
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
		{"oddsPreview", body.Odds, map[string]float64{"runsLow": 0.25, "runsHigh": 0.75}},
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
					got, _ := pendingDTO(m, reloaded(t, live), nil, u, true)["striker"].(string)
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
				first := ""
				if len(step.Balls) > 0 {
					first = step.Balls[0].StrikerID
				} else if c := live.CloseCall(); c != nil { // the first ball waits on a review
					first = c.Ball.StrikerID
				}
				if first != want {
					t.Fatalf("over %d: named %s on strike, first ball faced by %q", p.Over+1, want, first)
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

// Both hands are public ("which cards, not when they'll be played"); the
// cards playable this over are each viewer's own.
func TestPendingDTOCards(t *testing.T) {
	for _, homeBats := range []bool{true, false} {
		live, m, hu, au := overDecision(t, homeBats)
		bat, bowl := live.Home, live.Away
		if !homeBats {
			bat, bowl = bowl, bat
		}
		batCards, bowlCards := reloaded(t, live).Inn.CardOptions(bat, bowl)
		want := map[string][]string{live.Inn.BatSide: batCards, live.Inn.BowlSide: bowlCards}
		for side, u := range map[string]store.User{"home": hu, "away": au} {
			other := map[string]string{"home": "away", "away": "home"}[side]
			rows := []store.CallRow{callRowFor(t, m, live.Pending.Seq, other, engine.SideCall{Card: want[other][0]})}
			dto := pendingDTO(m, reloaded(t, live), rows, u, true)
			if got, _ := dto["cards"].([]string); len(got) == 0 || !reflect.DeepEqual(got, want[side]) {
				t.Errorf("home bats %v: %s sees cards %v, want its own %v", homeBats, side, dto["cards"], want[side])
			}
			if raw := string(mustMarshal(t, dto)); strings.Contains(raw, want[other][0]) {
				t.Errorf("home bats %v: %s's view names the other side's card %s: %s", homeBats, side, want[other][0], raw)
			}
		}
		hands := handsDTO(live)
		for _, side := range []string{"home", "away"} {
			if got := hands[side]; len(got) != engine.HandSize || !reflect.DeepEqual(got, live.Inn.Hands[side]) {
				t.Errorf("hands[%s] = %v, want %v", side, got, live.Inn.Hands[side])
			}
		}
	}

	// A match saved before tactic cards shows empty hands, not null.
	live, _, _, _ := overDecision(t, true)
	live.Inn.Hands = nil
	if raw := string(mustMarshal(t, handsDTO(live))); raw != `{"away":[],"home":[]}` {
		t.Errorf("hands without cards: %s", raw)
	}
	if handsDTO(nil) != nil {
		t.Error("hands shown without a live match")
	}
}

// Both players see the close call; only the side that may review it can
// answer, and nothing about the truth or the dice is in either view.
func TestPendingDTOReview(t *testing.T) {
	sides := map[string]bool{}
	// Not every match has a close call for each side, so play several.
	for i := 0; i < 8; i++ {
		live, m, hu, au := overDecisionFrom(t, int64(1+100*i), i%2 == 0)
		for live.Pending != nil {
			if live.Pending.Kind == engine.DecisionReview {
				c := live.CloseCall()
				sides[c.Side] = true
				m.State = mustMarshal(t, live)
				for side, u := range map[string]store.User{"home": hu, "away": au} {
					dto := pendingDTO(m, reloaded(t, live), nil, u, true)
					var got map[string]any
					if err := json.Unmarshal(mustMarshal(t, dto), &got); err != nil {
						t.Fatal(err)
					}
					if mine := side == c.Side; got["yourTurn"] != mine || got["opponentAnswered"] != mine {
						t.Fatalf("%s's review, %s's view: yourTurn %v, opponentAnswered %v", c.Side, side, got["yourTurn"], got["opponentAnswered"])
					}
					rv, _ := got["review"].(map[string]any)
					ball, _ := rv["ball"].(map[string]any)
					if rv["side"] != c.Side || rv["kind"] != string(c.Kind) || rv["onFieldOut"] != c.OnFieldOut || rv["cue"] != c.Cue ||
						ball["strikerId"] != c.Ball.StrikerID || ball["seq"] != float64(c.Ball.Seq) {
						t.Fatalf("review shown as %v, want %+v", rv, c)
					}
					if len(rv) != 5 {
						t.Fatalf("review carries %d parts: %v", len(rv), rv)
					}
					for _, key := range []string{"delivery", "answer", "seed", "captainCall", "approaches", "fields", "cards", "batters", "odds"} {
						if hasKey(got, key) {
							t.Fatalf("%s's view of a review carries %q: %v", side, key, got)
						}
					}
				}
			}
			answers := map[string]match.Answer{}
			for _, side := range live.Pending.Sides {
				answers[side] = match.Answer{Side: side, Source: "captain"}
			}
			if _, err := live.Resolve(live.Pending.Seq, answers); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(sides) != 2 {
		t.Fatalf("only %v had a review to show", sides)
	}
}

// Each side starts the innings with its review and has it until one fails.
func TestReviewsLeftDTO(t *testing.T) {
	live, _, _, _ := overDecision(t, true)
	if got := reviewsLeftDTO(live); !reflect.DeepEqual(got, map[string]bool{"home": true, "away": true}) {
		t.Fatalf("at the start: %v", got)
	}
	live.Inn.ReviewLost = map[string]bool{"away": true}
	if got := reviewsLeftDTO(live); !reflect.DeepEqual(got, map[string]bool{"home": true, "away": false}) {
		t.Fatalf("after away's review failed: %v", got)
	}
	if reviewsLeftDTO(nil) != nil {
		t.Fatal("reviews shown without a live match")
	}
}

// The bar, who holds an extra use, and one entry per finished over of the
// match, so the page can move the bar in step with the balls.
func TestMomentumDTO(t *testing.T) {
	if momentumDTO(nil) != nil {
		t.Fatal("momentum shown without a live match")
	}
	charged := 0
	for seed := int64(1); seed <= 12; seed++ {
		cat := seedcatalog.All()
		home, away := bot.Generate(seed, 1000, cat, bot.Limits{}).Lineup, bot.Generate(seed+7919, 1000, cat, bot.Limits{}).Lineup
		live, _, err := match.NewLive(seed, home, away, "")
		if err != nil {
			t.Fatal(err)
		}
		firstOvers := 0
		check := func() {
			t.Helper()
			var got struct {
				Bar     int             `json:"bar"`
				Charged map[string]bool `json:"charged"`
				Overs   []momentumOver  `json:"overs"`
			}
			if err := json.Unmarshal(mustMarshal(t, momentumDTO(live)), &got); err != nil {
				t.Fatal(err)
			}
			if got.Bar != live.Inn.Mem.Bar || got.Charged["home"] != live.Inn.Mem.Charged["home"] || got.Charged["away"] != live.Inn.Mem.Charged["away"] || len(got.Charged) != 2 {
				t.Fatalf("seed %d: %+v, memory %+v", seed, got, live.Inn.Mem)
			}
			finished := len(live.Inn.Calls)
			if live.Inn.Mid != nil {
				finished-- // the over under way isn't decided
			}
			if len(got.Overs) != firstOvers+finished || got.Overs == nil {
				t.Fatalf("seed %d: %d overs shown, want %d + %d", seed, len(got.Overs), firstOvers, finished)
			}
			for i, o := range got.Overs {
				innings, over := 0, i
				if i >= firstOvers && live.Inn.Innings == 1 {
					innings, over = 1, i-firstOvers
				}
				if o.Innings != innings || o.Over != over {
					t.Fatalf("seed %d: entry %d is over %d of innings %d", seed, i, o.Over, o.Innings)
				}
				if o.Charged != "" {
					charged++
					if o.Charged != o.WonBy {
						t.Fatalf("seed %d: %s charged by an over %q won", seed, o.Charged, o.WonBy)
					}
				}
			}
			if n := len(got.Overs); n > 0 && got.Overs[n-1].Bar != got.Bar {
				t.Fatalf("seed %d: last over left the bar at %d, now %d", seed, got.Overs[n-1].Bar, got.Bar)
			}
		}
		for innings := 0; innings < 2; innings++ {
			for live.Pending != nil {
				check()
				answers := map[string]match.Answer{}
				for _, side := range live.Pending.Sides {
					answers[side] = match.Answer{Side: side, Source: "captain"}
				}
				if _, err := live.Resolve(live.Pending.Seq, answers); err != nil {
					t.Fatal(err)
				}
			}
			check()
			if innings == 0 {
				live.CloseFirst()
				firstOvers = len(live.First.Innings.Calls)
				if firstOvers == 0 {
					t.Fatal("the first innings kept no calls")
				}
				if _, err := live.StartSecond(seed, live.Home, live.Away, engine.CallCaptain, engine.CallCaptain); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if charged == 0 {
		t.Fatal("the bar never filled in 12 matches")
	}
}

// The odds preview is each viewer's own: a grid with no card, then one for
// each card they can play, and nothing once their call is made.
func TestPendingDTOOdds(t *testing.T) {
	seen := map[engine.DecisionKind]bool{}
	// Not every match asks for a next batter, so play several.
	for i := 0; i < 8; i++ {
		homeBats := i%2 == 0
		live, m, hu, au := overDecisionFrom(t, int64(1+100*i), homeBats)
		overs := 0
		for live.Pending != nil && (overs < 3 || len(seen) < 2) {
			p := live.Pending
			seen[p.Kind] = true
			m.State = mustMarshal(t, live)
			bat, bowl := live.Home, live.Away
			if live.Inn.BatSide == "away" {
				bat, bowl = bowl, bat
			}
			for side, u := range map[string]store.User{"home": hu, "away": au} {
				dto := pendingDTO(m, reloaded(t, live), nil, u, true)
				if p.Kind != engine.DecisionOver {
					if _, ok := dto["odds"]; ok {
						t.Fatalf("odds at a %s decision", p.Kind)
					}
					continue
				}
				var got []cardOdds
				if err := json.Unmarshal(mustMarshal(t, dto["odds"]), &got); err != nil {
					t.Fatal(err)
				}
				cards := dto["cards"].([]string)
				if len(got) != 1+len(cards) || got[0].Card != "" {
					t.Fatalf("%s sees %d grids for cards %v", side, len(got), cards)
				}
				for i, o := range got {
					if i > 0 && o.Card != cards[i-1] {
						t.Fatalf("grid %d is for %q, want %q", i, o.Card, cards[i-1])
					}
					batCard, bowlCard := o.Card, ""
					if side == live.Inn.BowlSide {
						batCard, bowlCard = "", o.Card
					}
					want, err := reloaded(t, live).Inn.OverOdds(bat, bowl, batCard, bowlCard)
					if err != nil || o.Grid != want {
						t.Fatalf("%s's grid with %q is %v, want %v (%v)", side, o.Card, o.Grid, want, err)
					}
				}
				// Gone once they have called, or their captain has their calls.
				rows := []store.CallRow{callRowFor(t, m, p.Seq, side, engine.SideCall{})}
				if _, ok := pendingDTO(m, reloaded(t, live), rows, u, true)["odds"]; ok {
					t.Fatalf("%s still sees odds after calling", side)
				}
				handed := reloaded(t, live)
				handed.Hand(side, "missed")
				if _, ok := pendingDTO(m, handed, nil, u, true)["odds"]; ok {
					t.Fatalf("%s still sees odds after handing over", side)
				}
			}
			if p.Kind == engine.DecisionOver {
				overs++
			}
			answers := map[string]match.Answer{}
			for _, side := range p.Sides {
				answers[side] = match.Answer{Side: side, Source: "captain"}
			}
			if _, err := live.Resolve(p.Seq, answers); err != nil {
				t.Fatal(err)
			}
		}
		if overs == 0 {
			t.Fatalf("home bats %v: checked no overs", homeBats)
		}
	}
	if !seen[engine.DecisionNextBatter] {
		t.Fatalf("no next batter decision checked, only %v", seen)
	}
}

// Everything the live state adds to a match response, for each player. The
// odds are only worked out when asked for: a list of matches leaves them out.
func TestLiveFields(t *testing.T) {
	live, m, hu, au := overDecision(t, true)
	for side, u := range map[string]store.User{"home": hu, "away": au} {
		var got struct {
			Pending     map[string]any      `json:"pending"`
			Hands       map[string][]string `json:"hands"`
			ReviewsLeft map[string]bool     `json:"reviewsLeft"`
			Momentum    *struct {
				Bar   *int  `json:"bar"`
				Overs []any `json:"overs"`
			} `json:"momentum"`
			HomeWin      []float64 `json:"homeWin"`
			BotReads     []any     `json:"botReads"`
			CanFinish    *bool     `json:"canFinish"`
			CaptainPlays *string   `json:"captainPlays"`
		}
		if err := json.Unmarshal(mustMarshal(t, liveFields(m, reloaded(t, live), nil, u, true)), &got); err != nil {
			t.Fatal(err)
		}
		if got.Pending["yourTurn"] != true || got.Pending["odds"] == nil {
			t.Fatalf("%s: pending %v, want an open call with odds", side, got.Pending)
		}
		if len(got.Hands["home"]) != engine.HandSize || len(got.Hands["away"]) != engine.HandSize {
			t.Fatalf("%s: hands %v, want %d cards a side", side, got.Hands, engine.HandSize)
		}
		if !got.ReviewsLeft["home"] || !got.ReviewsLeft["away"] {
			t.Fatalf("%s: reviewsLeft %v, want both", side, got.ReviewsLeft)
		}
		if got.Momentum == nil || got.Momentum.Bar == nil || *got.Momentum.Bar != 0 || got.Momentum.Overs == nil || len(got.Momentum.Overs) != 0 {
			t.Fatalf("%s: momentum %+v, want a level bar and an empty list of overs", side, got.Momentum)
		}
		if got.BotReads == nil || got.CanFinish == nil || *got.CanFinish || got.CaptainPlays == nil || *got.CaptainPlays != "" {
			t.Fatalf("%s: botReads %v, canFinish %v, captainPlays %v", side, got.BotReads, got.CanFinish, got.CaptainPlays)
		}

		listed := liveFields(m, reloaded(t, live), nil, u, false)
		pending := listed["pending"].(map[string]any)
		if _, ok := pending["odds"]; ok || pending["yourTurn"] != true || pending["cards"] == nil {
			t.Fatalf("%s: a listed match's pending call is %v, want everything but the odds", side, pending)
		}
	}

	// An older match has no live state and gets none of its fields.
	old := liveFields(store.MatchRow{ID: uuid.New(), HomeUserID: hu.ID, FlowVersion: 1, Status: match.StatusComplete}, nil, nil, hu, true)
	for _, key := range []string{"homeWin", "botReads", "hands", "reviewsLeft", "momentum"} {
		if _, ok := old[key]; ok {
			t.Fatalf("an older match carries %q: %v", key, old)
		}
	}
	if old["canFinish"] != false || old["flowVersion"] != 1 {
		t.Fatalf("an older match's fields are %v", old)
	}
}
