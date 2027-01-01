package match

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// sheets is a match's rows in match_sheets as text, one player to a line.
func sheets(t *testing.T, s *Service, matchID uuid.UUID) string {
	t.Helper()
	var out string
	if err := s.Store.Pool.QueryRow(context.Background(),
		`SELECT coalesce(string_agg(x::text, E'\n' ORDER BY user_id), '') FROM match_sheets x WHERE match_id = $1`, matchID).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func sheetRows(t *testing.T, s *Service, matchID uuid.UUID) int {
	t.Helper()
	return count(t, s, `SELECT count(*) FROM match_sheets WHERE match_id = $1`, matchID)
}

// rankedBetween plays a whole ranked match between two new players.
func rankedBetween(t *testing.T, s *Service, ctx context.Context, seed int64) (m store.MatchRow, home, away store.User) {
	t.Helper()
	home, away = newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	id := between(t, s, ctx, home, away, ModeRanked, seed)
	if err := s.AutoPlay(ctx, id); err != nil {
		t.Fatal(err)
	}
	if m = reload(t, s, id); m.Status != StatusComplete {
		t.Fatalf("the match stopped at %s", m.Status)
	}
	return m, home, away
}

// fill runs one whole pass of the background job.
func fill(t *testing.T, f *SheetFiller, ctx context.Context) {
	t.Helper()
	for range 1000 {
		if f.Step(ctx, 20) {
			return
		}
	}
	t.Fatal("the pass never ended")
}

func checkSheet(t *testing.T, s *Service, m store.MatchRow, u store.User, side string, vsBot bool) {
	t.Helper()
	var res engine.MatchResult
	if err := json.Unmarshal(m.Result, &res); err != nil {
		t.Fatal(err)
	}
	var version int
	var bot, first, sameTime bool
	var pitch, outcome string
	var data []byte
	if err := s.Store.Pool.QueryRow(context.Background(), `
		SELECT x.version, x.vs_bot, x.bat_first, x.played_at = m.created_at, x.pitch, x.outcome, x.data
		FROM match_sheets x JOIN matches m ON m.id = x.match_id WHERE x.match_id = $1 AND x.user_id = $2`, m.ID, u.ID).
		Scan(&version, &bot, &first, &sameTime, &pitch, &outcome, &data); err != nil {
		t.Fatalf("%s: %v", side, err)
	}
	want := map[bool]string{true: "W", false: "L"}[res.Winner == side]
	if res.Winner == "tie" {
		want = "T"
	}
	if version != stats.SheetVersion || bot != vsBot || first != (res.Innings[0].BattingSide == side) || !sameTime || pitch != string(res.Pitch) || pitch == "" || outcome != want {
		t.Errorf("%s: version %d, bot %v, first %v, time %v, pitch %q, outcome %s (winner %s)", side, version, bot, first, sameTime, pitch, outcome, res.Winner)
	}
	var sh stats.Sheet
	if err := json.Unmarshal(data, &sh); err != nil {
		t.Fatal(err)
	}
	var got [2]stats.Tally
	for i := range 3 {
		got[0].Add(sh.Bat[i])
		got[1].Add(sh.Bowl[i])
	}
	for _, inn := range res.Innings {
		x := got[1]
		if inn.BattingSide == side {
			x = got[0]
		}
		if x.Runs != inn.Runs || x.Balls != inn.Balls || x.Wickets != inn.Wickets {
			t.Errorf("%s: counted %+v, the innings was %d/%d in %d", side, x, inn.Runs, inn.Wickets, inn.Balls)
		}
	}
	if len(sh.Lines) == 0 {
		t.Errorf("%s: no cricketers", side)
	}
	if got, want := savedMarks(t, s, m.ID, u.ID), marksText(sh.Marks()); got != want {
		t.Errorf("%s: saved the numbers %s, want %s", side, got, want)
	}
}

// savedMarks is the row's plain numbers as text, and marksText what they should be.
func savedMarks(t *testing.T, s *Service, matchID, userID uuid.UUID) string {
	t.Helper()
	var out string
	if err := s.Store.Pool.QueryRow(context.Background(), `
		SELECT concat_ws(' ', runs, balls, wickets, sixes, '/', opp_runs, opp_balls, opp_wickets,
			'/', score_player, score_runs, score_balls, '/', spell_player, spell_wickets, spell_runs)
		FROM match_sheets WHERE match_id = $1 AND user_id = $2`, matchID, userID).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func marksText(m stats.Marks) string {
	out := fmt.Sprintf("%d %d %d %d / %d %d %d /", m.Runs, m.Balls, m.Wickets, m.Sixes, m.OppRuns, m.OppBalls, m.OppWickets)
	if b := m.Score; b != nil {
		out += fmt.Sprintf(" %s %d %d", b.PlayerID, b.Runs, b.Balls)
	}
	out += " /"
	if b := m.Spell; b != nil {
		out += fmt.Sprintf(" %s %d %d", b.PlayerID, b.Wickets, b.Runs)
	}
	return out
}

func TestSheetSavedAtMatchEnd(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtCall(t, s, ctx, u)
	if sheetRows(t, s, m.ID) != 0 {
		t.Error("there is a sheet before the match has ended")
	}
	playOut(t, s, ctx, u, m, nil)
	m = reload(t, s, m.ID)
	if n := sheetRows(t, s, m.ID); n != 1 {
		t.Fatalf("%d sheets against a bot, want 1", n)
	}
	checkSheet(t, s, m, u, "home", true)

	m, home, away := rankedBetween(t, s, ctx, 7)
	if n := sheetRows(t, s, m.ID); n != 2 {
		t.Fatalf("%d sheets between two players, want 2", n)
	}
	checkSheet(t, s, m, home, "home", false)
	checkSheet(t, s, m, away, "away", false)
}

func TestNoSheetForFriendlies(t *testing.T) {
	s, ctx := testService(t)
	h, a := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	for _, mode := range []string{ModeFriendly, ModeTournament} {
		id := between(t, s, ctx, h, a, mode, 3)
		if err := s.AutoPlay(ctx, id); err != nil {
			t.Fatal(err)
		}
		if st := reload(t, s, id).Status; st != StatusComplete {
			t.Fatalf("the %s match stopped at %s", mode, st)
		}
		fill(t, s.NewSheetFiller(), ctx)
		if n := sheetRows(t, s, id); n != 0 {
			t.Errorf("%s: %d sheets, want none", mode, n)
		}
	}
}

// callSome plays a match to its end. mine says which over calls (from 0, side by
// side) a player makes; every other decision is left to their captain. It returns
// who made each.
func callSome(t *testing.T, s *Service, ctx context.Context, id uuid.UUID, players map[string]store.User, mine func(side string, n int) bool) map[string][]bool {
	t.Helper()
	own := map[string][]bool{}
	for range 400 {
		m := reload(t, s, id)
		if m.Status == StatusComplete {
			return own
		}
		for side, u := range players {
			var err error
			switch m.Status {
			case StatusAwaitingCall:
				live, lerr := liveOf(m)
				if lerr != nil {
					t.Fatal(lerr)
				}
				p := live.Pending
				if !slices.Contains(p.Sides, side) {
					continue
				}
				req := CallReq{Seq: p.Seq, Captain: true}
				if p.Kind == engine.DecisionOver {
					yes := mine(side, len(own[side]))
					own[side] = append(own[side], yes)
					if yes && live.Inn.BatSide == side {
						req = CallReq{Seq: p.Seq, Approach: "attack"}
					} else if yes {
						req = CallReq{Seq: p.Seq, Field: "balanced"}
					}
				}
				err = s.SubmitCall(ctx, u, id, req)
			case StatusBreak:
				fi, ferr := breakState(m)
				if ferr != nil {
					t.Fatal(ferr)
				}
				req := BreakReq{Call: "squeeze"}
				if fi.RoleOf(side) == "chase" {
					req.Call = "all_out"
				}
				err = s.SubmitBreak(ctx, u, id, req)
			case StatusSuperOver:
				err = s.SubmitSuperOver(ctx, u, id, engine.SuperOverPicks{})
			default:
				t.Fatalf("the match is %s", m.Status)
			}
			if err != nil {
				t.Fatalf("%s at %s: %v", side, m.Status, err)
			}
		}
	}
	t.Fatal("the match never ended")
	return nil
}

// planned locks a line-up with a plan for each first innings.
func planned(t *testing.T, s *Service, ctx context.Context, u store.User, id uuid.UUID) {
	t.Helper()
	req, err := s.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	req.BatPlan, req.BowlPlan = "steady", "hunt"
	if err := s.LockLineup(ctx, u, id, req); err != nil {
		t.Fatal(err)
	}
}

// checkTactics compares a player's saved tactics with the match and with who
// made each call.
func checkTactics(t *testing.T, s *Service, id uuid.UUID, u store.User, side string, own []bool) {
	t.Helper()
	ctx := context.Background()
	m := reload(t, s, id)
	var res storedResult
	if err := json.Unmarshal(m.Result, &res); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Store.Sheets(ctx, u.ID, store.SheetFilter{}, stats.SheetVersion)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%s: %d sheets, %v", side, len(rows), err)
	}
	var sh stats.Sheet
	if err := json.Unmarshal(rows[0].Data, &sh); err != nil {
		t.Fatal(err)
	}
	if sh.Tactics == nil {
		t.Fatalf("%s: no tactics saved", side)
	}
	var got []bool
	reads := 0
	for _, c := range sh.Tactics.Calls {
		got = append(got, c.Own)
		if c.Read {
			reads++
		}
		if c.Own && c.Mine != map[bool]string{true: "attack", false: "balanced"}[c.Bat] {
			t.Errorf("%s: the player's call was saved as %q", side, c.Mine)
		}
	}
	if !slices.Contains(own, true) || !slices.Contains(own, false) || !slices.Equal(got, own) {
		t.Errorf("%s: own calls %v, want %v", side, got, own)
	}
	if reads != res.Extras.Reads[side] {
		t.Errorf("%s: %d good reads, the result page says %d", side, reads, res.Extras.Reads[side])
	}
	bat, bowl := "all_out", "hunt" // batting second
	if res.Innings[0].BattingSide == side {
		bat, bowl = "steady", "squeeze"
	}
	if sh.Tactics.BatPlan != bat || sh.Tactics.BowlPlan != bowl {
		t.Errorf("%s: plans %s and %s, want %s and %s", side, sh.Tactics.BatPlan, sh.Tactics.BowlPlan, bat, bowl)
	}
	row, cards := sideOf(t, s, ctx, id, u.ID.String())
	if c := engine.CardByID(cards, row.CaptainID.String()); c == nil || sh.Tactics.Captain != c.PlayerID || sh.Tactics.CaptainRating != engine.PlayerRatings(res.MatchResult)[c.ID] {
		t.Errorf("%s: captain %s rated %v", side, sh.Tactics.Captain, sh.Tactics.CaptainRating)
	}
}

func TestSheetHasTactics(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	bot, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	planned(t, s, ctx, u, bot.ID)
	own := callSome(t, s, ctx, bot.ID, map[string]store.User{"home": u}, func(_ string, n int) bool { return n%3 != 1 })
	checkTactics(t, s, bot.ID, u, "home", own["home"])

	home, away := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	id := between(t, s, ctx, home, away, ModeRanked, 41)
	planned(t, s, ctx, home, id)
	planned(t, s, ctx, away, id)
	own = callSome(t, s, ctx, id, map[string]store.User{"home": home, "away": away}, func(side string, n int) bool {
		return (side == "home") == (n < 4) // each its own overs
	})
	checkTactics(t, s, id, home, "home", own["home"])
	checkTactics(t, s, id, away, "away", own["away"])
}

// A player locks a call and presses Finish while the other still thinks: the
// captain's call is played, so it isn't the player's.
func TestSheetLockedThenFinished(t *testing.T) {
	s, ctx := testService(t)
	home, away := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	id := between(t, s, ctx, home, away, ModeRanked, 43)
	planned(t, s, ctx, home, id)
	planned(t, s, ctx, away, id)

	live, err := liveOf(reload(t, s, id))
	if err != nil {
		t.Fatal(err)
	}
	bat, bowl := live.lineups()
	req, want := CallReq{Seq: live.Pending.Seq}, ""
	if live.Inn.BatSide == "home" {
		want = string(live.Inn.AutoCall(bat, bowl, "bat").Approach)
		req.Approach = map[bool]string{true: "defend", false: "attack"}[want == "attack"]
	} else {
		want = string(live.Inn.AutoCall(bat, bowl, "bowl").Field)
		req.Field = map[bool]string{true: "defend", false: "attack"}[want == "attack"]
	}
	if err := s.SubmitCall(ctx, home, id, req); err != nil {
		t.Fatal(err)
	}
	if err := s.handSide(ctx, id, "home", "finish"); err != nil {
		t.Fatal(err)
	}
	if count(t, s, `SELECT count(*) FROM match_calls WHERE match_id = $1 AND side = 'home' AND seq = $2 AND payload->>'source' = 'player'`, id, req.Seq) != 1 {
		t.Fatal("the locked call isn't in the record")
	}
	if err := s.SubmitCall(ctx, away, id, CallReq{Seq: req.Seq, Captain: true}); err != nil {
		t.Fatal(err)
	}
	callSome(t, s, ctx, id, map[string]store.User{"away": away}, func(string, int) bool { return false })

	rows, err := s.Store.Sheets(ctx, home.ID, store.SheetFilter{}, stats.SheetVersion)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%d sheets, %v", len(rows), err)
	}
	var sh stats.Sheet
	if err := json.Unmarshal(rows[0].Data, &sh); err != nil {
		t.Fatal(err)
	}
	if c := sh.Tactics.Calls[0]; c.Own || c.Mine != want {
		t.Errorf("sent %s%s, the captain played %s: saved as %+v", req.Approach, req.Field, want, c)
	}
}

func TestFillSheets(t *testing.T) {
	s, ctx := testService(t)
	m, _, away := rankedBetween(t, s, ctx, 11)
	u := newPlayer(t, s, ctx)
	b, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	planned(t, s, ctx, u, b.ID)
	callSome(t, s, ctx, b.ID, map[string]store.User{"home": u}, func(_ string, n int) bool { return n%2 == 0 })
	pvp, bot := sheets(t, s, m.ID), sheets(t, s, b.ID)
	if count(t, s, `SELECT count(*) FROM match_sheets WHERE match_id = ANY($1) AND data->'t'->'calls' IS NOT NULL`, []uuid.UUID{m.ID, b.ID}) != 3 {
		t.Fatal("no tactics to compare")
	}

	dbExec(t, s, `DELETE FROM match_sheets WHERE match_id = ANY($1)`, []uuid.UUID{m.ID, b.ID})
	f := s.NewSheetFiller()
	fill(t, f, ctx)
	if sheets(t, s, m.ID) != pvp || sheets(t, s, b.ID) != bot {
		t.Error("filled in differently from the match end")
	}
	fill(t, f, ctx)
	if sheets(t, s, m.ID) != pvp || sheets(t, s, b.ID) != bot {
		t.Error("a second pass changed something")
	}

	// Only the visitor's is missing.
	dbExec(t, s, `DELETE FROM match_sheets WHERE match_id = $1 AND user_id = $2`, m.ID, away.ID)
	fill(t, f, ctx)
	if sheets(t, s, m.ID) != pvp {
		t.Error("the visitor's sheet wasn't filled in")
	}
}

func TestFillCountsOldVersionAgain(t *testing.T) {
	s, ctx := testService(t)
	m, _, _ := rankedBetween(t, s, ctx, 13)
	want := sheets(t, s, m.ID)
	dbExec(t, s, `UPDATE match_sheets SET version = 1, data = data - 't' WHERE match_id = $1`, m.ID)
	fill(t, s.NewSheetFiller(), ctx)
	if sheets(t, s, m.ID) != want {
		t.Error("a sheet of an older version wasn't counted again")
	}
}

const noMarks = `UPDATE match_sheets SET runs = NULL, balls = NULL, wickets = NULL, sixes = NULL, opp_runs = NULL, opp_balls = NULL, opp_wickets = NULL,
	score_player = NULL, score_runs = NULL, score_balls = NULL, spell_player = NULL, spell_wickets = NULL, spell_runs = NULL WHERE match_id = $1 AND user_id = ANY($2)`

// Sheets saved before the plain numbers existed get them, and keep the rest.
func TestFillAddsNumbers(t *testing.T) {
	s, ctx := testService(t)
	m, home, away := rankedBetween(t, s, ctx, 41)
	want := sheets(t, s, m.ID)
	due := func() bool {
		keys, err := s.Store.MatchesWithoutSheet(ctx, store.MatchKey{}, 100000)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(keys, func(k store.MatchKey) bool { return k.ID == m.ID })
	}
	for name, who := range map[string][]uuid.UUID{"both": {home.ID, away.ID}, "the home side": {home.ID}, "the visitor": {away.ID}} {
		dbExec(t, s, noMarks, m.ID, who)
		if sheets(t, s, m.ID) == want || !due() {
			t.Fatalf("%s: the numbers should be missing, and the match due", name)
		}
		fill(t, s.NewSheetFiller(), ctx)
		if got := sheets(t, s, m.ID); got != want {
			t.Errorf("%s: filled in as\n%s\nwant\n%s", name, got, want)
		}
		if due() {
			t.Errorf("%s: the match would be counted again and again", name)
		}
	}
}

// One match that can't be counted doesn't hold up the older ones, and is only
// tried once by a job.
func TestFillSkipsBadMatch(t *testing.T) {
	s, ctx := testService(t)
	old, _, _ := rankedBetween(t, s, ctx, 17)
	bad, _, _ := rankedBetween(t, s, ctx, 19)
	want := sheets(t, s, old.ID)
	dbExec(t, s, `DELETE FROM match_sheets WHERE match_id = ANY($1)`, []uuid.UUID{old.ID, bad.ID})
	dbExec(t, s, `UPDATE matches SET result = result || '{"balls": []}' WHERE id = $1`, bad.ID)
	f := s.NewSheetFiller()
	for range 1000 {
		if s.SheetsFilled() {
			t.Fatal("filled before the first pass is over")
		}
		if f.Step(ctx, 1) { // alone in its batch
			break
		}
	}
	if !s.SheetsFilled() {
		t.Error("the first pass is over, whatever can't be counted")
	}
	if sheets(t, s, old.ID) != want {
		t.Error("the older match wasn't filled in")
	}
	if sheetRows(t, s, bad.ID) != 0 || !f.bad[bad.ID] {
		t.Error("the bad match should have no sheet and be remembered")
	}
}

// The database going away in the middle of a pass doesn't end it: the job waits
// a little and goes on from the same place.
func TestFillGoesOnAfterFailedLookup(t *testing.T) {
	s, ctx := testService(t)
	old, _, _ := rankedBetween(t, s, ctx, 29)
	newer, _, _ := rankedBetween(t, s, ctx, 31)
	want := sheets(t, s, old.ID)
	dbExec(t, s, `DELETE FROM match_sheets WHERE match_id = ANY($1)`, []uuid.UUID{old.ID, newer.ID})
	f := s.NewSheetFiller()
	if f.Step(ctx, 1) || sheetRows(t, s, newer.ID) != 2 {
		t.Fatal("the first step should save the newest match only")
	}

	gone, err := pgxpool.NewWithConfig(ctx, s.Store.Pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	gone.Close()
	f.s = &Service{Store: &store.Store{Pool: gone}}
	if f.Step(ctx, 1) || f.s.SheetsFilled() {
		t.Error("a failed lookup ended the pass")
	}
	f.s = s
	if f.Step(ctx, 1); sheetRows(t, s, old.ID) != 0 {
		t.Error("it tried again at once")
	}
	f.retry = time.Time{} // the wait is over
	fill(t, f, ctx)
	if sheets(t, s, old.ID) != want {
		t.Error("the older match wasn't filled in")
	}
}

// Of a player's finished ranked matches, at home or away, how many are counted.
func TestSheetCount(t *testing.T) {
	s, ctx := testService(t)
	m, home, away := rankedBetween(t, s, ctx, 37)
	friendly := between(t, s, ctx, home, away, ModeFriendly, 3)
	if err := s.AutoPlay(ctx, friendly); err != nil {
		t.Fatal(err)
	}
	check := func(when string, u store.User, counted, played int) {
		t.Helper()
		c, p, err := s.Store.SheetCount(ctx, u.ID, stats.SheetVersion)
		if err != nil || c != counted || p != played {
			t.Errorf("%s: %d of %d counted (%v), want %d of %d", when, c, p, err, counted, played)
		}
	}
	check("home", home, 1, 1)
	check("away", away, 1, 1)
	dbExec(t, s, `DELETE FROM match_sheets WHERE match_id = $1 AND user_id = $2`, m.ID, away.ID)
	check("home, the visitor's missing", home, 1, 1)
	check("away, not counted yet", away, 0, 1)
}

func TestFillAndFinishTogether(t *testing.T) {
	s, ctx := testService(t)
	m, _, _ := rankedBetween(t, s, ctx, 23)
	want := sheets(t, s, m.ID)
	dbExec(t, s, `DELETE FROM match_sheets WHERE match_id = $1`, m.ID)
	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = s.fillSheet(ctx, m.ID)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if sheets(t, s, m.ID) != want {
		t.Error("saved at the same time, the match has other sheets")
	}
}

// A sheet that can't be saved never costs a player their result or rewards.
func TestMatchEndsWithoutItsSheet(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	fn := "fail_sheet_" + strings.ReplaceAll(u.ID.String(), "-", "")
	dbExec(t, s, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger AS $$
BEGIN
  IF NEW.user_id = '%s' THEN RAISE EXCEPTION 'injected failure'; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql`, fn, u.ID))
	dbExec(t, s, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON match_sheets FOR EACH ROW EXECUTE FUNCTION %s()`, fn, fn))
	mend := func() {
		dbExec(t, s, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON match_sheets`, fn))
		dbExec(t, s, fmt.Sprintf(`DROP FUNCTION IF EXISTS %s()`, fn))
	}
	t.Cleanup(mend)

	for range 12 {
		m := freshBot(t, s, ctx, u)
		req, err := s.DefaultLineup(ctx, u, engine.PitchBalanced)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.LockLineup(ctx, u, m.ID, req); err != nil {
			t.Fatal(err)
		}
		before := trophiesOf(t, s, u.ID)
		playOut(t, s, ctx, u, reload(t, s, m.ID), nil)
		m = reload(t, s, m.ID)
		if sheetRows(t, s, m.ID) != 0 {
			t.Fatal("the failure wasn't injected")
		}
		if m.WinnerUserID == nil || *m.WinnerUserID != u.ID {
			continue // rewards come with a win
		}
		if trophiesOf(t, s, u.ID) <= before {
			t.Error("the win paid no trophies")
		}
		r, err := s.Store.RewardsForMatch(ctx, u.ID, m.ID)
		if err != nil || len(r.CardIDs) == 0 || r.TrainingXP == 0 {
			t.Errorf("the win paid %+v, %v", r, err)
		}
		mend()
		fill(t, s.NewSheetFiller(), ctx)
		if sheetRows(t, s, m.ID) != 1 {
			t.Error("the job didn't make up for the missing sheet")
		}
		return
	}
	t.Fatal("no win in 12 matches")
}

func TestSheetsMigrationTwice(t *testing.T) {
	s, ctx := testService(t)
	m, home, _ := rankedBetween(t, s, ctx, 29)
	before := sheets(t, s, m.ID)
	if err := s.Store.Migrate(ctx, filepath.Join("..", "..", "migrations", "018_match_sheets.sql")); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.Migrate(ctx, filepath.Join("..", "..", "migrations", "019_sheet_marks.sql")); err != nil {
		t.Fatal(err)
	}
	if before == "" || sheets(t, s, m.ID) != before {
		t.Error("running the migration again changed something")
	}
	if _, err := s.Store.Pool.Exec(ctx, `UPDATE match_sheets SET outcome = 'X' WHERE user_id = $1`, home.ID); err == nil {
		t.Error("an unknown outcome was accepted")
	}
}

func TestSheetsFilter(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(played time.Time, bot, first bool, pitch string) uuid.UUID {
		m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, IsBot: true, Status: StatusComplete, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		dbExec(t, s, `UPDATE matches SET result = '{}' WHERE id = $1`, m.ID)
		if err := s.Store.SaveSheet(ctx, store.SheetRow{UserID: u.ID, MatchID: m.ID, PlayedAt: played, VsBot: bot, BatFirst: first, Pitch: pitch, Outcome: "W", Data: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	late := add(at.Add(time.Hour), true, false, "flat")
	on := add(at, false, true, "green")
	before := add(at.Add(-time.Second), true, true, "green")
	old := add(at, true, true, "green")
	dbExec(t, s, `UPDATE match_sheets SET version = 0 WHERE match_id = $1`, old)

	yes, no := true, false
	for name, x := range map[string]struct {
		f    store.SheetFilter
		want []uuid.UUID
	}{
		"all, oldest first": {store.SheetFilter{}, []uuid.UUID{before, on, late}},
		"from":              {store.SheetFilter{From: at}, []uuid.UUID{on, late}},
		"to":                {store.SheetFilter{To: at}, []uuid.UUID{before}},
		"between":           {store.SheetFilter{From: at, To: at.Add(time.Hour)}, []uuid.UUID{on}},
		"bots":              {store.SheetFilter{VsBot: &yes}, []uuid.UUID{before, late}},
		"players":           {store.SheetFilter{VsBot: &no}, []uuid.UUID{on}},
		"batting first":     {store.SheetFilter{BatFirst: &yes}, []uuid.UUID{before, on}},
		"batting second":    {store.SheetFilter{BatFirst: &no}, []uuid.UUID{late}},
		"pitch":             {store.SheetFilter{Pitch: "green"}, []uuid.UUID{before, on}},
		"together":          {store.SheetFilter{To: at.Add(time.Hour), VsBot: &yes, BatFirst: &yes, Pitch: "green"}, []uuid.UUID{before}},
		"nothing fits":      {store.SheetFilter{VsBot: &no, Pitch: "flat"}, nil},
	} {
		rows, err := s.Store.Sheets(ctx, u.ID, x.f, stats.SheetReadable)
		if err != nil {
			t.Fatal(err)
		}
		var got []uuid.UUID
		for _, r := range rows {
			got = append(got, r.MatchID)
		}
		if !slices.Equal(got, x.want) {
			t.Errorf("%s: %v, want %v", name, got, x.want)
		}
	}
	if counted, played, err := s.Store.SheetCount(ctx, u.ID, stats.SheetReadable); err != nil || counted != 3 || played != 4 {
		t.Errorf("%d of %d counted, %v, want 3 of 4", counted, played, err)
	}
}

func TestStandings(t *testing.T) {
	s, ctx := testService(t)
	a, b, idle := newPlayer(t, s, ctx), newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	day := func(n int) time.Time { return time.Date(2027, 1, n, 0, 0, 0, 0, time.UTC) }
	add := func(u store.User, at time.Time, bot, first bool, outcome string, m stats.Marks) uuid.UUID {
		row, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, IsBot: true, Status: StatusComplete, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		dbExec(t, s, `UPDATE matches SET result = '{}' WHERE id = $1`, row.ID)
		if err := s.Store.SaveSheet(ctx, store.SheetRow{UserID: u.ID, MatchID: row.ID, PlayedAt: at, VsBot: bot, BatFirst: first, Outcome: outcome, Data: []byte(`{}`), Marks: m}); err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	best := func(id string, runs, balls, wickets int) *stats.Best {
		return &stats.Best{PlayerID: id, Runs: runs, Balls: balls, Wickets: wickets}
	}
	marks := func(runs, balls, wickets, sixes, oppRuns, oppBalls, oppWickets int, score, spell *stats.Best) stats.Marks {
		return stats.Marks{Runs: runs, Balls: balls, Wickets: wickets, Sixes: sixes, OppRuns: oppRuns, OppBalls: oppBalls, OppWickets: oppWickets, Score: score, Spell: spell}
	}
	// Against bots, batting first: won by 20, won by 20 again, level and won in a Super Over.
	add(a, day(1), true, true, "W", marks(60, 30, 2, 3, 40, 30, 5, best("x", 30, 15, 0), best("p", 9, 6, 2)))
	add(a, day(2), true, true, "W", marks(60, 30, 1, 1, 40, 30, 3, best("y", 30, 12, 0), best("q", 7, 6, 2)))
	add(a, day(3), true, true, "W", marks(50, 30, 0, 0, 50, 30, 0, best("z", 30, 12, 0), nil))
	// Against players: won chasing, lost batting first, all out for nothing.
	add(a, day(4), false, false, "W", marks(61, 20, 4, 5, 20, 30, 1, best("x", 31, 9, 0), best("p", 2, 6, 1)))
	add(a, day(5), false, true, "L", marks(0, 8, 7, 0, 1, 1, 0, nil, nil))
	add(b, day(3), true, false, "L", marks(0, 8, 7, 0, 1, 1, 0, nil, nil))
	// Left out: no numbers yet, and counted by rules too old to read.
	empty := add(b, day(3), true, true, "W", marks(99, 30, 0, 9, 1, 30, 9, best("x", 99, 9, 0), best("p", 0, 6, 9)))
	dbExec(t, s, noMarks, empty, []uuid.UUID{b.ID})
	dbExec(t, s, `UPDATE match_sheets SET version = 0 WHERE match_id = $1`, add(b, day(3), true, true, "W", marks(99, 30, 0, 9, 1, 30, 9, nil, nil)))

	feat := func(b stats.Best, n int) *stats.Feat { return &stats.Feat{Best: b, At: day(n)} }
	win := func(by, n int) *stats.Feat { return &stats.Feat{By: by, At: day(n)} }
	nothing := stats.Standing{UserID: b.ID, Username: b.Username, Matches: 1, Balls: 8, OppRuns: 1, OppBalls: 1}
	yes, no := true, false
	for name, x := range map[string]struct {
		f    store.SheetFilter
		want []stats.Standing
	}{
		"all": {store.SheetFilter{}, []stats.Standing{{UserID: a.ID, Username: a.Username, Matches: 5,
			Runs: 231, Balls: 118, Sixes: 9, OppRuns: 151, OppBalls: 121, OppWickets: 9,
			Total: feat(stats.Best{Runs: 61, Wickets: 4}, 4), Score: feat(stats.Best{PlayerID: "x", Runs: 31, Balls: 9}, 4),
			Spell: feat(stats.Best{PlayerID: "q", Runs: 7, Wickets: 2}, 2), Win: win(20, 1)}, nothing}},
		"bots": {store.SheetFilter{VsBot: &yes}, []stats.Standing{{UserID: a.ID, Username: a.Username, Matches: 3,
			Runs: 170, Balls: 90, Sixes: 4, OppRuns: 130, OppBalls: 90, OppWickets: 8,
			Total: feat(stats.Best{Runs: 60, Wickets: 1}, 2), Score: feat(stats.Best{PlayerID: "y", Runs: 30, Balls: 12}, 2),
			Spell: feat(stats.Best{PlayerID: "q", Runs: 7, Wickets: 2}, 2), Win: win(20, 1)}, nothing}},
		"players": {store.SheetFilter{VsBot: &no}, []stats.Standing{{UserID: a.ID, Username: a.Username, Matches: 2,
			Runs: 61, Balls: 28, Sixes: 5, OppRuns: 21, OppBalls: 31, OppWickets: 1,
			Total: feat(stats.Best{Runs: 61, Wickets: 4}, 4), Score: feat(stats.Best{PlayerID: "x", Runs: 31, Balls: 9}, 4),
			Spell: feat(stats.Best{PlayerID: "p", Runs: 2, Wickets: 1}, 4)}}},
		"from the 2nd up to the 3rd": {store.SheetFilter{From: day(2), To: day(3)}, []stats.Standing{{UserID: a.ID, Username: a.Username, Matches: 1,
			Runs: 60, Balls: 30, Sixes: 1, OppRuns: 40, OppBalls: 30, OppWickets: 3,
			Total: feat(stats.Best{Runs: 60, Wickets: 1}, 2), Score: feat(stats.Best{PlayerID: "y", Runs: 30, Balls: 12}, 2),
			Spell: feat(stats.Best{PlayerID: "q", Runs: 7, Wickets: 2}, 2), Win: win(20, 2)}}},
		"nothing fits": {store.SheetFilter{From: day(6)}, nil},
	} {
		all, err := s.Store.Standings(ctx, x.f)
		if err != nil {
			t.Fatal(err)
		}
		got := map[uuid.UUID]string{}
		for _, st := range all { // other tests' players are there too
			if st.UserID == a.ID || st.UserID == b.ID || st.UserID == idle.ID {
				for _, f := range []*stats.Feat{st.Total, st.Score, st.Spell, st.Win} {
					if f != nil {
						f.At = f.At.UTC()
					}
				}
				got[st.UserID] = string(mustJSON(st))
			}
		}
		if len(got) != len(x.want) {
			t.Errorf("%s: %d players, want %d", name, len(got), len(x.want))
		}
		for _, w := range x.want {
			if want := string(mustJSON(w)); got[w.UserID] != want {
				t.Errorf("%s:\n got %s\nwant %s", name, got[w.UserID], want)
			}
		}
	}
}

// Everyone's finished ranked matches, and how many have all their numbers.
func TestSheetsCounted(t *testing.T) {
	s, ctx := testService(t)
	m, _, away := rankedBetween(t, s, ctx, 43)
	rankedBetween(t, s, ctx, 47)
	dbExec(t, s, noMarks, m.ID, []uuid.UUID{away.ID})
	// The long way round, one match at a time.
	byHand := func() (out [2]int) {
		rows, err := s.Store.Pool.Query(ctx, `SELECT m.is_bot OR m.away_user_id IS NULL,
				(SELECT count(*) FROM match_sheets x WHERE x.match_id = m.id AND x.version = $1 AND x.runs IS NOT NULL)
			FROM matches m WHERE m.status = 'COMPLETE' AND m.mode = 'ranked' AND m.result IS NOT NULL`, stats.SheetVersion)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var alone bool
			var n int
			if err := rows.Scan(&alone, &n); err != nil {
				t.Fatal(err)
			}
			out[1]++
			if n == 2 || alone && n == 1 {
				out[0]++
			}
		}
		return out
	}
	for range 50 { // another package's tests may be adding matches
		want := byHand()
		counted, played, err := s.Store.SheetsCounted(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if byHand() != want {
			continue
		}
		if counted != want[0] || played != want[1] || counted == 0 || counted == played {
			t.Errorf("%d of %d counted, want %d of %d", counted, played, want[0], want[1])
		}
		return
	}
	t.Fatal("the matches never stood still")
}
