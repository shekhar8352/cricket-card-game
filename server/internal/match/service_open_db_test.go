package match

import (
	"context"
	"maps"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sudhanshushekhar/cricket-card-game/internal/matchmaking"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// queueRedis stands in for Redis and keeps the queues, so these tests need none.
type queueRedis struct {
	longWait
	mu   *sync.Mutex
	sets map[string]map[string]float64
}

func (r queueRedis) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		a := cmd.Args()
		k := a[1].(string)
		set := r.sets[k]
		switch a[0] {
		case "zadd":
			if set == nil {
				set = map[string]float64{}
				r.sets[k] = set
			}
			set[a[3].(string)] = a[2].(float64)
		case "zrem":
			if _, ok := set[a[2].(string)]; ok {
				delete(set, a[2].(string))
				cmd.(*redis.IntCmd).SetVal(1)
			}
		case "zrange":
			var out []string
			for m := range set {
				out = append(out, m)
			}
			slices.SortFunc(out, func(x, y string) int { return int(set[x] - set[y]) })
			cmd.(*redis.StringSliceCmd).SetVal(out[:min(len(out), int(a[3].(int64))+1)])
		case "zremrangebyscore": // only "below this", as the queue asks for it
			below, err := strconv.ParseFloat(strings.TrimPrefix(a[3].(string), "("), 64)
			if err != nil || a[2] != "-inf" || a[3].(string)[0] != '(' {
				panic(cmd.String())
			}
			maps.DeleteFunc(set, func(_ string, at float64) bool { return at < below })
		case "zscore":
			sc, ok := set[a[2].(string)]
			if !ok {
				cmd.SetErr(redis.Nil)
				return redis.Nil
			}
			cmd.(*redis.FloatCmd).SetVal(sc)
		}
		return nil
	}
}

// queued is the service with a working queue.
func queued(s *Service) (*Service, queueRedis) {
	r := queueRedis{mu: &sync.Mutex{}, sets: map[string]map[string]float64{}}
	c := redis.NewClient(&redis.Options{})
	c.AddHook(r)
	return &Service{Store: s.Store, Q: matchmaking.New(c)}, r
}

// waits makes a player's place in the queue this old. It reports whether they
// have one.
func (r queueRedis) waits(u store.User, d time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	set := r.sets["mm:queue:"+trophy.Band(u.Trophies)]
	_, ok := set[u.ID.String()]
	if ok {
		set[u.ID.String()] = float64(time.Now().Add(-d).Unix())
	}
	return ok
}

func (r queueRedis) empty() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.sets)
}

func play(t *testing.T, s *Service, ctx context.Context, u store.User, mode string) (store.MatchRow, bool) {
	t.Helper()
	var m store.MatchRow
	var open bool
	var err error
	if mode == "pvp" {
		m, open, err = s.CreatePvPMatch(ctx, u)
	} else {
		m, open, err = s.CreateBotMatch(ctx, u)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m, open
}

func unfinished(t *testing.T, s *Service, u store.User) int {
	t.Helper()
	return count(t, s, `SELECT count(*) FROM matches WHERE (home_user_id = $1 OR away_user_id = $1) AND mode = 'ranked' AND status NOT IN ('COMPLETE', 'CANCELLED')`, u.ID)
}

// freshBot is a new bot match for a player, whose unfinished ones are dropped.
func freshBot(t *testing.T, s *Service, ctx context.Context, u store.User) store.MatchRow {
	t.Helper()
	dbExec(t, s, `UPDATE matches SET status = 'CANCELLED' WHERE (home_user_id = $1 OR away_user_id = $1) AND status NOT IN ('COMPLETE', 'CANCELLED')`, u.ID)
	m, open := play(t, s, ctx, u, "bot")
	if open {
		t.Fatalf("got the open match %s", m.ID)
	}
	return m
}

func TestOneOpenMatch(t *testing.T) {
	off, ctx := testService(t)
	s, _ := queued(during(off, 1, 4))
	u, friend := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	between(t, s, ctx, u, friend, ModeFriendly, 1)
	between(t, s, ctx, u, friend, ModeTournament, 1)
	if m := must(s.OpenMatch(ctx, u)); m != nil {
		t.Errorf("open before playing: %s %s", m.Mode, m.Status)
	}
	m, open := play(t, s, ctx, u, "bot")
	if open {
		t.Error("the first match was open already")
	}
	for _, status := range []string{StatusLineup, StatusAwaitingCall, StatusBreak, StatusSuperOver} {
		dbExec(t, s, `UPDATE matches SET status = $2 WHERE id = $1`, m.ID, status)
		for _, mode := range []string{"bot", "pvp"} {
			if got, open := play(t, s, ctx, u, mode); got.ID != m.ID || !open || got.Status != status {
				t.Errorf("%s: asking for a %s match gives %s, open %v", status, mode, got.Status, open)
			}
		}
		if got := must(s.OpenMatch(ctx, u)); got == nil || got.ID != m.ID {
			t.Errorf("%s: the open match is %+v", status, got)
		}
	}
	over(t, s, ctx, m, "home")
	if next, open := play(t, s, ctx, u, "bot"); open || next.ID == m.ID {
		t.Error("no new match after the first was finished")
	}

	// The second player of a match has it open too.
	a, b := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	id := between(t, s, ctx, a, b, ModeRanked, 1)
	for _, p := range []store.User{a, b} {
		if got, open := play(t, s, ctx, p, "bot"); got.ID != id || !open {
			t.Error("a player match doesn't count as open")
		}
	}

	// Outside a season nothing is limited.
	free, _ := queued(off)
	play(t, free, ctx, friend, "bot")
	if _, open := play(t, free, ctx, friend, "bot"); open || must(free.OpenMatch(ctx, friend)) != nil {
		t.Error("one match at a time outside a season")
	}
}

func TestPlayPressedTwice(t *testing.T) {
	off, ctx := testService(t)
	s, _ := queued(during(off, 1, 4))
	for _, modes := range [][]string{{"bot"}, {"pvp"}, {"bot", "pvp"}} {
		u := newPlayer(t, s, ctx)
		var wg sync.WaitGroup
		for i := range 10 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var err error
				if modes[i%len(modes)] == "pvp" {
					_, _, err = s.CreatePvPMatch(ctx, u)
				} else {
					_, _, err = s.CreateBotMatch(ctx, u)
				}
				if err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if n := count(t, s, `SELECT count(*) FROM matches WHERE home_user_id = $1 OR away_user_id = $1`, u.ID); n != 1 {
			t.Errorf("%v: 10 requests made %d matches", modes, n)
		}
	}
}

func TestOldMatchesDoNotBlock(t *testing.T) {
	off, ctx := testService(t)
	s, _ := queued(during(off, 1, 1))
	old := []string{StatusMatching, StatusLineup, StatusAwaitingCall, StatusBreak, StatusSuperOver, StatusSimulating}
	add := func(u store.User, at time.Time) {
		for _, status := range old {
			m := must(s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: u.ID, IsBot: status != StatusMatching, Status: status, Seed: 1}))
			dbExec(t, s, `UPDATE matches SET created_at = $2 WHERE id = $1`, m.ID, at)
		}
	}
	u := started(t, s, ctx, 3000)
	add(u, time.Now().Add(-time.Hour))
	young := newPlayer(t, s, ctx) // made during the season: no reset
	add(young, seasonNow(s).Start.Add(-time.Hour))
	for _, p := range []store.User{u, young} {
		if m, open := play(t, s, ctx, p, "bot"); open {
			t.Errorf("a match from before the season, %s, blocks its player", m.Status)
		}
	}
}

// A match whose final save failed stays in SIMULATING for good, so that nothing
// is paid twice. It must not keep its player from playing.
func TestStuckMatchDoesNotBlock(t *testing.T) {
	off, ctx := testService(t)
	s, _ := queued(during(off, 1, 4))
	u := newPlayer(t, s, ctx)
	stuck, _ := play(t, s, ctx, u, "bot")
	dbExec(t, s, `UPDATE matches SET status = $2 WHERE id = $1`, stuck.ID, StatusSimulating)
	if _, open := play(t, s, ctx, u, "bot"); open {
		t.Error("a match that can't be finished blocks its player")
	}
}

func TestSearchFindsAnotherPlayer(t *testing.T) {
	off, ctx := testService(t)
	for name, s := range map[string]*Service{"season": during(off, 1, 4), "no season": off} {
		s, r := queued(s)
		a, b := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
		first, open := play(t, s, ctx, a, "pvp")
		if open || first.Status != StatusMatching || !r.waits(a, 0) {
			t.Fatalf("%s: a new search is %s, open %v", name, first.Status, open)
		}
		if again := must(s.FallbackBotIfNeeded(ctx, first, a)); again.Status != StatusMatching {
			t.Errorf("%s: %s at once", name, again.Status)
		}
		got, open := play(t, s, ctx, b, "pvp")
		if open || got.ID != first.ID || got.Status != StatusLineup || got.AwayUserID == nil || *got.AwayUserID != b.ID || got.IsBot {
			t.Errorf("%s: the second player got %+v", name, got)
		}
		if r.waits(a, 0) || r.waits(b, 0) {
			t.Errorf("%s: someone is still in the queue", name)
		}
	}
}

// An open search page asks for a bot after 20 seconds, so a player who has waited
// for minutes has closed it.
func TestPlayerWhoLeftIsNotPaired(t *testing.T) {
	off, ctx := testService(t)
	for name, base := range map[string]*Service{"season": during(off, 1, 4), "no season": off} {
		s, r := queued(base)
		search := func(age time.Duration) (store.User, store.MatchRow) {
			u := newPlayer(t, s, ctx)
			m, _ := play(t, s, ctx, u, "pvp")
			r.waits(u, age)
			dbExec(t, s, `UPDATE matches SET created_at = $2 WHERE id = $1`, m.ID, time.Now().Add(-age))
			return u, m
		}
		// waiting is a queue with one player for each of these times, all of whom
		// began to search before the others were there.
		waiting := func(ages ...time.Duration) (us []store.User, ms []store.MatchRow) {
			r.empty()
			places := map[string]float64{}
			for _, age := range ages {
				u, m := search(age)
				us, ms = append(us, u), append(ms, m)
				maps.Copy(places, r.sets["mm:queue:"+trophy.Band(u.Trophies)])
				r.empty()
			}
			r.sets["mm:queue:"+trophy.Band(us[0].Trophies)] = places
			return us, ms
		}

		us, ms := waiting(3*time.Minute, 5*time.Second)
		if m, _ := play(t, s, ctx, newPlayer(t, s, ctx), "pvp"); m.ID != ms[1].ID || m.Status != StatusLineup {
			t.Errorf("%s: with one who left and one who is there, the player got %s", name, m.Status)
		}
		if r.waits(us[0], 0) {
			t.Errorf("%s: the one who left is still in the queue", name)
		}

		us, ms = waiting(3 * time.Minute)
		c := newPlayer(t, s, ctx)
		own, _ := play(t, s, ctx, c, "pvp")
		if own.Status != StatusMatching || own.HomeUserID != c.ID {
			t.Errorf("%s: with only one who left, the player got %s", name, own.Status)
		}
		// The one who left is back. They are looking for a player like anyone else.
		if m, open := play(t, s, ctx, us[0], "pvp"); open || m.ID != own.ID || m.Status != StatusLineup {
			t.Errorf("%s: back again, they got %s, open %v", name, m.Status, open)
		}

		us, ms = waiting(3 * time.Minute)
		m, open := play(t, s, ctx, us[0], "pvp")
		if open || m.ID == ms[0].ID || m.Status != StatusMatching || !r.waits(us[0], 0) {
			t.Errorf("%s: back again with nobody there, they got %s, open %v", name, m.Status, open)
		}

		// Just under the limit is still there.
		_, ms = waiting(SearchLeft - 5*time.Second)
		if m, _ := play(t, s, ctx, newPlayer(t, s, ctx), "pvp"); m.ID != ms[0].ID {
			t.Errorf("%s: a player who waited just under two minutes wasn't found", name)
		}

		// However many have left, they don't hide the one who is there.
		_, ms = waiting(append(slices.Repeat([]time.Duration{time.Hour}, 25), time.Second)...)
		if m, _ := play(t, s, ctx, newPlayer(t, s, ctx), "pvp"); m.ID != ms[25].ID {
			t.Errorf("%s: 25 players who left hide the one who is there", name)
		}
	}
}

// A search can be older than the reset of the player who joins it. The match is
// new all the same.
func TestJoiningAnOldSearch(t *testing.T) {
	off, ctx := testService(t)
	s, _ := queued(during(off, 1, 4))
	a, b := started(t, s, ctx, 3000), started(t, s, ctx, 3000)
	dbExec(t, s, `UPDATE user_seasons SET placed = 5, chosen_at = now() - interval '1 second' * CASE user_id WHEN $1 THEN 900 ELSE 30 END WHERE user_id IN ($1, $2)`, a.ID, b.ID)
	search, _ := play(t, s, ctx, a, "pvp")
	dbExec(t, s, `UPDATE matches SET created_at = now() - interval '90 seconds' WHERE id = $1`, search.ID)

	m, _ := play(t, s, ctx, b, "pvp")
	if m.ID != search.ID || m.Status != StatusLineup {
		t.Fatalf("the joiner got %s, %s", m.ID, m.Status)
	}
	for _, u := range []store.User{a, b} {
		if st := must(s.StakesFor(ctx, m, u)); st == nil || *st != (Stakes{Win: 30, Loss: -30}) {
			t.Errorf("stakes %+v, want 30 either way", st)
		}
		if again, open := play(t, s, ctx, u, "bot"); !open || again.ID != m.ID {
			t.Error("a player in the match could start another")
		}
	}
	if n := must(s.Store.MetSince(ctx, a.ID, b.ID, time.Now().Add(-MeetingWindow))); n != 1 {
		t.Errorf("%d meetings today, want 1", n)
	}
	over(t, s, ctx, m, "away")
	if x, y := userNow(t, s, ctx, a).Trophies-a.Trophies, userNow(t, s, ctx, b).Trophies-b.Trophies; x != -30 || y != 30 {
		t.Errorf("the match moved %+d and %+d, want -30 and +30", x, y)
	}
}

func TestAbandonedSearch(t *testing.T) {
	off, ctx := testService(t)
	s, r := queued(during(off, 1, 4))
	lost := func() (store.User, store.MatchRow) {
		r.empty()
		u := newPlayer(t, s, ctx)
		m, _ := play(t, s, ctx, u, "pvp")
		dbExec(t, s, `UPDATE matches SET created_at = now() - interval '1 hour' WHERE id = $1`, m.ID)
		r.empty()
		return u, reload(t, s, m.ID)
	}

	u, _ := lost()
	m, open := play(t, s, ctx, u, "pvp")
	if open || m.Status != StatusMatching || !r.waits(u, 0) || time.Since(m.CreatedAt) > time.Minute || unfinished(t, s, u) != 1 {
		t.Errorf("a new search: %s, open %v, %d unfinished", m.Status, open, unfinished(t, s, u))
	}
	if again, open := play(t, s, ctx, u, "pvp"); !open || again.ID != m.ID {
		t.Error("a search under way was started again")
	}
	// It still finds another player.
	if got, _ := play(t, s, ctx, newPlayer(t, s, ctx), "pvp"); got.ID != m.ID || got.Status != StatusLineup {
		t.Errorf("the next player got %s", got.Status)
	}

	u, was := lost()
	if m, open = play(t, s, ctx, u, "bot"); !open || m.ID != was.ID || !m.IsBot || m.Status != StatusLineup {
		t.Errorf("asking for a bot gives %+v, open %v", m, open)
	}
	if l, team := sideOf(t, s, ctx, m.ID, "bot"); l == nil || len(team) != 7 {
		t.Error("the bot has no team")
	}

	// Opening the old page ends the search too, but only for its own player.
	u, was = lost()
	if m := must(s.FallbackBotIfNeeded(ctx, was, newPlayer(t, s, ctx))); m.Status != StatusMatching {
		t.Errorf("a stranger turned the search into %s", m.Status)
	}
	if m := must(s.FallbackBotIfNeeded(ctx, was, u)); !m.IsBot || m.Status != StatusLineup {
		t.Errorf("the old page still shows %s", m.Status)
	}
}

func TestSamePairThreeTimes(t *testing.T) {
	off, ctx := testService(t)
	s, r := queued(during(off, 1, 4))
	pair := func() (a, b store.User) { return newPlayer(t, s, ctx), newPlayer(t, s, ctx) }
	met := func(a, b store.User, hours float64) {
		id := between(t, s, ctx, a, b, ModeRanked, 1)
		dbExec(t, s, `UPDATE matches SET status = 'COMPLETE', created_at = now() - $2 * interval '1 hour' WHERE id = $1`, id, hours)
	}
	meet := func(a, b store.User) (store.MatchRow, store.MatchRow) {
		r.empty()
		x, _ := play(t, s, ctx, a, "pvp")
		y, _ := play(t, s, ctx, b, "pvp")
		return x, y
	}

	a, b := pair()
	met(a, b, 1)
	met(b, a, 5)
	met(a, b, 25)
	between(t, s, ctx, a, b, ModeFriendly, 1)
	x, y := meet(a, b)
	if x.ID != y.ID {
		t.Fatal("two matches in 24 hours are enough to keep players apart")
	}
	over(t, s, ctx, y, "home") // the third
	x, y = meet(a, b)
	if x.ID == y.ID || x.Status != StatusMatching || y.Status != StatusMatching {
		t.Fatalf("a fourth match within 24 hours: %s and %s", x.Status, y.Status)
	}
	// Someone else still finds the one who has waited longest.
	c := newPlayer(t, s, ctx)
	r.waits(a, 10*time.Second)
	if m, _ := play(t, s, ctx, c, "pvp"); m.ID != x.ID {
		t.Error("a player who was refused has left the queue")
	}
	r.waits(b, 21*time.Second)
	if m := must(s.FallbackBotIfNeeded(ctx, y, b)); !m.IsBot {
		t.Errorf("after 20 seconds: %s, want a bot", m.Status)
	}
}

func TestQueueSkipsPlayersWhoOweAChoice(t *testing.T) {
	off, ctx := testService(t)
	before, r := queued(off)
	s := during(off, 1, 1)
	s.Q = before.Q
	late := veteran(t, off, ctx)
	u := at(t, s, ctx, newPlayer(t, s, ctx), late.Trophies)
	if _, _, err := before.CreatePvPMatch(ctx, late); err != nil {
		t.Fatal(err)
	}
	if m, _ := play(t, s, ctx, u, "pvp"); m.Status != StatusMatching || m.HomeUserID != u.ID {
		t.Errorf("paired with someone who has to choose: %s", m.Status)
	}
	if !r.waits(late, 0) {
		t.Error("they lost their place")
	}
}

// One player joins a search at the moment it turns into a bot match.
func TestFoundWhileGivingUp(t *testing.T) {
	off, ctx := testService(t)
	for name, base := range map[string]*Service{"season": during(off, 1, 4), "no season": off} {
		s, r := queued(base)
		joined := 0
		for range 40 {
			r.empty()
			a, b := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
			m, _ := play(t, s, ctx, a, "pvp")
			r.waits(a, time.Minute)
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				time.Sleep(time.Duration(rand.Intn(12)) * time.Millisecond)
				if _, _, err := s.CreatePvPMatch(ctx, b); err != nil {
					t.Error(err)
				}
			}()
			go func() {
				defer wg.Done()
				if _, err := s.FallbackBotIfNeeded(ctx, m, a); err != nil {
					t.Error(err)
				}
			}()
			wg.Wait()
			m = reload(t, s, m.ID)
			if m.IsBot == (m.AwayUserID != nil) || m.Status != StatusLineup {
				t.Fatalf("%s: a bot match %v with second player %v, %s", name, m.IsBot, m.AwayUserID, m.Status)
			}
			if x, y := unfinished(t, s, a), unfinished(t, s, b); x != 1 || y != 1 {
				t.Fatalf("%s: %d and %d matches, want one each", name, x, y)
			}
			if l, _ := sideOf(t, s, ctx, m.ID, "bot"); (l != nil) != m.IsBot {
				t.Fatalf("%s: a bot's team %v in a bot match %v", name, l != nil, m.IsBot)
			}
			if !m.IsBot {
				joined++
			}
		}
		t.Logf("%s: %d of 40 found each other", name, joined)
	}
}

// Two players who press Play together each have one match that can go on.
func TestSearchingTogether(t *testing.T) {
	off, ctx := testService(t)
	for name, base := range map[string]*Service{"season": during(off, 1, 4), "no season": off} {
		s, r := queued(base)
		for range 20 {
			r.empty()
			us := []store.User{newPlayer(t, s, ctx), newPlayer(t, s, ctx)}
			ids := make([]uuid.UUID, 2)
			var wg sync.WaitGroup
			for i, u := range us {
				wg.Add(1)
				go func() {
					defer wg.Done()
					m, _, err := s.CreatePvPMatch(ctx, u)
					if err != nil {
						t.Error(err)
					}
					ids[i] = m.ID
				}()
			}
			wg.Wait()
			for i, u := range us {
				r.waits(u, time.Minute)
				if m := must(s.FallbackBotIfNeeded(ctx, reload(t, s, ids[i]), u)); m.ID != ids[i] || m.Status != StatusLineup {
					t.Fatalf("%s: a player waits on a match that is %s", name, m.Status)
				}
				if n := unfinished(t, s, u); n != 1 {
					t.Fatalf("%s: a player has %d matches", name, n)
				}
			}
		}
	}
}
