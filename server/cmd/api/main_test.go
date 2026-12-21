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
