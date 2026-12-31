// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestAutoSubmitter_SettleDelayDefersTrigger verifies that the auto-submitter
// waits constants.WatcherSettleDelay after a wake signal before committing, giving the UI
// time to render the "waiting" state.
func TestAutoSubmitter_SettleDelayDefersTrigger(t *testing.T) {
	orig := constants.WatcherSettleDelay
	constants.WatcherSettleDelay = 300 * time.Millisecond
	t.Cleanup(func() { constants.WatcherSettleDelay = orig })

	b := newTestBoard(t)
	b.SetAutosubmit(true)
	ctx := t.Context()

	// Create a waiting task that qualifies for auto-submit: has worktrees, is up to date, and
	// has no conflicts.
	repo := testrepo.New(t, "file.txt", "initial\n")
	wt := filepath.Join(t.TempDir(), "wt")
	spectest.Git(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = b.Store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = b.Store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")
	if err := b.Store.UpdateTaskResult(t.Context(), task.ID, "done", "sess", "end_turn", 1); err != nil {
		t.Fatal(err)
	}
	showChecked(t, b, task.ID)

	b.startAutoSubmitter(ctx)

	// Send wake signals repeatedly so at least one arrives after the
	// goroutine has subscribed (avoids race on slow CI).
	var wakes sync.WaitGroup
	wakes.Go(func() {
		for i := range 20 {
			time.Sleep(25 * time.Millisecond)
			_ = b.Store.UpdateTaskTitle(ctx, task.ID, fmt.Sprintf("trigger wake %d", i))
		}
	})
	t.Cleanup(wakes.Wait) // the writes end before the store directory is removed

	// During the settle delay the task must remain in waiting.
	time.Sleep(50 * time.Millisecond)
	got, _ := b.Store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusWaiting {
		t.Fatalf("task should still be waiting during settle delay, got %s", got.Status)
	}

	// Poll until auto-submit transitions the task out of waiting.
	testwait.For(t, func() bool {
		got, _ := b.Store.GetTask(ctx, task.ID)
		return got.Status != store.TaskStatusWaiting
	})
}

// TestTryAutoPromote_PromotesMultipleTasks verifies that a single call to
// tryAutoPromote promotes all eligible backlog tasks up to the concurrency
// limit, rather than only promoting one task per watcher cycle.
//
// This is a regression test for the bug where tryAutoPromote's Phase1 returned
// only a single best candidate, causing the promoter to advance one task per
// 60-second tick even when multiple slots were available.
func TestTryAutoPromote_PromotesMultipleTasks(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	// The runner caps default parallel to 1 to avoid claude/codex state
	// races; opt into a higher limit so this test exercises the
	// promote-up-to-N path independently of that cap.
	limit := "5"
	if err := envconfig.Update(b.EnvFile(), envconfig.Updates{MaxParallel: &limit}); err != nil {
		t.Fatalf("envconfig.Update: %v", err)
	}
	b.Runner = &runnertest.MockRunner{}
	b.cachedMaxParallel.Invalidate()
	b.SetAutoimplement(true)

	ctx := context.Background()

	// Create 3 backlog tasks.
	var taskIDs []uuid.UUID
	for i := range 3 {
		task, err := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
			Prompt: fmt.Sprintf("task %d", i),
		})
		if err != nil {
			t.Fatalf("CreateTask[%d]: %v", i, err)
		}
		taskIDs = append(taskIDs, task.ID)
	}

	// Default max concurrent is 5, so all 3 should be promoted in one call.
	b.tryAutoPromote(ctx)

	for i, id := range taskIDs {
		got, err := b.Store.GetTask(ctx, id)
		if err != nil {
			t.Fatalf("GetTask[%d]: %v", i, err)
		}
		if !hasStarted(got.Status) {
			t.Errorf("task[%d] status = %q, want in_progress — tryAutoPromote must promote all eligible tasks in one pass", i, got.Status)
		}
	}
}

func TestAutoPromoter_SkipsLockedTask(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	b.SetAutoimplement(true)

	ctx := context.Background()

	task, err := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "locked task"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Pin the agent session thread to this task and mark it busy (in-flight turn).
	tm := b.Chats.Sessions()
	chat, err := tm.Create("", "", agentsession.ResumeInfo{FocusedTask: task.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	turn, begun := b.Chats.Begin(chat.ID)
	if !begun {
		t.Fatal("the session is busy")
	}
	defer turn.End()

	// tryAutoPromote must skip the locked task even though there is capacity.
	b.tryAutoPromote(ctx)

	got, err := b.Store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("task status = %q, want backlog — locked task must not be promoted", got.Status)
	}
}
