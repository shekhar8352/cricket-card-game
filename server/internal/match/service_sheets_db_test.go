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
		if f.Step(ctx, 1) { // alone in its batch
			break
		}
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
	if f.Step(ctx, 1) {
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
