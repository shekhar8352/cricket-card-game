package match

import (
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// trialCard is a card as the database has it, read without the code under test.
type trialCard struct {
	owner              uuid.UUID
	player, rarity     string
	role, path         string
	level, xp, captain int
	badge              bool
}

func allCards(t *testing.T, s *Service) map[uuid.UUID]trialCard {
	t.Helper()
	rows, err := s.Store.Pool.Query(context.Background(), `
		SELECT c.id, c.user_id, c.player_id, c.rarity, p.role, c.path, c.level, c.xp, c.captain_rep, c.fully_trained
		FROM cards c JOIN players p ON p.id = c.player_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[uuid.UUID]trialCard{}
	for rows.Next() {
		var id uuid.UUID
		var c trialCard
		if err := rows.Scan(&id, &c.owner, &c.player, &c.rarity, &c.role, &c.path, &c.level, &c.xp, &c.captain, &c.badge); err != nil {
			t.Fatal(err)
		}
		out[id] = c
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// trialTrophies is a player's trophies as the database has them. before and start
// are 0 until the player has chosen.
type trialTrophies struct{ now, best, before, start int }

func allTrophies(t *testing.T, s *Service) map[uuid.UUID]trialTrophies {
	t.Helper()
	rows, err := s.Store.Pool.Query(context.Background(), `
		SELECT u.id, u.trophies, u.best_trophies, coalesce(us.trophies_before, 0), coalesce(us.trophies_start, 0)
		FROM users u LEFT JOIN user_seasons us ON us.user_id = u.id AND us.season = 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[uuid.UUID]trialTrophies{}
	for rows.Next() {
		var id uuid.UUID
		var v trialTrophies
		if err := rows.Scan(&id, &v.now, &v.best, &v.before, &v.start); err != nil {
			t.Fatal(err)
		}
		out[id] = v
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSeasonOnCopy starts Season 1 for every player in the database at once, each
// with the suggested 14, and checks every card and the trophies of every player,
// then has 200 of them finish their placement matches. It changes them all, so it runs only when CRICKET_SEASON_TRIAL is set: to the number of made-up
// players to add first, or to 0 for a copy of real data. Give it a database of
// its own:
//
//	CRICKET_SEASON_TRIAL=500 go test ./internal/match -run TestSeasonOnCopy -v
func TestSeasonOnCopy(t *testing.T) {
	raw := os.Getenv("CRICKET_SEASON_TRIAL")
	if raw == "" {
		t.Skip("set CRICKET_SEASON_TRIAL to reset every player in the test database")
	}
	add, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatalf("CRICKET_SEASON_TRIAL: %v", err)
	}
	s, ctx := testService(t)
	if add > 0 {
		// 10 to 600 random cards each. A quarter have no Bronze left, and an eighth
		// no Silver either, as after a lot of training. 0 to 40,000 trophies, half
		// of them under 5,000.
		dbExec(t, s, `
			WITH u AS (
				INSERT INTO users (username, password_hash, created_at, training_xp, trophies, best_trophies)
				SELECT 'trial_' || gen_random_uuid(), 'x', now() - interval '1 year', (random() * 3000)::int, t, t + (random() * 200)::int
				FROM (SELECT (40000 * random() ^ 3)::int AS t FROM generate_series(1, $1)) n RETURNING id
			), n AS (SELECT id, row_number() OVER () AS i FROM u)
			INSERT INTO cards (user_id, player_id, rarity, level, xp, captain_rep, fully_trained)
			SELECT id, player_id, rarity, 1 + floor(random() * top)::int, floor(random() * 80)::int, floor(random() * 50)::int, random() < 0.05
			FROM (
				SELECT n.id, p.ids[1 + floor(random() * cardinality(p.ids))::int] AS player_id,
					(CASE WHEN n.i % 8 = 0 THEN '{Gold,Gold,Legend}' WHEN n.i % 8 = 1 THEN '{Silver,Gold,Legend}'
						ELSE '{Bronze,Bronze,Silver,Silver,Gold,Legend}' END::text[])[1 + floor(random() * CASE WHEN n.i % 8 < 2 THEN 3 ELSE 6 END)::int] AS rarity
				FROM n CROSS JOIN (SELECT array_agg(id) AS ids FROM players) p
				CROSS JOIN LATERAL generate_series(1, 10 + (n.i * 7919 % 591)::int) g
			) c CROSS JOIN LATERAL (SELECT CASE rarity WHEN 'Bronze' THEN 5 WHEN 'Silver' THEN 7 WHEN 'Gold' THEN 9 ELSE 10 END AS top) t`, add)
	}
	s = during(s, 1, 1)
	first, trophiesFirst := allCards(t, s), allTrophies(t, s)

	var ids []uuid.UUID
	if err := s.Store.Pool.QueryRow(ctx, `SELECT coalesce(array_agg(id), '{}') FROM users WHERE created_at < $1`, s.Store.Season.Start).Scan(&ids); err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 {
		t.Fatal("no players to reset")
	}

	// Everyone chooses, eight at a time.
	var mu sync.Mutex
	picks := map[uuid.UUID]SeasonChoice{}
	before := map[uuid.UUID][]store.CardRow{}
	each := func(do func(u store.User) error) {
		var wg sync.WaitGroup
		work := make(chan uuid.UUID)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for id := range work {
					u, err := s.Store.UserByID(ctx, id)
					if err == nil {
						err = do(u)
					}
					if err != nil {
						t.Errorf("player %s: %v", id, err)
					}
				}
			}()
		}
		for _, id := range ids {
			work <- id
		}
		close(work)
		wg.Wait()
	}
	each(func(u store.User) error {
		v, err := s.SeasonFor(ctx, u)
		if err != nil {
			return err
		}
		if !v.Owes || v.Suggestion == nil {
			t.Errorf("player %s: owes %v, suggestion %v", u.ID, v.Owes, v.Suggestion)
			return nil
		}
		rows, err := s.Store.CardsForUser(ctx, u.ID)
		if err != nil {
			return err
		}
		c := SeasonChoice{Season: 1, CardIDs: v.Suggestion.CardIDs, KeepIDs: v.Suggestion.KeepIDs, Auto: true}
		for _, r := range rows {
			if id := r.ID.String(); !slices.Contains(c.CardIDs, id) {
				c.LoseIDs = append(c.LoseIDs, id)
			}
		}
		mu.Lock()
		picks[u.ID], before[u.ID] = c, rows
		mu.Unlock()
		_, err = s.ChooseSquad(ctx, u, c, false)
		return err
	})
	if t.Failed() {
		t.FailNow()
	}

	after, trophiesAfter := allCards(t, s), allTrophies(t, s)
	mine := map[uuid.UUID][]trialCard{}
	for _, c := range after {
		mine[c.owner] = append(mine[c.owner], c)
	}
	free, lostCards, losers, notFull := 0, 0, 0, 0
	for user, c := range picks {
		for _, r := range before[user] {
			id := r.ID.String()
			was, old := first[r.ID]
			if !old { // given on the way, so that the player can field a team
				free++
				was = trialCard{owner: user, player: r.PlayerID, rarity: "Bronze", role: string(r.Player.Role), level: 1}
			}
			now, here := after[r.ID]
			switch chosen := slices.Contains(c.CardIDs, id); {
			case chosen != here:
				t.Errorf("player %s, card %s: chosen %v, still there %v", user, id, chosen, here)
			case !here:
				lostCards++
			case slices.Contains(c.KeepIDs, id) && now != was:
				t.Errorf("player %s, card %s stayed trained: was %+v, is %+v", user, id, was, now)
			case !slices.Contains(c.KeepIDs, id):
				was.level, was.xp, was.path = 1, 0, ""
				if now != was {
					t.Errorf("player %s, card %s went back: want %+v, is %+v", user, id, was, now)
				}
			}
		}
		// The limits, counted here by hand.
		n, roles, who := map[string]int{}, map[string]int{}, map[string]bool{}
		for _, card := range mine[user] {
			n[card.rarity]++
			roles[card.role]++
			who[card.player] = true
		}
		total := len(mine[user])
		if n["Legend"] > 2 || n["Legend"]+n["Gold"] > 8 || total-n["Bronze"] > 12 || total > 14 || len(who) != total ||
			roles["BAT"] > 5 || roles["WK"] > 2 || roles["AR"] > 3 || roles["BOWL"] > 4 {
			t.Errorf("player %s is over a limit: %v %v, %d cricketers", user, n, roles, len(who))
		}
		for _, place := range engine.TeamShape {
			if roles[string(place.Role)] < place.Count {
				t.Errorf("player %s can't field a seven: %v", user, roles)
			}
		}
		if len(c.LoseIDs) > 0 {
			losers++
		}
		if total < 14 {
			notFull++
		}
	}
	// The rule for trophies, worked out here by hand.
	halved, capped := 0, 0
	for user := range picks {
		old, now := trophiesFirst[user], trophiesAfter[user]
		want := old.now
		if old.now > 1200 {
			halved++
			want = 1200 + (min(old.now, 5000)-1200)/2
		}
		if old.now > 5000 {
			capped++
		}
		if now.now != want || now.best != max(old.best, old.now) || now.before != old.now || now.start != want {
			t.Errorf("player %s: was %+v, is %+v, want %d trophies", user, old, now, want)
		}
	}
	order := slices.SortedFunc(maps.Keys(picks), func(a, b uuid.UUID) int { return trophiesFirst[a].now - trophiesFirst[b].now })
	for i := 1; i < len(order); i++ {
		if a, b := order[i-1], order[i]; trophiesAfter[a].now > trophiesAfter[b].now {
			t.Errorf("player %s passed %s", a, b)
		}
	}
	for user, was := range trophiesFirst {
		if _, chose := picks[user]; !chose && trophiesAfter[user] != was {
			t.Errorf("player %s didn't choose: was %+v, is %+v", user, was, trophiesAfter[user])
		}
	}

	// Nobody else's cards may have changed.
	for id, was := range first {
		if _, chose := picks[was.owner]; !chose && after[id] != was {
			t.Errorf("card %s of a player who didn't choose: was %+v, is %+v", id, was, after[id])
		}
	}

	// A second run is refused and changes nothing.
	each(func(u store.User) error {
		if _, err := s.ChooseSquad(ctx, u, picks[u.ID], false); err == nil {
			t.Errorf("player %s chose twice", u.ID)
		}
		return nil
	})
	if !maps.Equal(after, allCards(t, s)) {
		t.Error("a second run changed cards")
	}
	if !maps.Equal(trophiesAfter, allTrophies(t, s)) {
		t.Error("a second run changed trophies")
	}

	// 200 players finish their placements, with chance results.
	ids = ids[:min(len(ids), 200)]
	each(func(u store.User) error {
		low := trophy.PlacementFloor(u.Trophies)
		for i := range len(trophy.PlacementSteps) {
			m, open, err := s.CreateBotMatch(ctx, u)
			if err != nil {
				return err
			}
			if open {
				return fmt.Errorf("placement %d: an unfinished match", i+1)
			}
			st, err := s.StakesFor(ctx, m, u)
			if err != nil {
				return err
			}
			win := rand.IntN(2) == 0
			res, want := engine.MatchResult{Winner: "away"}, u.Trophies+st.Loss
			if win {
				res.Winner, want = "home", u.Trophies+st.Win
			}
			if err := s.finishMatch(ctx, m, res, engine.Lineup{}, engine.Lineup{}); err != nil {
				return err
			}
			if u, err = s.Store.UserByID(ctx, u.ID); err != nil {
				return err
			}
			if u.Trophies != want || u.Trophies < low {
				t.Errorf("player %s, placement %d, won %v: %d trophies, promised %d, floor %d", u.ID, i+1, win, u.Trophies, want, low)
			}
		}
		if v, err := s.SeasonState(ctx, u); err != nil || v.Placement != nil {
			t.Errorf("player %s: still in placements %+v, %v", u.ID, v.Placement, err)
		}
		return nil
	})
	t.Logf("%d players: %d lost cards (%d in all), %d kept fewer than 14, %d free Bronze cards given", len(picks), losers, lostCards, notFull, free)
	t.Logf("trophies: %d above 1,200, %d of them above 5,000; %d players placed", halved, capped, len(ids))
}
