// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// slowCommits is a runner whose commits end when release is closed.
type slowCommits struct {
	*runnertest.MockRunner
	release <-chan struct{}
}

func (r *slowCommits) Commit(id uuid.UUID, session string) error {
	<-r.release
	return r.MockRunner.Commit(id, session)
}

// TestRunCommitTransition_KeepsTheTasksOpen lets the workspace of a task be idle
// for a long time while its commit runs. The workspace stays open, and the end of
// the commit is stored.
func TestRunCommitTransition_KeepsTheTasksOpen(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	m := &slowCommits{MockRunner: &runnertest.MockRunner{}, release: release}
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(workspacetest.One(t, t.TempDir(), s), m, t.TempDir(), nil)
	t.Cleanup(h.Close)
	b, leave, err := h.openBoard(workspacetest.ID)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	task, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 30})
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusCommitting); err != nil {
		t.Fatal(err)
	}
	worktreeDir := t.TempDir()
	_ = exec.Command("git", "init", worktreeDir).Run()
	_ = exec.Command("git", "-C", worktreeDir, "commit", "--allow-empty", "-m", "init").Run()
	_ = s.UpdateTaskWorktrees(ctx, task.ID, map[string]string{worktreeDir: worktreeDir}, "task/branch")

	b.runCommitTransition(s, task.ID, "session-1", store.TriggerUser)
	leave()
	h.closeIdle(time.Now().Add(time.Hour))
	if b.open.Err() != nil {
		t.Error("the workspace was closed while a commit ran")
	}
	close(release)
	waittest.For(t, testwait.Limit, func() bool {
		updated, err := s.GetTask(ctx, task.ID)
		return err == nil && updated.Status == store.TaskStatusDone
	})
	h.background.Wait()

	h.closeIdle(time.Now().Add(time.Hour))
	if b.open.Err() == nil {
		t.Error("the workspace is still open although nothing is left to do")
	}
}

// failOnWaitingBackend wraps a StorageBackend and fails SaveTask only when the
// task is being persisted in the waiting state. Lets a test make the
// commit-transition recovery (ForceUpdateTaskStatus(waiting)) fail while the
// committing seed and any later done/failed save still succeed.
type failOnWaitingBackend struct {
	store.StorageBackend
}

func (b *failOnWaitingBackend) SaveTask(t *store.Task) error {
	if t.Status == store.TaskStatusWaiting {
		return errInjectedWaiting
	}
	return b.StorageBackend.SaveTask(t)
}

var errInjectedWaiting = errInjected("injected save failure for waiting")

type errInjected string

func (e errInjected) Error() string { return string(e) }

// TestRunCommitTransition_MissingWorktreesAndFailedRecoveryDoesNotCommit is a
// regression test for a control-flow gap: when validateTaskWorktreesForCommit
// fails AND the recovery ForceUpdateTaskStatus(waiting) also fails, the code
// fell through to runner.Commit with known-missing worktrees, which (in the
// mock) returns nil and drove the task to done. With the fix it returns early
// and leaves the task in committing for the next reconcile.
func TestRunCommitTransition_MissingWorktreesAndFailedRecoveryDoesNotCommit(t *testing.T) {
	t.Parallel()
	m := &runnertest.MockRunner{}

	fsBackend, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatalf("NewFilesystemBackend: %v", err)
	}
	s, err := storetest.NewStore(t, &failOnWaitingBackend{StorageBackend: fsBackend})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	h := newHandler(t, s, m, t.TempDir(), nil, nil)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 30})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusCommitting); err != nil {
		t.Fatal(err)
	}
	// Point the worktree at a nonexistent path so validation fails (the mock
	// runner's EnsureTaskWorktrees returns it unchanged, so it stays missing).
	if err := s.UpdateTaskWorktrees(ctx, task.ID, map[string]string{"/repo": "/nonexistent-worktree-xyz"}, "task/branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	h.runCommitTransition(s, task.ID, "session-1", store.TriggerUser)

	// Let the goroutine run to completion. The fix returns early on the
	// double-failure path, so runner.Commit must never be called with the
	// known-missing worktrees. Without the fix, control falls through and
	// Commit is invoked.
	time.Sleep(300 * time.Millisecond)
	if calls := m.CommitCallsSnapshot(); len(calls) != 0 {
		t.Fatalf("Commit was called %d time(s) despite missing worktrees and failed recovery", len(calls))
	}
}
