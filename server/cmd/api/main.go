package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sudhanshushekhar/cricket-card-game/internal/httpapi"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/matchmaking"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	dbURL := env("DATABASE_URL", "postgres://cricket:cricket@localhost:5432/cricket?sslmode=disable")
	redisURL := env("REDIS_URL", "redis://localhost:6379")
	addr := env("HTTP_ADDR", ":8000")
	secret := env("JWT_SECRET", "dev-cricket-secret-change-me")

	calendar, err := season.FromBuild()
	if err != nil {
		log.Fatal(err)
	}
	st, err := waitStore(ctx, dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	st.Season = calendar

	// Apply every migration in name order. Each file is written to be re-runnable.
	migs, _ := filepath.Glob(filepath.Join(findRoot(), "migrations", "*.sql"))
	sort.Strings(migs)
	for _, mig := range migs {
		if err := st.Migrate(ctx, mig); err != nil {
			log.Fatalf("migrate %s: %v", filepath.Base(mig), err)
		}
	}
	if err := st.Seed(ctx); err != nil {
		log.Fatal("seed:", err)
	}
	writePlayersJSON()

	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("redis not ready: %v (leaderboard/pvp degraded)", err)
	}
	q := matchmaking.New(rdb)
	if users, err := st.AllUsers(ctx); err == nil {
		scores := map[string]int{}
		for _, u := range users {
			scores[u.ID.String()] = u.Trophies
		}
		_ = q.RebuildLB(ctx, scores)
	}

	api := httpapi.New(st, q, rdb, secret)
	if n, err := api.Match.NormalizeRanks(ctx); err != nil {
		log.Printf("normalize ranks: %v", err)
	} else if n > 0 {
		log.Printf("normalize ranks: updated %d players", n)
	}
	n, err := api.Match.TopUpTeams(ctx)
	if err != nil {
		log.Printf("top up teams: %v", err)
	}
	if n > 0 {
		log.Printf("top up teams: gave %d cards to players short of a team", n)
	}
	dueDone := every(ctx, 2*time.Second, func(ctx context.Context) { resolveDue(ctx, st, api.Match) })
	srv := &http.Server{Addr: addr, Handler: api.Router()}
	go func() {
		log.Printf("api listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	// Matches without a sheet for the Stats page, 2 a second so that a small
	// server doesn't notice, then again every hour.
	filler := api.Match.NewSheetFiller()
	sheetsDone := every(ctx, time.Second, thenRest(time.Hour, func(ctx context.Context) bool { return filler.Step(ctx, 2) }))
	<-ctx.Done()
	shctx, c2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer c2()
	_ = srv.Shutdown(shctx)
	// Let a pass of the overdue job that is still playing finish before the
	// database closes under it, and the sheet being saved.
	late := time.After(10 * time.Second)
	for name, done := range map[string]<-chan struct{}{"overdue": dueDone, "match sheets": sheetsDone} {
		select {
		case <-done:
		case <-late:
			log.Printf("%s job still running at shutdown", name)
			return
		}
	}
}

// every runs fn every d until ctx ends. The returned channel closes once
// the pass that was running when ctx ended has returned.
func every(ctx context.Context, d time.Duration, fn func(context.Context)) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				fn(ctx)
			}
		}
	}()
	return done
}

// thenRest makes a job of many steps out of step, which reports the end of a
// pass. After one, nothing runs until the rest is over.
func thenRest(rest time.Duration, step func(context.Context) (done bool)) func(context.Context) {
	var until time.Time
	return func(ctx context.Context) {
		if time.Now().After(until) && step(ctx) {
			until = time.Now().Add(rest)
		}
	}
}

// resolveDue acts once for matches played on calls whose call, break or
// Super Over pick is past its deadline.
func resolveDue(ctx context.Context, st *store.Store, svc *match.Service) {
	ms, err := st.MatchesDue(ctx, time.Now(), 50)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("matches due: %v", err)
		}
		return
	}
	for _, m := range ms {
		if ctx.Err() != nil {
			return
		}
		if err := svc.ResolveDue(ctx, m); err != nil {
			log.Printf("match %s: overdue: %v", m.ID, err)
		}
	}
}

func waitStore(ctx context.Context, url string) (*store.Store, error) {
	var last error
	for i := 0; i < 30; i++ {
		st, err := store.Connect(ctx, url)
		if err == nil {
			return st, nil
		}
		last = err
		time.Sleep(time.Second)
	}
	return nil, last
}

func writePlayersJSON() {
	root := findRoot()
	path := filepath.Join(root, "seed", "players.json")
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	all := seedcatalog.All()
	b, _ := json.MarshalIndent(all, "", "  ")
	_ = os.WriteFile(path, b, 0644)
}

func findRoot() string {
	if _, err := os.Stat("migrations/001_init.sql"); err == nil {
		return "."
	}
	if _, err := os.Stat("server/migrations/001_init.sql"); err == nil {
		return "server"
	}
	wd, _ := os.Getwd()
	return wd
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
