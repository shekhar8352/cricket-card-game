package match

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// skipper is a team with only its captain filled in, and a Legend.
func skipper(playerID string) engine.Lineup {
	return engine.Lineup{CaptainID: "c", Cards: []engine.Card{{ID: "c", PlayerID: playerID, Role: engine.RoleBAT, Rarity: engine.RarityLegend}}}
}

// settled ends a match by one run, home batting first. The winners are led by
// this captain and made five good reads; the losers have no Legend. It moves no
// goals but those for winning, batting first or second, captains and reads.
func settled(t *testing.T, s *Service, ctx context.Context, m store.MatchRow, winner, captain string) ResultExtras {
	t.Helper()
	res := engine.MatchResult{Winner: winner, Pitch: engine.PitchBalanced, Innings: [2]engine.InningsResult{
		{BattingSide: "home", BowlingSide: "away", Runs: 45, Wickets: 3, Balls: 30},
		{BattingSide: "away", BowlingSide: "home", Runs: 44, Wickets: 3, Balls: 30}}}
	switch winner {
	case "away":
		res.Innings[1].Runs = 46
	case "tie":
		res.Innings[1].Runs = 45
	}
	home, away := skipper(captain), engine.Lineup{Cards: []engine.Card{{ID: "l", PlayerID: "the-loser", Role: engine.RoleBAT, Rarity: engine.RarityGold}}}
	mine := 0 // the innings the winners bat in
	if winner == "away" {
		home, away, mine = away, home, 1
	}
	for i := range 5 {
		res.Innings[mine].Calls = append(res.Innings[mine].Calls, engine.OverCall{BatRead: i < 3})
		res.Innings[1-mine].Calls = append(res.Innings[1-mine].Calls, engine.OverCall{FieldRead: i < 2})
	}
	if err := s.finishMatch(ctx, m, res, home, away); err != nil {
		t.Fatal(err)
	}
	m = reload(t, s, m.ID)
	var r storedResult
	if err := json.Unmarshal(m.Result, &r); err != nil {
		t.Fatal(err)
	}
	if m.Status != StatusComplete {
		t.Fatalf("the match is %s", m.Status)
	}
	return r.Extras
}

func goalRows(t *testing.T, s *Service, u store.User) int {
	t.Helper()
	return count(t, s, `SELECT count(*) FROM season_goals WHERE user_id = $1`, u.ID)
}

func wantSteps(t *testing.T, what string, ex ResultExtras, side string, want ...GoalStep) {
	t.Helper()
	if got := ex.Goals[side]; !slices.Equal(got, want) {
		t.Errorf("%s: the result lists %+v, want %+v", what, got, want)
	}
	for other := range ex.Goals {
		if other != side {
			t.Errorf("%s: %s has goals too: %+v", what, other, ex.Goals[other])
		}
	}
}

func TestMatchMovesGoals(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := started(t, s, ctx, 1000)
	ex := settled(t, s, ctx, freshBot(t, s, ctx, u), "home", "virat-kohli")
	if ex.Placement["home"] != 1 {
		t.Errorf("placement %v, want the first: placement matches count", ex.Placement)
	}
	// A new captain is a goal for week 2, which hasn't opened.
	wantSteps(t, "first win", ex, "home", GoalStep{"win", "Win", 1, 10}, GoalStep{"first", "Win after batting first", 1, 3})
	want := map[int]map[string]int{1: {"win": 1, "first": 1}}
	if got := must(s.Store.GoalProgress(ctx, u.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("saved %v, want %v", got, want)
	}
	for _, w := range []string{"away", "tie"} {
		wantSteps(t, w, settled(t, s, ctx, freshBot(t, s, ctx, u), w, "virat-kohli"), "home")
	}
	other := newPlayer(t, s, ctx)
	for _, mode := range []string{ModeFriendly, ModeTournament} {
		m := reload(t, s, between(t, s, ctx, u, other, mode, 3))
		wantSteps(t, mode, settled(t, s, ctx, m, "home", "ms-dhoni"), "home")
	}
	if got := must(s.Store.GoalProgress(ctx, u.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("after matches that don't count: %v, want %v", got, want)
	}
	wantSteps(t, "second win", settled(t, s, ctx, freshBot(t, s, ctx, u), "home", "virat-kohli"), "home",
		GoalStep{"win", "Win", 2, 10}, GoalStep{"first", "Win after batting first", 2, 3})
}

func TestGoalsBothPlayers(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 3)
	h, a := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	ex := settled(t, s, ctx, reload(t, s, between(t, s, ctx, h, a, ModeRanked, 5)), "away", "virat-kohli")
	wantSteps(t, "the visitor's win", ex, "away", GoalStep{"win", "Win", 1, 10}, GoalStep{"chase", "Win after batting second", 1, 3},
		GoalStep{"captains", "Win with different captains", 1, 4}, GoalStep{"reads", "Win with 5 or more good reads", 1, 4})
	if goalRows(t, s, h) != 0 || goalRows(t, s, a) != 4 {
		t.Errorf("the loser has %d rows and the winner %d, want 0 and 4", goalRows(t, s, h), goalRows(t, s, a))
	}
	if n := count(t, s, `SELECT count(*) FROM season_goals WHERE user_id = $1 AND goal = 'captains' AND key = 'virat-kohli'`, a.ID); n != 1 {
		t.Error("the captain on record isn't the winner's")
	}
}

// From week 2 a new captain counts, each of them once.
func TestCaptainGoal(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 2)
	u := newPlayer(t, s, ctx)
	for i, x := range []struct {
		captain string
		now     int // 0 if the goal doesn't move
	}{{"virat-kohli", 1}, {"virat-kohli", 0}, {"ms-dhoni", 2}, {"virat-kohli", 0}, {"pat-cummins", 3}, {"joe-root", 4}, {"steve-smith", 0}} {
		ex := settled(t, s, ctx, freshBot(t, s, ctx, u), "home", x.captain)
		got := 0
		for _, g := range ex.Goals["home"] {
			if g.ID == "captains" {
				got = g.Now
			}
		}
		if got != x.now {
			t.Errorf("win %d with %s: the goal is at %d, want %d", i+1, x.captain, got, x.now)
		}
	}
}

// A match counts for the season and week it was made in.
func TestGoalsAcrossSeasons(t *testing.T) {
	s, ctx := testService(t)
	first, second := during(s, 1, 1), during(s, 2, 1)
	u := newPlayer(t, s, ctx)
	start2 := seasonNow(second).Start
	for _, x := range []struct {
		name string
		made time.Time
		want map[int]map[string]int
	}{
		{"before Season 1", start2.Add(-season.Length - time.Hour), map[int]map[string]int{}},
		{"in Season 1's last hour", start2.Add(-time.Hour), map[int]map[string]int{1: {"win": 1, "first": 1, "captains": 1, "reads": 1}}},
		{"in Season 2", start2.Add(time.Minute), map[int]map[string]int{1: {"win": 1, "first": 1, "captains": 1, "reads": 1}, 2: {"win": 1, "first": 1}}},
	} {
		m := freshBot(t, first, ctx, u)
		dbExec(t, s, `UPDATE matches SET created_at = $2 WHERE id = $1`, m.ID, x.made)
		settled(t, second, ctx, reload(t, s, m.ID), "home", "virat-kohli")
		if got := must(s.Store.GoalProgress(ctx, u.ID)); !reflect.DeepEqual(got, x.want) {
			t.Errorf("made %s: %v, want %v", x.name, got, x.want)
		}
	}
}

// A match can be settled again after a fault.
func TestGoalsSettledTwice(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 6)
	u := newPlayer(t, s, ctx)
	m := freshBot(t, s, ctx, u)
	first := settled(t, s, ctx, m, "home", "virat-kohli")
	saved := must(s.Store.GoalProgress(ctx, u.ID))
	again := settled(t, s, ctx, m, "home", "virat-kohli")
	if got := must(s.Store.GoalProgress(ctx, u.ID)); len(first.Goals["home"]) == 0 || !reflect.DeepEqual(got, saved) {
		t.Errorf("settled again: %v, want %v", got, saved)
	}
	wantSteps(t, "settled again", again, "home")
}

func TestFinishedGoalStops(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := newPlayer(t, s, ctx)
	for i := 1; i <= 4; i++ {
		ex := settled(t, s, ctx, freshBot(t, s, ctx, u), "home", "virat-kohli")
		want := []GoalStep{{"win", "Win", i, 10}, {"first", "Win after batting first", i, 3}}
		if i == 4 {
			want = want[:1]
		}
		wantSteps(t, fmt.Sprint("win ", i), ex, "home", want...)
	}
	// Two results at once can both add to a goal's last place. It never shows more.
	dbExec(t, s, `INSERT INTO season_goals (user_id, season, goal, key) VALUES ($1, 1, 'first', 'extra')`, u.ID)
	if g := must(s.SeasonFor(ctx, u)).Weeks[0].Goals[1]; g != (GoalStep{"first", "Win after batting first", 3, 3}) {
		t.Errorf("the page shows %+v, want 3 of 3", g)
	}
}

func TestGoalsWithoutASeason(t *testing.T) {
	off, ctx := testService(t)
	soon := &Service{Store: &store.Store{Pool: off.Store.Pool, Season: season.Calendar{Start: time.Now().Add(24 * time.Hour)}}}
	for name, s := range map[string]*Service{"no season": off, "announced": soon} {
		u := newPlayer(t, s, ctx)
		wantSteps(t, name, settled(t, s, ctx, freshBot(t, s, ctx, u), "home", "virat-kohli"), "home")
		if n := goalRows(t, s, u); n != 0 {
			t.Errorf("%s: %d rows", name, n)
		}
		v := must(s.SeasonFor(ctx, u))
		if v.Goals != nil || v.Claims == nil || len(v.Claims) != 0 || v.Weeks == nil || len(v.Weeks) != 0 || v.ToClaim == nil || len(v.ToClaim) != 0 {
			t.Errorf("%s: goals %+v, claims %v, weeks %v, to claim %v", name, v.Goals, v.Claims, v.Weeks, v.ToClaim)
		}
		if want := map[string]int{"no season": 0, "announced": 3}[name]; len(v.Legends) != want {
			t.Errorf("%s: %d legends on show, want %d", name, len(v.Legends), want)
		}
	}
}

// A goal that can't be saved doesn't leave the match unfinished.
func TestGoalFailureFinishesTheMatch(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := newPlayer(t, s, ctx)
	dbExec(t, s, `CREATE OR REPLACE FUNCTION no_goals() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql`)
	dbExec(t, s, `CREATE TRIGGER no_goals BEFORE INSERT ON season_goals FOR EACH ROW EXECUTE FUNCTION no_goals()`)
	t.Cleanup(func() { dbExec(t, s, `DROP FUNCTION no_goals CASCADE`) })
	before := len(mustCards(t, s, ctx, u))
	wantSteps(t, "goals failing", settled(t, s, ctx, freshBot(t, s, ctx, u), "home", "virat-kohli"), "home")
	if n := len(mustCards(t, s, ctx, u)); n <= before {
		t.Errorf("%d cards after a win, had %d", n, before)
	}
}

// Whole matches played the usual way: what is saved is what the rules say about
// the result and the team that played.
func TestGoalsFromPlayedMatches(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 6)
	u := newPlayer(t, s, ctx)
	want := map[string]map[string]bool{} // goal -> keys
	wins := 0
	for range 6 {
		m := botMatchAtCall(t, s, ctx, u)
		playOut(t, s, ctx, u, m, nil)
		m = reload(t, s, m.ID)
		var r storedResult
		if err := json.Unmarshal(m.Result, &r); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(m.BallLog, &r.Balls); err != nil {
			t.Fatal(err)
		}
		row, cs := savedCards(t, s, ctx, m.ID, u.ID.String())
		captain := ""
		if row.CaptainID != nil {
			captain = fmt.Sprint(*row.CaptainID)
		}
		team := engine.Lineup{Cards: cs, CaptainID: captain}
		met := season.Met(r.MatchResult, "home", team, CaptainReads(r.MatchResult, "home"))
		if (r.Winner == "home") != (len(met) > 0) {
			t.Errorf("won by %s, goals %v", r.Winner, met)
		}
		if r.Winner == "home" {
			wins++
		}
		for _, id := range met {
			if want[id] == nil {
				want[id] = map[string]bool{}
			}
			key := m.ID.String()
			if id == "captains" {
				key = engine.CaptainOf(team).PlayerID
			}
			want[id][key] = true
		}
	}
	got := must(s.Store.GoalProgress(ctx, u.ID))[1]
	for _, g := range season.Goals {
		if n := min(len(want[g.ID]), g.Times); got[g.ID] != n {
			t.Errorf("%s: %d saved, want %d after %d wins", g.ID, got[g.ID], n, wins)
		}
	}
	t.Logf("%d wins: %v", wins, got)
}

// What every page and the season page say about goals and legends.
func TestGoalSummary(t *testing.T) {
	s, ctx := testService(t)
	s1, s2 := during(s, 1, 2), during(s, 2, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	must(s1.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false))
	state := func(s *Service, done int, claims ...int) SeasonView {
		t.Helper()
		v := must(s.SeasonFor(ctx, u))
		if st := must(s.SeasonState(ctx, u)); !reflect.DeepEqual(st, v.SeasonState) {
			t.Errorf("the page has %+v, the others %+v", v.SeasonState, st)
		}
		if v.Goals == nil || *v.Goals != (GoalCount{Done: done, Need: 16, Total: 24}) {
			t.Errorf("goals %+v, want %d done", v.Goals, done)
		}
		if v.Claims == nil || !slices.Equal(v.Claims, claims) {
			t.Errorf("claims %v, want %v", v.Claims, claims)
		}
		return v
	}
	v := state(s1, 0)
	if len(v.Weeks) != 6 {
		t.Fatalf("%d weeks", len(v.Weeks))
	}
	for i, w := range v.Weeks {
		if want := v.Now.Start.Add(time.Duration(i) * 7 * 24 * time.Hour); w.Week != i+1 || !w.OpensAt.Equal(want) {
			t.Errorf("week %d opens at %s, want %s", w.Week, w.OpensAt, want)
		}
		if open := i < 2; (w.Goals != nil) != open || open && len(w.Goals) != 4 {
			t.Errorf("week %d shows %d goals", w.Week, len(w.Goals))
		}
	}
	if got := ids(v.Legends); !slices.Equal(got, ids(seedcatalog.LegendsOf(1))) {
		t.Errorf("Season 1 shows %v", got)
	}

	finishGoals(t, s, ctx, u, 1, 15)
	state(s1, 15)
	finishGoals(t, s, ctx, u, 1, 16)
	state(s1, 16) // the season has to end first
	if v = state(s2, 0); !v.Owes || len(v.ToClaim) != 0 {
		t.Errorf("before choosing: owes %v, to claim %+v", v.Owes, v.ToClaim)
	}
	must(s2.ChooseSquad(ctx, u, nextChoice(t, s2, ctx, u, 2, nil), false))
	give(t, s, ctx, u, engine.Card{PlayerID: "jacques-kallis", Rarity: engine.RarityLegend}, 1)
	v = state(s2, 0, 1)
	if len(v.ToClaim) != 1 || v.ToClaim[0].Season != 1 || !slices.Equal(ids(v.ToClaim[0].Legends), ids(seedcatalog.LegendsOf(1))) || !slices.Equal(v.ToClaim[0].Owned, []string{"jacques-kallis"}) {
		t.Errorf("to claim: %+v", v.ToClaim)
	}
	if got := ids(v.Legends); !slices.Equal(got, ids(seedcatalog.LegendsOf(2))) {
		t.Errorf("Season 2 shows %v", got)
	}
	must(s2.ClaimLegend(ctx, u, 1, "shane-warne"))
	if v = state(s2, 0); len(v.ToClaim) != 0 {
		t.Errorf("after the claim: %+v", v.ToClaim)
	}
}

func ids(cs []engine.Card) (out []string) {
	for _, c := range cs {
		out = append(out, c.PlayerID)
	}
	return out
}
