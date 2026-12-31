// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// newHandler returns the board of a workspace with these folders and tasks: when
// the test ends it stops the runner, closes the board
// and waits for the handler's own goroutines, so none of them writes to a
// directory the test's cleanup has removed. Such a write would create the
// directory again and leave it under TMPDIR.
func newHandler(t testing.TB, s *store.Store, r runner.Interface, configDir string, workspaces []string, reg *metrics.Registry) *Board {
	t.Helper()
	return openTestBoard(t, NewHandler(workspacetest.One(t, configDir, s, workspaces...), r, configDir, reg), workspacetest.ID)
}

// openTestBoard returns the board of a workspace, which stays open until the test
// ends.
func openTestBoard(t testing.TB, h *Handler, workspace string) *Board {
	t.Helper()
	if r, ok := h.runner.(*runner.Runner); ok && r.WorktreesDir() == "" {
		t.Fatal("the runner has no folder for worktrees and would write into that of the package")
	}
	b, leave, err := h.openBoard(workspace)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if r, ok := h.runner.(*runner.Runner); ok {
			r.Shutdown()
		}
		leave()
		h.Close()
		testwait.For(t, func() bool { return len(h.PendingBackground()) == 0 })
	})
	return b
}

// newTestHandlerWithMockRunner creates a Handler backed by a temp-dir store and
// a MockRunner (not a real Runner), so individual fields can be
// configured per-test.
func newTestHandlerWithMockRunner(t *testing.T, mock *runnertest.MockRunner) (*Board, *store.Store) {
	t.Helper()
	// t.TempDir registers its removal first, so it runs after the compaction
	// wait below (cleanups run last-in first-out), and it fails the test if
	// the directory cannot be removed rather than leaving it under TMPDIR.
	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}
	// Wait for any background compaction before the store dir is removed.
	t.Cleanup(s.WaitCompaction)

	h := newHandler(t, s, mock, t.TempDir(), nil, nil)
	// What the handler does in the background writes events after the status that
	// a test waits for.
	t.Cleanup(h.background.Wait)
	return h, s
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
