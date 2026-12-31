// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestBackground_WaitsForWatchersAndGoroutines(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var stopped, ran atomic.Bool
	b.startWatcher(ctx, "watcher", watcher.Config{
		Action:   func(context.Context) {},
		Shutdown: func() { stopped.Store(true) },
	})
	release := make(chan struct{})
	b.GoBackground("work", func() {
		<-release
		ran.Store(true)
	})

	done := make(chan struct{})
	go func() {
		b.background.Wait()
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("the wait ended while a watcher and a goroutine were running")
	case <-time.After(20 * time.Millisecond):
	}
	cancel()
	close(release)
	testwait.Closed(t, done)
	if !stopped.Load() || !ran.Load() {
		t.Errorf("after the wait: watcher stopped = %v, goroutine ran = %v; want both", stopped.Load(), ran.Load())
	}

	b.startWatcher(t.Context(), "late", watcher.Config{Init: func(context.Context) { t.Error("a watcher started after the wait") }, Action: func(context.Context) {}})
	b.GoBackground("late", func() { t.Error("a goroutine started after the wait") })
}
