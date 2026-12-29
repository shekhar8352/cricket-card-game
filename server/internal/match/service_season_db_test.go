package match

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/matchmaking"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// during is the same service an hour into a week of a season.
func during(s *Service, number, week int) *Service {
	since := time.Duration(number-1)*season.Length + time.Duration(week-1)*7*24*time.Hour + time.Hour
	return &Service{Q: s.Q, Store: &store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: time.Now().Add(-since)}}}
}

func cardRow(t *testing.T, s *Service, ctx context.Context, id uuid.UUID) store.CardRow {
	t.Helper()
	c, err := s.Store.CardByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWeekTurnRaisesLevels(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 4, 760)
	for week, want := range map[int][3]int{1: {4, 760, 4}, 2: {6, 40, 6}, 3: {6, 40, 8}, 4: {6, 40, 9}} { // level, XP, limit
		w := during(s, 1, week)
		c := cardRow(t, w, ctx, id)
		if got := [3]int{c.Level, c.XP, c.LevelLimit}; got != want {
			t.Errorf("week %d: level, XP and limit are %v, want %v", week, got, want)
		}
		all, err := w.Store.CardsForUser(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range all {
			if o.ID == id && o.Level != want[0] {
				t.Errorf("week %d: level %d in the player's list, want %d", week, o.Level, want[0])
			}
		}
	}
	var level, xp int
	if err := s.Store.Pool.QueryRow(ctx, `SELECT level, xp FROM cards WHERE id = $1`, id).Scan(&level, &xp); err != nil {
		t.Fatal(err)
	}
	if level != 4 || xp != 760 {
		t.Errorf("reading the card saved level %d with %d XP", level, xp)
	}
}

func TestWeekLimitNeverLowersALevel(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 7, 100)
	if c := cardRow(t, during(s, 1, 1), ctx, id); c.Level != 7 || c.XP != 100 || c.LevelLimit != 7 {
		t.Errorf("a level 7 card reads as level %d with %d XP and a limit of %d in week 1", c.Level, c.XP, c.LevelLimit)
	}
}

func TestKeptCardIgnoresLimit(t *testing.T) {
	s, ctx := testService(t)
	second := during(s, 2, 1)
	u := richPlayer(t, s, ctx, 2000)
	now, last := newCard(t, s, ctx, u, engine.RarityGold, 1, 0), newCard(t, s, ctx, u, engine.RarityGold, 1, 0)
	dbExec(t, s, `UPDATE cards SET kept_season = 2 WHERE id = $1`, now)
	dbExec(t, s, `UPDATE cards SET kept_season = 1 WHERE id = $1`, last)
	for _, x := range []struct {
		name                 string
		id                   uuid.UUID
		kept, level, xp, max int
	}{{"kept this season", now, 2, 5, 200, 9}, {"kept last season", last, 1, 4, 520, 4}} {
		c, r, err := second.Train(ctx, u, x.id, nil, 1000, "power")
		if err != nil {
			t.Fatal(err)
		}
		if c.Level != x.level || c.XP != x.xp || r.LevelAfter != x.level || r.LevelLimit != x.max || r.Wasted != 0 || c.KeptSeason != x.kept {
			t.Errorf("%s: level %d with %d XP, kept %d, result %+v", x.name, c.Level, c.XP, c.KeptSeason, r)
		}
	}
	checkBalance(t, s, ctx, u, 0)
}

func TestMatchXPIsSavedAtTheLimit(t *testing.T) {
	s, ctx := testService(t)
	first := during(s, 1, 1)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 4, 300)
	m, err := first.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Store.RecordMatchXP(ctx, m.ID, u.ID, []store.MatchXPEntry{{CardID: id, Rating: 7, XP: 50}}, applyMatchXP); err != nil {
		t.Fatal(err)
	}
	if c := cardRow(t, first, ctx, id); c.Level != 4 || c.XP != 350 {
		t.Errorf("level %d with %d XP in week 1, want level 4 with 350", c.Level, c.XP)
	}
	if c := cardRow(t, during(s, 1, 2), ctx, id); c.Level != 5 || c.XP != 30 {
		t.Errorf("level %d with %d XP in week 2, want level 5 with 30", c.Level, c.XP)
	}
}

// A card that already holds all the XP it can ever use must not take more.
func TestTrainingStopsWhenFull(t *testing.T) {
	s, ctx := testService(t)
	first := during(s, 1, 1)
	u := richPlayer(t, s, ctx, 150)
	id, sac := newCard(t, s, ctx, u, engine.RarityBronze, 4, 300), newCard(t, s, ctx, u, engine.RarityBronze, 1, 0)
	c, r, err := first.Train(ctx, u, id, nil, 150, "power") // 20 XP fills it for good
	if err != nil {
		t.Fatal(err)
	}
	if c.Level != 4 || c.XP != 320 || r.TrainingXPUsed != 20 || r.Wasted != 0 {
		t.Errorf("level %d with %d XP, result %+v, want level 4 with 320 for 20", c.Level, c.XP, r)
	}
	const want = "This card already has all the XP it can use"
	for _, sacs := range [][]uuid.UUID{nil, {sac}} {
		if _, _, err := first.Train(ctx, u, id, sacs, 100, ""); err == nil || err.Error() != want {
			t.Errorf("training a full card: %v, want %q", err, want)
		}
		if _, err := first.PreviewTraining(ctx, u, id, sacs, 100, ""); err == nil || err.Error() != want {
			t.Errorf("previewing a full card: %v, want %q", err, want)
		}
	}
	checkBalance(t, s, ctx, u, 130)
	cardRow(t, first, ctx, sac) // still there
	if c := cardRow(t, during(s, 1, 2), ctx, id); c.Level != 5 || c.XP != 0 {
		t.Errorf("level %d with %d XP in week 2, want level 5 with none", c.Level, c.XP)
	}
}

func TestNoSeasonNoLimit(t *testing.T) {
	s, ctx := testService(t)
	early := &Service{Store: &store.Store{Pool: s.Store.Pool, Season: season.Calendar{Start: time.Now().Add(time.Hour)}}}
	for _, svc := range []*Service{s, early} { // no seasons, and none yet
		u := richPlayer(t, s, ctx, 5000)
		for r, xp := range map[engine.Rarity]int{engine.RarityBronze: 800, engine.RaritySilver: 1680, engine.RarityGold: 2880, engine.RarityLegend: 3600} {
			id := newCard(t, s, ctx, u, r, 1, 0)
			if c := cardRow(t, svc, ctx, id); c.LevelLimit != engine.LevelCap(r) {
				t.Errorf("a %s card's limit is %d, want its own maximum, %d", r, c.LevelLimit, engine.LevelCap(r))
			}
			dbExec(t, s, `UPDATE users SET training_xp = 5000 WHERE id = $1`, u.ID)
			c, res, err := svc.Train(ctx, u, id, nil, 5000, "power")
			if err != nil {
				t.Fatal(err)
			}
			if c.Level != engine.LevelCap(r) || c.XP != 0 || res.TrainingXPUsed != xp {
				t.Errorf("%s: level %d with %d XP for %d, want full for %d", r, c.Level, c.XP, res.TrainingXPUsed, xp)
			}
		}
	}
}

// The API runs every migration each time it starts.
func TestSeasonMigrationTwice(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	id := newCard(t, s, ctx, u, engine.RarityGold, 3, 50)
	if c := cardRow(t, s, ctx, id); c.KeptSeason != 0 {
		t.Errorf("a new card was kept in season %d", c.KeptSeason)
	}
	dbExec(t, s, `UPDATE cards SET kept_season = 1 WHERE id = $1`, id)
	dbExec(t, s, `INSERT INTO user_seasons (user_id, season, auto, credit, xp_dropped) VALUES ($1, 1, false, 100, 20)`, u.ID)
	dbExec(t, s, `INSERT INTO season_cards (user_id, season, card_id, fate, player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at)
		SELECT user_id, 1, id, 'trained', player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at FROM cards WHERE id = $1`, id)
	if err := s.Store.Migrate(ctx, filepath.Join("..", "..", "migrations", "015_seasons.sql")); err != nil {
		t.Fatal(err)
	}
	if c := cardRow(t, s, ctx, id); c.KeptSeason != 1 || c.Level != 3 || c.XP != 50 {
		t.Errorf("the migration changed the card: %+v", c)
	}
	count := func(table string) (n int) {
		if err := s.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, u.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if a, b := count("user_seasons"), count("season_cards"); a != 1 || b != 1 {
		t.Errorf("%d season records and %d card records left, want 1 and 1", a, b)
	}
	// One record per player and season is what makes a reset happen once.
	if _, err := s.Store.Pool.Exec(ctx, `INSERT INTO user_seasons (user_id, season) VALUES ($1, 1)`, u.ID); err == nil {
		t.Error("a second record for the same player and season was accepted")
	}
	dbExec(t, s, `DELETE FROM users WHERE id = $1`, u.ID)
	if a, b := count("user_seasons"), count("season_cards"); a != 0 || b != 0 {
		t.Errorf("%d season records and %d card records outlive their player", a, b)
	}
}

// between puts two players in a match that waits for their line-ups.
func between(t *testing.T, s *Service, ctx context.Context, h, a store.User, mode string, seed int64) uuid.UUID {
	t.Helper()
	m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: h.ID, AwayUserID: &a.ID, Status: StatusLineup, Mode: mode, Seed: seed})
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

// sideOf is a player's line-up in a match, nil if there is none, with its cards.
func sideOf(t *testing.T, s *Service, ctx context.Context, matchID uuid.UUID, side string) (*store.LineupRow, []engine.Card) {
	t.Helper()
	rows, err := s.Store.Lineups(ctx, matchID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		if rows[i].UserID != side {
			continue
		}
		var cs []engine.Card
		if err := json.Unmarshal(rows[i].Snapshot, &cs); err != nil {
			t.Fatal(err)
		}
		return &rows[i], cs
	}
	return nil, nil
}

func choose(t *testing.T, s *Service, ctx context.Context, u store.User) {
	t.Helper()
	if _, err := s.ChooseSquad(ctx, u, nextChoice(t, s, ctx, u, 1, nil), false); err != nil {
		t.Fatal(err)
	}
}

func TestMustChooseFirst(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	friend := newPlayer(t, s, ctx) // a new account, which owes nothing
	room, err := s.CreateRoom(ctx, friend)
	if err != nil {
		t.Fatal(err)
	}
	seven, err := off.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	waiting := between(t, s, ctx, friend, u, ModeRanked, 1)
	tries := map[string]func(*Service) error{
		"a bot match":    func(s *Service) error { _, err := s.CreateBotMatch(ctx, u); return err },
		"a ranked match": func(s *Service) error { _, _, err := s.CreatePvPMatch(ctx, u); return err },
		"opening a room": func(s *Service) error { _, err := s.CreateRoom(ctx, u); return err },
		"joining a room": func(s *Service) error { _, err := s.JoinRoom(ctx, u, *room.RoomCode); return err },
		"locking a team": func(s *Service) error { return s.LockLineup(ctx, u, waiting, seven) },
	}
	refusedIn := func(s *Service, what, want string) {
		t.Helper()
		var no *SeasonRefusal
		if err := tries[what](s); !errors.As(err, &no) || !no.Stale || no.Msg != want {
			t.Errorf("%s: %v, want %q", what, err, want)
		}
	}
	for what := range tries {
		refusedIn(s, what, "Choose your 14 for Season 1 first")
	}
	refusedIn(during(off, 2, 5), "a bot match", "Choose your 14 for Season 2 first")
	if n := count(t, s, `SELECT count(*) FROM matches WHERE home_user_id = $1`, u.ID); n != 0 {
		t.Errorf("%d matches were made", n)
	}
	if got := reload(t, s, room.ID); got.Status != StatusWaitingRoom || got.AwayUserID != nil {
		t.Errorf("the room is %s with %v in it", got.Status, got.AwayUserID)
	}
	if row, _ := sideOf(t, s, ctx, waiting, u.ID.String()); row != nil {
		t.Error("a team was locked")
	}

	if _, err := s.ChooseSquad(ctx, u, choice(1, chosen, kept, rest), false); err != nil {
		t.Fatal(err)
	}
	if seven, err = s.DefaultLineup(ctx, u, engine.PitchBalanced); err != nil {
		t.Fatal(err)
	}
	for _, what := range []string{"a bot match", "opening a room", "joining a room", "locking a team"} { // no queue in this test
		if err := tries[what](s); err != nil {
			t.Errorf("%s after choosing: %v", what, err)
		}
	}
	// An invite opened again still leads to a match the player is already in.
	if _, err := during(off, 2, 1).JoinRoom(ctx, u, *room.RoomCode); err != nil {
		t.Errorf("going back to a match: %v", err)
	}
}

// A match has to go on without a player who is away as the season starts. Their
// team is worked out for that match alone.
func TestAbsentPlayerLosesNothing(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u, chosen, kept, rest := club(t, s, ctx)
	// Their saved team has cards that don't make the 14.
	seven := []string{chosen[0], chosen[1], rest[0], chosen[5], chosen[7], chosen[10], rest[4]}
	if err := s.Store.SaveSquad(ctx, u.ID, store.SquadRow{CardIDs: parseIDs(seven), BattingOrder: parseIDs(seven),
		BowlingPlan: parseIDs([]string{seven[5], seven[6], seven[5], seven[4], seven[6]}), CaptainID: idPtr(seven[0])}); err != nil {
		t.Fatal(err)
	}
	before, squad := everything(t, s, u), mustJSON(must(s.Store.Squad(ctx, u.ID)))
	id := between(t, s, ctx, newPlayer(t, s, ctx), u, ModeTournament, 5)
	if err := s.AutoPlay(ctx, id); err != nil {
		t.Fatal(err)
	}
	if m := reload(t, s, id); m.Status != StatusComplete {
		t.Errorf("the match stopped at %s", m.Status)
	}
	_, team := sideOf(t, s, ctx, id, u.ID.String())
	if err := oneOfEach(team); err != nil || len(team) != 7 {
		t.Errorf("%d cards, %v", len(team), err)
	}
	want := nextChoice(t, s, ctx, u, 1, nil)
	trained := 0
	for _, c := range team {
		if !slices.Contains(want.CardIDs, c.ID) {
			t.Errorf("%s played, but isn't one of their 14", c.Name)
		}
		if slices.Contains(want.KeepIDs, c.ID) {
			trained++
			if c.Level != 6 || c.Path == "" {
				t.Errorf("%s stays trained, but played at level %d on %q", c.Name, c.Level, c.Path)
			}
		} else if c.Level != 1 || c.XP != 0 || c.Path != "" {
			t.Errorf("%s played at level %d, %d XP, on %q", c.Name, c.Level, c.XP, c.Path)
		}
	}
	if slices.Sort(kept); trained != 2 || !slices.Equal(kept, slices.Sorted(slices.Values(want.KeepIDs))) {
		t.Errorf("%d trained cards played, want both", trained)
	}
	if everything(t, s, u) != before || string(mustJSON(must(s.Store.Squad(ctx, u.ID)))) != string(squad) {
		t.Error("something of theirs changed")
	}
	if !owes(t, s, ctx, u) {
		t.Error("the player no longer has to choose")
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// The same for a player who can't field seven without the free Bronze cards.
func TestAbsentPlayerWithOnlyLegends(t *testing.T) {
	s, ctx := testService(t)
	s = during(s, 1, 1)
	u := onlyLegends(t, s, ctx)
	had := count(t, s, `SELECT count(*) FROM cards WHERE user_id = $1 AND rarity = 'Legend'`, u.ID)
	id := between(t, s, ctx, u, newPlayer(t, s, ctx), ModeTournament, 5)
	if err := s.AutoPlay(ctx, id); err != nil {
		t.Fatal(err)
	}
	if m := reload(t, s, id); m.Status != StatusComplete {
		t.Errorf("the match stopped at %s", m.Status)
	}
	_, team := sideOf(t, s, ctx, id, u.ID.String())
	legends := 0
	for _, c := range team {
		if c.Rarity == engine.RarityLegend {
			legends++
		}
	}
	if len(team) != 7 || legends > 2 {
		t.Errorf("they fielded %d cards, %d of them Legends", len(team), legends)
	}
	if n := count(t, s, `SELECT count(*) FROM cards WHERE user_id = $1 AND rarity = 'Legend'`, u.ID); n != had {
		t.Errorf("%d Legends left of %d", n, had)
	}
}

// Two players, one of whom locked in with last season's cards.
func TestOldLockDoesNotCount(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	for _, x := range []struct {
		name         string
		chosen, away bool
	}{{"home, has chosen", true, false}, {"away, is absent", false, true}} {
		t.Run(x.name, func(t *testing.T) {
			old, _, _, _ := club(t, s, ctx)
			fresh := newPlayer(t, s, ctx)
			h, a := old, fresh
			if x.away {
				h, a = fresh, old
			}
			id := between(t, s, ctx, h, a, ModeRanked, 3)
			// Their cards were read before the season started, an hour ago.
			long := time.Now().Add(-2 * time.Hour)
			cards, err := off.playable(ctx, old, long)
			if err != nil {
				t.Fatal(err)
			}
			req, err := off.defaultLineup(ctx, old, cards, engine.PitchBalanced)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.lock(ctx, old, id, req, cards, long); err != nil {
				t.Fatal(err)
			}
			if x.chosen {
				choose(t, s, ctx, old)
			}
			lockDefault(t, s, ctx, fresh, id)
			if m := reload(t, s, id); m.Status != StatusLineup {
				t.Fatalf("the match is %s, want it waiting", m.Status)
			}
			mine, _ := sideOf(t, s, ctx, id, old.ID.String())
			theirs, _ := sideOf(t, s, ctx, id, fresh.ID.String())
			if mine.LockedAt != nil || theirs.LockedAt == nil {
				t.Fatalf("locked at %v and %v, want only the new team locked", mine.LockedAt, theirs.LockedAt)
			}
			d := LineupDeadline(reload(t, s, id), []store.LineupRow{*mine, *theirs}, old.ID)
			if d == nil || time.Until(*d) < LineupGrace-time.Minute {
				t.Errorf("the deadline is %v, want the usual three minutes", d)
			}
			if err := s.LockStaleLineup(ctx, reload(t, s, id)); err != nil {
				t.Fatal(err)
			}
			if m := reload(t, s, id); m.Status != StatusLineup {
				t.Fatalf("the match is %s before the three minutes are up", m.Status)
			}
			dbExec(t, s, `UPDATE match_lineups SET locked_at = now() - interval '4 minutes' WHERE match_id = $1 AND user_id = $2`, id, fresh.ID.String())
			if err := s.LockStaleLineup(ctx, reload(t, s, id)); err != nil {
				t.Fatal(err)
			}
			if m := reload(t, s, id); m.Status != StatusAwaitingCall {
				t.Fatalf("the match is %s, want it started", m.Status)
			}
			_, team := sideOf(t, s, ctx, id, old.ID.String())
			trained := 0
			for _, c := range team {
				if c.Level > 1 {
					trained++
				}
			}
			if len(team) != 7 || trained > 2 {
				t.Errorf("%d cards, %d of them trained, want 7 with at most 2", len(team), trained)
			}
		})
	}
}

// A match under way when the season starts keeps its teams and pays, whether its
// players choose while it is on or afterwards.
func TestMatchAcrossTheStartFinishes(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	for _, chooseFirst := range []bool{true, false} {
		h, _, _, _ := club(t, s, ctx)
		a, _, _, _ := club(t, s, ctx)
		id := between(t, s, ctx, h, a, ModeRanked, 7)
		lockDefault(t, off, ctx, h, id)
		lockDefault(t, off, ctx, a, id)
		if m := reload(t, s, id); m.Status != StatusAwaitingCall {
			t.Fatalf("the match is %s, want it under way", m.Status)
		}
		// Season 1 starts now.
		if chooseFirst {
			choose(t, s, ctx, h)
			choose(t, s, ctx, a)
		}
		var teams []string
		for _, u := range []store.User{h, a} {
			_, cs := sideOf(t, s, ctx, id, u.ID.String())
			teams = append(teams, string(mustJSON(cs)))
		}
		if err := s.AutoPlay(ctx, id); err != nil {
			t.Fatal(err)
		}
		m := reload(t, s, id)
		if m.Status != StatusComplete || m.WinnerUserID == nil {
			t.Fatalf("the match is %s, won by %v", m.Status, m.WinnerUserID)
		}
		for i, u := range []store.User{h, a} {
			if _, cs := sideOf(t, s, ctx, id, u.ID.String()); string(mustJSON(cs)) != teams[i] {
				t.Error("a team changed during the match")
			}
			n, xp, saved := 20, 700, 0 // a club's cards and training XP
			if chooseFirst {
				n = 14
				xp = count(t, s, `SELECT credit FROM user_seasons WHERE user_id = $1`, u.ID)
			}
			if *m.WinnerUserID == u.ID {
				n, xp = n+1, xp+150
			}
			if got := count(t, s, `SELECT count(*) FROM cards WHERE user_id = $1`, u.ID); got < n || got > n+1 { // an arena's first visit adds a card
				t.Errorf("choosing first %v: %d cards, want %d", chooseFirst, got, n)
			}
			if got := count(t, s, `SELECT training_xp FROM users WHERE id = $1`, u.ID); got != xp {
				t.Errorf("choosing first %v: %d training XP, want %d", chooseFirst, got, xp)
			}
			if saved = count(t, s, `SELECT count(*) FROM card_ratings WHERE match_id = $1 AND user_id = $2`, id, u.ID); saved == 0 || !chooseFirst && saved != 7 {
				t.Errorf("choosing first %v: %d cards earned XP", chooseFirst, saved)
			}
			if !chooseFirst {
				choose(t, s, ctx, u)
			}
			if owes(t, s, ctx, u) {
				t.Error("the player still has to choose")
			}
		}
	}
}

func TestStaleBotMatchIsCancelled(t *testing.T) {
	off, ctx := testService(t)
	s := during(off, 1, 1)
	u, _, _, _ := club(t, s, ctx)
	playing := botMatchAtCall(t, off, ctx, u)
	waiting, err := off.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	choose(t, s, ctx, u)
	req, err := s.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LockLineup(ctx, u, waiting.ID, req); err == nil {
		t.Error("the cancelled match took a team")
	}
	ms, err := s.Store.MatchesForUser(ctx, u.ID, 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || ms[0].ID != playing.ID || ms[0].Status != StatusAwaitingCall {
		t.Errorf("the player's matches: %+v, want only the one being played", ms)
	}
}

func TestBotMatchesFollowTheWeek(t *testing.T) {
	off, ctx := testService(t)
	u := newPlayer(t, off, ctx)
	u.Trophies = 6000 // Hall of Fame: bots at level 8 or more, often with many Legends
	for week, limit := range map[int]int{0: 10, 1: 4, 2: 6, 3: 8, 4: 10} {
		s := off
		if week > 0 {
			s = during(off, 1, week)
		}
		top, most := 0, 0
		for range 100 { // without limits, one bot in four has three Legends or more
			m, err := s.CreateBotMatch(ctx, u)
			if err != nil {
				t.Fatal(err)
			}
			_, team := sideOf(t, s, ctx, m.ID, "bot")
			legends := 0
			for _, c := range team {
				top = max(top, c.Level)
				if c.Rarity == engine.RarityLegend {
					legends++
				}
			}
			most = max(most, legends)
		}
		limited := week >= 1 && week <= 3
		if top != limit || limited != (most <= 2) {
			t.Errorf("week %d: up to level %d and %d Legends, want level %d, no more than 2 Legends: %v", week, top, most, limit, limited)
		}
	}
}

// longWait stands in for Redis: whoever asks has queued for a minute, alone.
type longWait struct{}

func (longWait) DialHook(next redis.DialHook) redis.DialHook { return next }
func (longWait) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (longWait) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		if c, ok := cmd.(*redis.FloatCmd); ok { // ZSCORE: when they joined
			c.SetVal(float64(time.Now().Add(-time.Minute).Unix()))
		}
		return nil
	}
}

// The bot that steps in when nobody joins follows the week too.
func TestQueueBotFollowsTheWeek(t *testing.T) {
	off, ctx := testService(t)
	u := newPlayer(t, off, ctx)
	u.Trophies = 6000
	r := redis.NewClient(&redis.Options{})
	r.AddHook(longWait{})
	s := during(off, 1, 1)
	s.Q = matchmaking.New(r)
	top := 0
	for range 40 {
		m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, Status: StatusMatching, Seed: rand.Int63()})
		if err != nil {
			t.Fatal(err)
		}
		if m, err = s.FallbackBotIfNeeded(ctx, m, u); err != nil || !m.IsBot {
			t.Fatalf("no bot after a minute: %+v, %v", m, err)
		}
		_, team := sideOf(t, s, ctx, m.ID, "bot")
		for _, c := range team {
			top = max(top, c.Level)
		}
	}
	if top != 4 {
		t.Errorf("queue bots reach level %d in week 1, want 4", top)
	}
}
