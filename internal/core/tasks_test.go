// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// --- Auto-promoter dependency tests ---

// TestTryAutoPromote_SkipsBlockedTask verifies that the auto-promoter skips the
// lowest-position backlog task when its dependencies are not satisfied, and
// promotes the next eligible task instead.
func TestTryAutoPromote_SkipsBlockedTask(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	// The runner caps default parallel to 1; opt into more slots so the
	// promoter has room beyond the already-in-progress dep task.
	limit := "5"
	if err := envconfig.Update(b.EnvFile(), envconfig.Updates{MaxParallel: &limit}); err != nil {
		t.Fatalf("envconfig.Update: %v", err)
	}
	b.Runner = &runnertest.MockRunner{}
	b.cachedMaxParallel.Invalidate()
	b.autoimplement.Store(true)

	ctx := context.Background()
	// dep: already in_progress (simulating it was started earlier), so it is
	// not a backlog candidate. blocked's dependency on dep is unsatisfied because
	// dep is in_progress, not done.
	dep, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "dep"})
	_ = b.Store.UpdateTaskStatus(ctx, dep.ID, store.TaskStatusInProgress)

	// blocked: lowest position (0), but depends on dep (in_progress, not done).
	blocked, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "blocked"})
	_ = b.Store.UpdateTaskDependsOn(ctx, blocked.ID, []string{dep.ID.String()})

	_ = b.Store.UpdateTaskPosition(ctx, blocked.ID, 0)

	// eligible: higher position (1), no dependencies.
	eligible, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "eligible"})
	_ = b.Store.UpdateTaskPosition(ctx, eligible.ID, 1)

	b.tryAutoPromote(ctx)

	tasks := b.Store.ListTasks(ctx, false)
	statusOf := func(id interface{ String() string }) store.TaskStatus {
		for _, t := range tasks {
			if t.ID.String() == id.String() {
				return t.Status
			}
		}
		return store.TaskStatus("unknown")
	}

	if statusOf(blocked.ID) != store.TaskStatusBacklog {
		t.Errorf("expected blocked task to remain backlog, got %s", statusOf(blocked.ID))
	}
	// dep and eligible may or may not be promoted depending on position; verify eligible was promoted.
	eligibleStatus := statusOf(eligible.ID)
	if !hasStarted(eligibleStatus) {
		t.Errorf("expected eligible task to be in_progress, got %s", eligibleStatus)
	}
}

// hasStarted reports whether a task left the backlog. No agent is installed for
// these tests, so a task that started can have failed already.
func hasStarted(status store.TaskStatus) bool {
	return status == store.TaskStatusInProgress || status == store.TaskStatusFailed
}

// --- tryAutoSubmit tests ---

// waitingInWorktree makes a task whose agent is done, with a worktree that is up to date.
func waitingInWorktree(t *testing.T, b *Board) *store.Task {
	t.Helper()
	ctx := t.Context()
	repo := testrepo.New(t, "file.txt", "initial\n")
	wt := filepath.Join(t.TempDir(), "wt")
	spectest.Git(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")
	task, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = b.Store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = b.Store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")
	if err := b.Store.UpdateTaskResult(t.Context(), task.ID, "done", "sess", "end_turn", 1); err != nil {
		t.Fatal(err)
	}
	got, _ := b.Store.GetTask(ctx, task.ID)
	return got
}

// removeWorktrees deletes the folders in which the task works.
func removeWorktrees(t *testing.T, task *store.Task) {
	t.Helper()
	for _, wt := range task.WorktreePaths {
		if err := os.RemoveAll(wt); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTryAutoSubmit_LeavesTaskAlone changes one thing about a task that would be
// submitted, and expects it to stay where it is.
func TestTryAutoSubmit_LeavesTaskAlone(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*testing.T, *Board, *store.Task){
		"switched off by default": nil,
		"not waiting": func(t *testing.T, b *Board, task *store.Task) {
			_ = b.Store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusBacklog)
		},
		"cut off at the limit of an answer": func(t *testing.T, b *Board, task *store.Task) {
			_ = b.Store.UpdateTaskResult(t.Context(), task.ID, "half", "sess", "max_tokens", 1)
		},
		"its hooks are not allowed": func(t *testing.T, b *Board, task *store.Task) {
			_ = b.Store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress)
			_, _ = b.Store.HoldForHooks(t.Context(), task.ID, store.HeldHooks{Moment: hooks.Done, Folder: "/repo"})
		},
		"it syncs a branch": func(t *testing.T, b *Board, task *store.Task) {
			// Its agent was sure of all, but a person had to look, and has not said that it is right.
			made, err := b.Store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
				Prompt: "sync", Syncs: &store.Syncs{Commit: "abc", Onto: "refs/remotes/origin/main"}, Work: store.Work{Branch: task.BranchName, Worktrees: task.WorktreePaths},
			})
			if err != nil {
				t.Fatal(err)
			}
			_ = b.Store.UpdateTaskResult(t.Context(), made.ID, "done", "sess", "end_turn", 1)
			_ = b.Store.ForceUpdateTaskStatus(t.Context(), made.ID, store.TaskStatusWaiting)
			showChecked(t, b, made.ID)
			_ = b.Store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusBacklog)
			*task = *made
		},
		"worktree is gone": func(t *testing.T, _ *Board, task *store.Task) { removeWorktrees(t, task) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newTestBoard(t)
			task := waitingInWorktree(t, b)
			showChecked(t, b, task.ID)
			if change != nil {
				b.SetAutosubmit(true)
				change(t, b, task)
			}
			before, _ := b.Store.GetTask(t.Context(), task.ID)
			b.tryAutoSubmit(t.Context())
			if got, _ := b.Store.GetTask(t.Context(), task.ID); got.Status != before.Status {
				t.Errorf("status = %s, want %s as before", got.Status, before.Status)
			}
		})
	}
}

func TestTryAutoSubmit_ProcessesOnlyWaitingTasks(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	b.SetAutosubmit(true)
	ctx := context.Background()

	repo := testrepo.New(t, "file.txt", "initial\n")
	waitingWT := filepath.Join(t.TempDir(), "waiting-wt")
	spectest.Git(t, repo, "worktree", "add", "-b", "waiting-branch", waitingWT, "HEAD")

	doneWT := filepath.Join(t.TempDir(), "done-wt")
	spectest.Git(t, repo, "worktree", "add", "-b", "done-branch", doneWT, "HEAD")

	waitingTask, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified waiting task"})
	_ = b.Store.ForceUpdateTaskStatus(ctx, waitingTask.ID, store.TaskStatusWaiting)

	_ = b.Store.UpdateTaskWorktrees(ctx, waitingTask.ID, map[string]string{repo: waitingWT}, "waiting-branch")

	_ = b.Store.UpdateTaskResult(ctx, waitingTask.ID, "done", "", "end_turn", 1)
	showChecked(t, b, waitingTask.ID)

	doneTask, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified done task"})
	_ = b.Store.ForceUpdateTaskStatus(ctx, doneTask.ID, store.TaskStatusDone)

	_ = b.Store.UpdateTaskWorktrees(ctx, doneTask.ID, map[string]string{repo: doneWT}, "done-branch")

	_ = b.Store.UpdateTaskResult(ctx, doneTask.ID, "done", "", "end_turn", 1)
	showChecked(t, b, doneTask.ID)

	b.tryAutoSubmit(ctx)
	storetest.WaitDone(t, b.Store, waitingTask.ID)

	gotDone, _ := b.Store.GetTask(ctx, doneTask.ID)
	if gotDone.Status != store.TaskStatusDone {
		t.Fatalf("expected done task to remain done, got %s", gotDone.Status)
	}

	events, err := b.Store.GetEvents(ctx, doneTask.ID)
	if err != nil {
		t.Fatalf("GetEvents(done task): %v", err)
	}
	for _, event := range events {
		if event.EventType != store.EventTypeStateChange {
			continue
		}
		var data map[string]string
		if err := json.Unmarshal(event.Data, &data, jsonopt.Read); err != nil {
			t.Fatalf("json.Unmarshal(event data): %v", err)
		}
		if data["trigger"] == string(store.TriggerAutoSubmit) {
			t.Fatalf("done task should not receive auto-submit state changes: %#v", event.Data)
		}
	}
}

// TestTryAutoSubmit_SubmitsEligibleTaskNoSession verifies that a verified, up-to-date,
// conflict-free waiting task with no session lands and is done, and that a
// summary.json is written so the task appears in cost dashboards.
func TestTryAutoSubmit_SubmitsEligibleTaskNoSession(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	b.SetAutosubmit(true)
	ctx := context.Background()

	repo := testrepo.New(t, "file.txt", "initial\n")
	wt := filepath.Join(t.TempDir(), "wt")
	spectest.Git(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified task"})
	_ = b.Store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = b.Store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	_ = b.Store.UpdateTaskResult(ctx, task.ID, "done", "", "end_turn", 1)
	showChecked(t, b, task.ID)

	b.tryAutoSubmit(ctx)
	storetest.WaitDone(t, b.Store, task.ID)

	// summary.json must be present so the task shows up in ListSummaries / cost dashboards.
	summary, err := b.Store.LoadSummary(task.ID)
	if err != nil {
		t.Fatalf("LoadSummary: %v", err)
	}
	if summary == nil {
		t.Error("summary.json not written for no-session auto-submitted task")
	}
}

// TestTryAutoSubmit_CommitMessageFailureReturnsToWaiting verifies that when
// auto-submit's commit fails at message generation, the task returns to waiting
// for review with no placeholder commit merged. The board toggles stay enabled
// (the recovery opens only the transient auto-submit circuit breaker).
func TestTryAutoSubmit_CommitMessageFailureReturnsToWaiting(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	// No agent is installed here, so the commit message cannot be written.
	b.SetAutoimplement(true)
	b.SetAutosubmit(true)
	ctx := context.Background()

	repo := testrepo.New(t, "file.txt", "initial\n")
	wt := filepath.Join(t.TempDir(), "wt-autosubmit-fail")
	spectest.Git(t, repo, "worktree", "add", "-b", "task-autosubmit-fail", wt, "HEAD")
	if err := os.WriteFile(filepath.Join(wt, "feature.txt"), []byte("new work\n"), 0644); err != nil {
		t.Fatal(err)
	}

	task, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified task"})
	_ = b.Store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = b.Store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-autosubmit-fail")

	showChecked(t, b, task.ID)

	if err := b.Store.UpdateTaskResult(t.Context(), task.ID, "done", "sess-autosubmit-fail", "end_turn", 1); err != nil {
		t.Fatal(err)
	}

	b.tryAutoSubmit(ctx)

	storetest.WaitReturned(t, b.Store, task.ID)

	got, _ := b.Store.GetTask(ctx, task.ID)
	if got == nil || got.Status != store.TaskStatusWaiting {
		t.Fatalf("expected task to return to waiting, got %v", got.Status)
	}
	if got := spectest.Git(t, repo, "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatalf("expected no placeholder commit to land, got %s commits", got)
	}
	if !b.AutoimplementEnabled() || !b.AutosubmitEnabled() {
		t.Fatal("expected board toggles to remain enabled (only the circuit breaker opens)")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// ScheduledAt — tryAutoPromote integration tests
// ─────────────────────────────────────────────────────────────────────────────

// TestTryAutoPromote_SkipsFutureButPromotesUnscheduled verifies that when a
// future-scheduled task and an unscheduled task both exist in the backlog, only
// the unscheduled one is promoted.
func TestTryAutoPromote_SkipsFutureButPromotesUnscheduled(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	b.autoimplement.Store(true)

	ctx := context.Background()

	// Future-scheduled task at lower position (higher priority by default).
	scheduled, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "future scheduled"})
	_ = b.Store.UpdateTaskPosition(ctx, scheduled.ID, 0)

	future := time.Now().Add(1 * time.Hour)
	if err := b.Store.EditTask(ctx, scheduled.ID, store.TaskEdit{Schedule: &store.Schedule{At: &future}}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// Unscheduled task at higher position (lower priority).
	unscheduled, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "unscheduled"})
	_ = b.Store.UpdateTaskPosition(ctx, unscheduled.ID, 1)

	b.tryAutoPromote(ctx)

	scheduledGot, _ := b.Store.GetTask(ctx, scheduled.ID)
	unscheduledGot, _ := b.Store.GetTask(ctx, unscheduled.ID)

	if scheduledGot.Status != store.TaskStatusBacklog {
		t.Errorf("future-scheduled task should remain backlog, got %s", scheduledGot.Status)
	}
	if !hasStarted(unscheduledGot.Status) {
		t.Errorf("unscheduled task should be promoted, got %s", unscheduledGot.Status)
	}
}
