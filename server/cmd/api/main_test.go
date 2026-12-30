package main

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Shutdown waits for a pass of the overdue job that is still running, so
// the database isn't closed under it.
func TestEveryWaitsForTheRunningPass(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, finish := make(chan struct{}), make(chan struct{})
	var once sync.Once
	done := every(ctx, time.Millisecond, func(context.Context) {
		once.Do(func() { close(started); <-finish })
	})
	<-started
	cancel()
	select {
	case <-done:
		t.Fatal("done before the running pass returned")
	case <-time.After(30 * time.Millisecond):
	}
	close(finish)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("done never closed")
	}
}

// A pass runs step by step, then nothing happens until the rest is over.
func TestThenRest(t *testing.T) {
	steps := 0
	run := thenRest(40*time.Millisecond, func(context.Context) bool { steps++; return steps%3 == 0 })
	for range 10 {
		run(context.Background())
	}
	if steps != 3 {
		t.Fatalf("%d steps before the rest, want 3", steps)
	}
	time.Sleep(50 * time.Millisecond)
	for range 10 {
		run(context.Background())
	}
	if steps != 6 {
		t.Fatalf("%d steps after the rest, want 6", steps)
	}
}
