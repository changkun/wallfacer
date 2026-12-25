// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// newHandler is NewHandler for tests: when the test ends it stops the runner
// and waits for the handler's own goroutines, so none of them writes to a
// directory the test's cleanup has removed. Such a write would create the
// directory again and leave it under TMPDIR.
func newHandler(t testing.TB, s *store.Store, r runner.Interface, configDir string, workspaces []string, reg *metrics.Registry) *Board {
	t.Helper()
	h := NewHandler(s, r, configDir, workspaces, reg).Board()
	t.Cleanup(func() {
		if rr, ok := r.(*runner.Runner); ok {
			rr.Shutdown()
		}
		h.background.Wait()
	})
	return h
}

func TestBackground_WaitsForWatchersAndGoroutines(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var stopped, ran atomic.Bool
	h.startWatcher(ctx, "watcher", watcher.Config{
		Action:   func(context.Context) {},
		Shutdown: func() { stopped.Store(true) },
	})
	release := make(chan struct{})
	h.goBackground("work", func() {
		<-release
		ran.Store(true)
	})

	done := make(chan struct{})
	go func() {
		h.background.Wait()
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

	h.startWatcher(t.Context(), "late", watcher.Config{Init: func(context.Context) { t.Error("a watcher started after the wait") }, Action: func(context.Context) {}})
	h.goBackground("late", func() { t.Error("a goroutine started after the wait") })
}
