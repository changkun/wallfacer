// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"testing"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// newHandler returns the board of a workspace with these folders and tasks: when
// the test ends it stops the runner, closes the board
// and waits for what runs in the background, so none of them writes to a
// directory the test's cleanup has removed. Such a write would create the
// directory again and leave it under TMPDIR.
func newHandler(t testing.TB, s *store.Store, r runner.Interface, configDir string, workspaces []string, reg *metrics.Registry) *Board {
	t.Helper()
	return openTestBoard(t, NewHandler(core.New(workspacetest.One(t, configDir, s, workspaces...), r, configDir, reg)), workspacetest.ID)
}

// newHandlerAsking is newHandler with agents for the chats.
func newHandlerAsking(t testing.TB, s *store.Store, r runner.Interface, configDir string, workspaces []string, agents executor.Backend) *Board {
	t.Helper()
	return openTestBoard(t, NewHandler(core.New(answeredBy(workspacetest.One(t, configDir, s, workspaces...), agents), r, configDir, nil)), workspacetest.ID)
}

// answeredBy has the agents of the workspaces be those of a test.
func answeredBy(m *workspace.Manager, agents executor.Backend) *workspace.Manager {
	m.Code = computer.With(agents, "", "")
	return m
}

// openTestBoard returns the board of a workspace, which stays open until the test
// ends.
func openTestBoard(t testing.TB, h *Handler, workspace string) *Board {
	t.Helper()
	if r, ok := h.Runner.(*runner.Runner); ok && r.WorktreesDir() == "" {
		t.Fatal("the runner has no folder for worktrees and would write into that of the package")
	}
	b, leave, err := h.OpenBoard(workspace)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if r, ok := h.Runner.(*runner.Runner); ok {
			r.Shutdown()
		}
		leave()
		h.Close()
		testwait.For(t, func() bool { return len(h.PendingBackground()) == 0 })
	})
	return &Board{Board: b, api: h}
}

// newRunner returns a runner that has its working copies in a folder of the test.
func newRunner(t testing.TB, s *store.Store, cfg runner.RunnerConfig) *runner.Runner {
	t.Helper()
	cfg.WorktreesDir = t.TempDir()
	cfg.Code = computer.With(nil, cfg.WorktreesDir, "")
	return runner.NewRunner(s, cfg)
}
