// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// newTestHandlerWithRegistry returns a board with a store in a temporary folder, a
// minimal runner, and a real registry of metrics whose counters a test reads.
func newTestHandlerWithRegistry(t *testing.T) (*Board, *metrics.Registry) {
	t.Helper()
	s, r := runnertest.Real(t)
	reg := metrics.NewRegistry()
	// Pre-register the counter so it appears in exposition even before any
	// increments occur.
	reg.Counter(
		"wallfacer_autoimplement_actions_total",
		"Total number of autonomous actions taken by autoimplement watchers, by watcher and outcome.",
	)
	return newBoardOf(t, s, r, t.TempDir(), nil, reg), reg
}

// newBoardOf returns the board of a workspace with these folders and tasks: when
// the test ends it stops the runner, closes the board
// and waits for what runs in the background, so none of them writes to a
// directory the test's cleanup has removed. Such a write would create the
// directory again and leave it under TMPDIR.
func newBoardOf(t testing.TB, s *store.Store, r runner.Interface, configDir string, workspaces []string, reg *metrics.Registry) *Board {
	t.Helper()
	return openTestBoard(t, New(workspacetest.One(t, configDir, s, workspaces...), computer.New(), r, configDir, reg), workspacetest.ID)
}

// openTestBoard returns the board of a workspace, which stays open until the test
// ends.
func openTestBoard(t testing.TB, a *App, workspace string) *Board {
	t.Helper()
	if r, ok := a.Runner.(*runner.Runner); ok && r.WorktreesDir() == "" {
		t.Fatal("the runner has no folder for worktrees and would write into that of the package")
	}
	b, leave, err := a.OpenBoard(workspace)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if r, ok := a.Runner.(*runner.Runner); ok {
			r.Shutdown()
		}
		leave()
		a.Close()
		testwait.For(t, func() bool { return len(a.PendingBackground()) == 0 })
	})
	return b
}

// newTestHandlerWithMockRunner returns a board whose store is in a temporary folder and
// whose runner is the mock, which a test sets up as it needs it.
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

	b := newBoardOf(t, s, mock, t.TempDir(), nil, nil)
	// What runs in the background writes events after the status that
	// a test waits for.
	t.Cleanup(b.background.Wait)
	return b, s
}

// showChecked has the agent of a task show that it has checked its work, without which no
// automation accepts it.
func showChecked(t *testing.T, b *Board, id uuid.UUID) {
	t.Helper()
	if err := b.Store.KeepEvidence(t.Context(), id, []evidence.Entry{{Says: "It parses", By: evidence.Output, Run: "tally parse", After: "ok"}}, nil); err != nil {
		t.Fatal(err)
	}
}

// newTestBoard returns the board of a workspace with an empty folder.
func newTestBoard(t *testing.T) *Board {
	t.Helper()
	s, r := runnertest.Real(t)
	return newBoardOf(t, s, r, t.TempDir(), []string{t.TempDir()}, nil)
}
