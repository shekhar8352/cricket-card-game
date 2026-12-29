package match

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
)

func testSides(seed int64) (engine.Lineup, engine.Lineup) {
	cat := seedcatalog.All()
	return bot.Generate(seed, 1000, cat, bot.Limits{}).Lineup, bot.Generate(seed+7919, 1000, cat, bot.Limits{}).Lineup
}

func liveJSON(t *testing.T, l *LiveState) string {
	t.Helper()
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func reloadLive(t *testing.T, l *LiveState) *LiveState {
	t.Helper()
	var out LiveState
	if err := json.Unmarshal([]byte(liveJSON(t, l)), &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

// withMove gives the captain the masterstroke code.
func withMove(l engine.Lineup, code string) engine.Lineup {
	cards := append([]engine.Card(nil), l.Cards...)
	for i := range cards {
		if cards[i].ID == engine.CaptainOf(l).ID {
			cp := engine.CaptaincyOf(cards[i])
			cp.Masterstroke = code
			cards[i].Captaincy = &cp
		}
	}
	l.Cards = cards
	return l
}

func captainAnswer(l *LiveState, side string) Answer { return Answer{Side: side, Source: "captain"} }

// liveRun is one match driven through LiveState.
type liveRun struct {
	live    *LiveState
	result  engine.MatchResult
	calls   []CallRecord
	balls   []engine.BallEvent
	homeWin []float64
	reveals []Reveal
}

// playLive drives a whole match: answer gives each player's answer to each
// pending decision; the break calls are the captains'. With reload the
// state goes through JSON before every step. watch, if set, sees the state
// before each answer.
func playLive(t *testing.T, seed int64, home, away engine.Lineup, botSide string, answer func(l *LiveState, side string) Answer, reload bool, watch func(l *LiveState)) liveRun {
	t.Helper()
	l, step, err := NewLive(seed, home, away, botSide)
	if err != nil {
		t.Fatal(err)
	}
	var run liveRun
	add := func(s Step) {
		run.calls = append(run.calls, s.Calls...)
		run.balls = append(run.balls, s.Balls...)
		run.homeWin = append(run.homeWin, s.HomeWin...)
		run.reveals = append(run.reveals, s.Reveals...)
	}
	add(step)
	for innings := 0; innings < 2; innings++ {
		for l.Pending != nil {
			if reload {
				l = reloadLive(t, l)
			}
			if watch != nil {
				watch(l)
			}
			answers := map[string]Answer{}
			for _, side := range l.Pending.Sides {
				answers[side] = answer(l, side)
			}
			s, err := l.Resolve(l.Pending.Seq, answers)
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
			add(s)
		}
		if innings == 0 {
			l.CloseFirst()
			s, err := l.StartSecond(seed, l.Home, l.Away, engine.CallCaptain, engine.CallCaptain)
			if err != nil {
				t.Fatal(err)
			}
			add(s)
		}
	}
	run.live, run.result = l, l.Result(engine.CallCaptain, engine.CallCaptain)
	return run
}

func TestLiveCaptainMatchEqualsSimulate(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		home, away := testSides(seed)
		run := playLive(t, seed, home, away, "", captainAnswer, false, nil)
		got, home, away := run.result, run.live.Home, run.live.Away // the snapshotted lineups
		fi, err := engine.SimulateFirstInnings(seed, home, away, engine.TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		want, err := engine.SimulateSecondInnings(seed, home, away, fi, engine.CallCaptain, engine.CallCaptain)
		if err != nil {
			t.Fatal(err)
		}
		// Player of the match breaks a points tie by map order (engine
		// playerOfMatch, before 2b), so it is left out.
		got.POTM, want.POTM = "", ""
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		if string(g) != string(w) {
			t.Fatalf("seed %d: captain-decided live match differs from Simulate\n got %.300s\nwant %.300s", seed, g, w)
		}
	}
}

func TestLivePendingSides(t *testing.T) {
	for seed := int64(1); seed <= 10; seed++ {
		home, away := testSides(seed)
		playLive(t, seed, home, away, "away", captainAnswer, false, func(l *LiveState) {
			p := l.Pending
			if len(p.Sides) != 1 || p.Sides[0] != "home" {
				t.Fatalf("seed %d: pending %s waits for %v", seed, p.Kind, p.Sides)
			}
			if p.Kind == engine.DecisionNextBatter && l.Inn.BatSide != "home" {
				t.Fatalf("seed %d: play stopped for the bot's next batter", seed)
			}
			if p.Kind == engine.DecisionOver && (p.Bowler == "" || p.Ball != 0) {
				t.Fatalf("seed %d: over decision %+v", seed, p)
			}
		})
	}
}

func TestLiveStaleCall(t *testing.T) {
	home, away := testSides(3)
	l, _, err := NewLive(3, home, away, "away")
	if err != nil {
		t.Fatal(err)
	}
	seq := l.Pending.Seq
	before := liveJSON(t, l)
	if err := l.Check(seq-1, Answer{Side: "home", Source: "captain"}); !errors.Is(err, ErrStaleCall) {
		t.Fatalf("an old seq: %v", err)
	}
	if _, err := l.Resolve(seq+1, map[string]Answer{"home": {Side: "home", Source: "captain"}}); !errors.Is(err, ErrStaleCall) {
		t.Fatalf("a future seq: %v", err)
	}
	if liveJSON(t, l) != before {
		t.Fatal("a stale call changed the state")
	}
	if _, err := l.Resolve(seq, map[string]Answer{"home": {Side: "home", Source: "captain"}}); err != nil {
		t.Fatal(err)
	}
	after := liveJSON(t, l)
	if _, err := l.Resolve(seq, map[string]Answer{"home": {Side: "home", Source: "captain"}}); !errors.Is(err, ErrStaleCall) {
		t.Fatalf("resolving the same decision twice: %v", err)
	}
	if liveJSON(t, l) != after {
		t.Fatal("a repeated call changed the state")
	}
}

func TestLiveResolveOnce(t *testing.T) {
	home, away := testSides(4)
	l, _, err := NewLive(4, home, away, "")
	if err != nil {
		t.Fatal(err)
	}
	answers := map[string]Answer{"home": {Side: "home", Source: "captain"}, "away": {Side: "away", Source: "captain"}}
	seq := l.Pending.Seq
	s1, err := l.Resolve(seq, answers)
	if err != nil {
		t.Fatal(err)
	}
	n := len(l.Balls)
	if _, err := l.Resolve(seq, answers); err == nil {
		t.Fatal("the same decision resolved twice")
	}
	if len(l.Balls) != n || len(s1.Balls) == 0 {
		t.Fatalf("balls %d then %d", len(s1.Balls), len(l.Balls))
	}
}

func TestLiveBadCallLeavesState(t *testing.T) {
	home, away := testSides(5)
	l0, _, err := NewLive(5, home, away, "")
	if err != nil {
		t.Fatal(err)
	}
	// Each captain holds a move for the other role, so neither side's
	// masterstroke can be called.
	moves := map[string]string{l0.Inn.BatSide: "trap_set", l0.Inn.BowlSide: "all_out_attack"}
	home, away = withMove(home, moves["home"]), withMove(away, moves["away"])
	l, _, err := NewLive(5, home, away, "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Inn.BatSide != l0.Inn.BatSide {
		t.Fatal("the toss changed with the captains' moves")
	}
	seq := l.Pending.Seq
	bat, bowl := l.Inn.BatSide, l.Inn.BowlSide
	fielder := ""
	bowlL := l.Home
	if bowl == "away" {
		bowlL = l.Away
	}
	for _, c := range bowlL.Cards {
		if c.ID != l.Pending.Bowler && !slices.Contains(l.Pending.NextBowlers, c.ID) {
			fielder = c.ID
		}
	}
	bad := []Answer{
		{Side: bat, Source: "player", Call: &engine.SideCall{Field: engine.FieldAttack}},
		{Side: bowl, Source: "player", Call: &engine.SideCall{Approach: engine.ApproachAttack}},
		{Side: bat, Source: "player", Call: &engine.SideCall{Approach: "sideways"}},
		{Side: bat, Source: "player", Call: &engine.SideCall{Stroke: true}},
		{Side: bowl, Source: "player", Call: &engine.SideCall{Stroke: true}},
		{Side: bat, Source: "bot"},
		{Side: bowl, Source: "player", Call: &engine.SideCall{NextBowler: fielder}},
		{Side: bat, Source: "player", Batter: "someone"},
		{Side: bat, Source: "captain", Call: &engine.SideCall{Approach: engine.ApproachAttack}},
	}
	before := liveJSON(t, l)
	for i, a := range bad {
		if err := l.Check(seq, a); err == nil {
			t.Fatalf("bad answer %d accepted by Check", i)
		}
		other := map[string]string{"home": "away", "away": "home"}[a.Side]
		if _, err := l.Resolve(seq, map[string]Answer{a.Side: a, other: {Side: other, Source: "captain"}}); err == nil {
			t.Fatalf("bad answer %d accepted by Resolve", i)
		}
		if liveJSON(t, l) != before {
			t.Fatalf("bad answer %d changed the state", i)
		}
	}
	// In a bot match the bot's side is not the player's to answer.
	b, _, err := NewLive(5, home, away, "away")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Check(b.Pending.Seq, Answer{Side: "away", Source: "captain"}); !errors.Is(err, ErrNotYourCall) {
		t.Fatalf("answering for the bot: %v", err)
	}
	// A pick outside the options is refused at a next-batter decision.
	for seed := int64(1); seed <= 20; seed++ {
		h, a := testSides(seed)
		found := false
		playLive(t, seed, h, a, "away", captainAnswer, false, func(l *LiveState) {
			if found || l.Pending.Kind != engine.DecisionNextBatter {
				return
			}
			found = true
			before := liveJSON(t, l)
			in := l.Inn.StrikerID
			if in == "" {
				in = l.Inn.NonStrikerID
			}
			if err := l.Check(l.Pending.Seq, Answer{Side: "home", Source: "player", Batter: in}); err == nil {
				t.Fatal("a batter already in was accepted")
			}
			if liveJSON(t, l) != before {
				t.Fatal("Check changed the state")
			}
		})
		if found {
			return
		}
	}
	t.Fatal("no next-batter decision in 20 matches")
}

func TestLiveResumesAfterReload(t *testing.T) {
	reviews := 0
	for seed := int64(1); seed <= 8; seed++ {
		reviews += resumesAfterReload(t, seed)
	}
	if reviews == 0 {
		t.Fatal("no reload happened at a review")
	}
}

// resumesAfterReload plays seed with and without a reload before every
// decision, and returns how many of the reloads were at a review.
func resumesAfterReload(t *testing.T, seed int64) int {
	t.Helper()
	home, away := testSides(seed)
	reviews := 0
	mixed := func(l *LiveState, side string) Answer {
		if l.Pending.Kind == engine.DecisionReview {
			return reviewAnswer(side, true)
		}
		if l.Pending.Kind == engine.DecisionOver && l.Pending.Over%2 == 0 && side == l.Inn.BatSide {
			return Answer{Side: side, Source: "player", Call: &engine.SideCall{Approach: engine.ApproachAttack}}
		}
		return Answer{Side: side, Source: "captain"}
	}
	a := playLive(t, seed, home, away, "away", mixed, false, nil)
	b := playLive(t, seed, home, away, "away", mixed, true, func(l *LiveState) {
		if l.Pending.Kind == engine.DecisionReview {
			reviews++
		}
	})
	// Player of the match breaks a points tie by map order (engine
	// playerOfMatch), so it is left out, as in TestLiveCaptainMatchEqualsSimulate.
	a.result.POTM, b.result.POTM = "", ""
	ga, _ := json.Marshal(a.result)
	gb, _ := json.Marshal(b.result)
	if string(ga) != string(gb) || len(a.homeWin) != len(b.homeWin) {
		t.Fatalf("seed %d: reloading between decisions changed the match", seed)
	}
	return reviews
}

func TestLiveTwoMissedCallsHandOver(t *testing.T) {
	home, away := testSides(7)
	timeouts := 0
	run := playLive(t, 7, home, away, "", func(l *LiveState, side string) Answer {
		if side == "home" {
			timeouts++
			return Answer{Side: side, Source: "timeout"}
		}
		return Answer{Side: side, Source: "captain"}
	}, false, nil)
	if timeouts != 2 || run.live.Handed["home"] != "missed" {
		t.Fatalf("home timed out %d times, handed %q", timeouts, run.live.Handed["home"])
	}
	// A call in between resets the count.
	n := 0
	run = playLive(t, 7, home, away, "", func(l *LiveState, side string) Answer {
		if side == "home" {
			n++
			if n%2 == 0 {
				if l.Pending.Kind == engine.DecisionReview {
					return reviewAnswer(side, false)
				}
				return Answer{Side: side, Source: "player", Call: nil}
			}
			return Answer{Side: side, Source: "timeout"}
		}
		return Answer{Side: side, Source: "captain"}
	}, false, nil)
	if run.live.Handed["home"] != "" {
		t.Fatalf("handed over after alternate misses: %q", run.live.Handed["home"])
	}
}

func TestLiveBotReadsOnlyAutoCalls(t *testing.T) {
	reads := func(answer func(l *LiveState, side string) Answer, finish bool) int {
		n := 0
		for seed := int64(1); seed <= 5; seed++ {
			home, away := testSides(seed)
			run := playLive(t, seed, home, away, "away", func(l *LiveState, side string) Answer {
				if finish {
					l.Hand(side, "finish")
					return Answer{Side: side, Source: "finish"}
				}
				return answer(l, side)
			}, false, nil)
			for _, c := range run.calls {
				if c.BotRead {
					n++
				}
			}
		}
		return n
	}
	explicit := func(l *LiveState, side string) Answer {
		if l.Pending.Kind == engine.DecisionOver {
			if side == l.Inn.BatSide {
				return Answer{Side: side, Source: "player", Call: &engine.SideCall{Approach: engine.ApproachBalanced}}
			}
			return Answer{Side: side, Source: "player", Call: &engine.SideCall{Field: engine.FieldBalanced}}
		}
		if l.Pending.Kind == engine.DecisionReview {
			return reviewAnswer(side, false)
		}
		return Answer{Side: side, Source: "player"}
	}
	if n := reads(explicit, false); n != 0 {
		t.Fatalf("the bot read %d explicit calls", n)
	}
	if n := reads(captainAnswer, false); n == 0 {
		t.Fatal("the bot never read a captain's call")
	}
	empty := func(l *LiveState, side string) Answer {
		if l.Pending.Kind == engine.DecisionOver {
			return Answer{Side: side, Source: "player", Call: &engine.SideCall{}}
		}
		if l.Pending.Kind == engine.DecisionReview {
			return reviewAnswer(side, false)
		}
		return Answer{Side: side, Source: "player"}
	}
	if n := reads(empty, false); n == 0 {
		t.Fatal("the bot never read an empty call, which leaves everything to the captain")
	}
	if n := reads(nil, true); n != 0 {
		t.Fatalf("the bot read %d calls after Finish the match", n)
	}
}

func TestLiveFinish(t *testing.T) {
	finished := 0
	for seed := int64(1); seed <= 30; seed++ {
		home, away := testSides(seed)
		first := true
		playLive(t, seed, home, away, "away", func(l *LiveState, side string) Answer {
			if l.Handed[side] == "" && l.CanFinish() {
				l.Hand(side, "finish")
				finished++
				return Answer{Side: side, Source: "finish"}
			}
			return Answer{Side: side, Source: "captain"}
		}, false, func(l *LiveState) {
			if first && l.CanFinish() {
				t.Fatalf("seed %d: Finish the match offered at the first call", seed)
			}
			first = false
			if l.CanFinish() {
				if p := l.HomeWin[len(l.HomeWin)-1]; p > engine.WinChanceSettledLow && p < engine.WinChanceSettledHigh {
					t.Fatalf("seed %d: Finish offered at win chance %.3f", seed, p)
				}
			}
			if l.Handed["home"] == "finish" {
				t.Fatalf("seed %d: play stopped for a side that finished", seed)
			}
		})
	}
	if finished == 0 {
		t.Fatal("no match in 30 became settled")
	}
}

func TestLiveHomeWinAligned(t *testing.T) {
	for seed := int64(1); seed <= 8; seed++ {
		home, away := testSides(seed)
		run := playLive(t, seed, home, away, "away", captainAnswer, false, nil)
		if len(run.homeWin) != len(run.result.Balls) || len(run.live.HomeWin) != len(run.result.Balls) {
			t.Fatalf("seed %d: %d win chances, %d in state, %d balls", seed, len(run.homeWin), len(run.live.HomeWin), len(run.result.Balls))
		}
		for _, p := range run.homeWin {
			if p < 0 || p > 1 {
				t.Fatalf("seed %d: win chance %v", seed, p)
			}
		}
		last := run.homeWin[len(run.homeWin)-1]
		want := map[string]float64{"home": 1, "away": 0, "tie": 0.5}[run.result.Winner]
		if last != want {
			t.Fatalf("seed %d: winner %s, last win chance %v", seed, run.result.Winner, last)
		}
	}
}

// Handing a side over again keeps the first reason: an idle hand-over
// after Finish the match must not turn the bot's read back on.
func TestLiveHandKeepsFirstReason(t *testing.T) {
	var l LiveState
	l.Hand("home", "finish")
	l.Hand("home", "idle")
	if got := l.Handed["home"]; got != "finish" {
		t.Fatalf("Handed[home] = %q, want %q", got, "finish")
	}
}

// The overs the bot read stay on the saved state, so a reloaded page can
// still mark them at the reveal.
func TestLiveRecordsBotReads(t *testing.T) {
	total := 0
	for seed := int64(1); seed <= 5; seed++ {
		home, away := testSides(seed)
		run := playLive(t, seed, home, away, "away", captainAnswer, true, nil)
		var want []OverRef
		for _, r := range run.reveals {
			if r.BotRead {
				want = append(want, OverRef{Innings: r.Innings, Over: r.Over})
			}
		}
		total += len(want)
		if !slices.Equal(run.live.Reads, want) {
			t.Fatalf("seed %d: saved reads %v, reveals read %v", seed, run.live.Reads, want)
		}
	}
	if total == 0 {
		t.Fatal("the bot never read a captain's call, so nothing was checked")
	}
}
