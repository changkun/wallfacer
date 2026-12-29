// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestTryAutoTest_Phase2StoreError_OpensOnlyAutoTestBreaker verifies that a
// store write failure inside tryAutoTest's Phase2 loop (e.g. UpdateTaskTestRun
// or UpdateTaskStatus) uses recordFailure on the "auto-test" breaker rather
// than the switches, so global autoimplement remains enabled and no other
// watcher breakers are affected.
func TestTryAutoTest_Phase2StoreError_OpensOnlyAutoTestBreaker(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutotest(true)

	ctx := context.Background()

	// Create a real git repo so Phase1's CommitsBehind check returns 0 (not behind).
	repo := setupRepo(t)

	// Create and advance the task to waiting status.
	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "auto-test candidate"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("UpdateTaskStatus waiting: %v", err)
	}
	// Set worktree paths so Phase1 finds the task as an eligible candidate.
	if err := h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: repo}, "task-branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	// Make the task directory read-only so Phase2 store writes fail.
	taskDir := filepath.Join(h.store.DataDir(), task.ID.String())
	makeReadOnlyDir(t, taskDir)

	h.tryAutoTest(ctx)

	// Global automation must NOT be paused — a transient store error must only
	// open the per-watcher breaker, not the global autoimplement toggle.
	if !h.AutoimplementEnabled() {
		t.Error("AutoimplementEnabled() = false after store error in tryAutoTest; expected true")
	}
	if !h.breakers["auto-test"].isOpen() {
		t.Error("expected auto-test breaker to be open after store write failure in Phase2")
	}
	if h.breakers["auto-promote"].isOpen() {
		t.Error("auto-promote breaker must remain closed after auto-test store error")
	}
	if h.breakers["auto-submit"].isOpen() {
		t.Error("auto-submit breaker must remain closed after auto-test store error")
	}
}

// TestAutoTester_SettleDelayDefersTrigger verifies that the auto-tester pauses
// for constants.WatcherSettleDelay after receiving a wake signal before acting. This
// ensures the SSE event for the intermediate "waiting" state reaches the
// browser and is rendered before the watcher transitions the task back.
func TestAutoTester_SettleDelayDefersTrigger(t *testing.T) {
	// Lower the settle delay for the test so it runs quickly.
	orig := constants.WatcherSettleDelay
	constants.WatcherSettleDelay = 300 * time.Millisecond
	t.Cleanup(func() { constants.WatcherSettleDelay = orig })

	h := newTestHandler(t)
	h.SetAutotest(true)
	ctx := t.Context()

	// Create a waiting task with a worktree so it would be eligible for
	// auto-test once the watcher runs.
	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	// Start the watcher. The goroutine subscribes to the store wake channel
	// asynchronously, so we must ensure it is subscribed before we trigger.
	h.StartAutoTester(ctx)

	// Send wake signals repeatedly so at least one arrives after the
	// goroutine has subscribed. On fast machines the first signal lands;
	// on slow CI the retry ensures delivery without a fragile sleep.
	var wakes sync.WaitGroup
	wakes.Go(func() {
		for i := range 20 {
			time.Sleep(25 * time.Millisecond)
			_ = h.store.UpdateTaskTitle(ctx, task.ID, fmt.Sprintf("trigger wake %d", i))
		}
	})
	t.Cleanup(wakes.Wait) // the writes end before the store directory is removed

	// During the settle delay (300ms) the task should remain in waiting
	// even after the first wake signal.
	time.Sleep(50 * time.Millisecond)
	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusWaiting {
		t.Fatalf("task should still be waiting during settle delay, got %s", got.Status)
	}

	// Poll until the watcher transitions the task out of waiting.
	// In the test environment no agent is installed, so the
	// task may end up in "failed" — the important thing is it left "waiting".
	waittest.For(t, testwait.Limit, func() bool {
		got, _ := h.store.GetTask(ctx, task.ID)
		return got.Status != store.TaskStatusWaiting
	})
}

// TestAutoSubmitter_SettleDelayDefersTrigger verifies that the auto-submitter
// waits constants.WatcherSettleDelay after a wake signal before committing, giving the UI
// time to render the "waiting" state.
func TestAutoSubmitter_SettleDelayDefersTrigger(t *testing.T) {
	orig := constants.WatcherSettleDelay
	constants.WatcherSettleDelay = 300 * time.Millisecond
	t.Cleanup(func() { constants.WatcherSettleDelay = orig })

	h := newTestHandler(t)
	h.SetAutosubmit(true)
	ctx := t.Context()

	// Create a waiting task that qualifies for auto-submit: has worktrees,
	// passing test result, up to date, no conflicts.
	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")
	_ = h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass")
	showChecked(t, h, task.ID)

	h.StartAutoSubmitter(ctx)

	// Send wake signals repeatedly so at least one arrives after the
	// goroutine has subscribed (avoids race on slow CI).
	var wakes sync.WaitGroup
	wakes.Go(func() {
		for i := range 20 {
			time.Sleep(25 * time.Millisecond)
			_ = h.store.UpdateTaskTitle(ctx, task.ID, fmt.Sprintf("trigger wake %d", i))
		}
	})
	t.Cleanup(wakes.Wait) // the writes end before the store directory is removed

	// During the settle delay the task must remain in waiting.
	time.Sleep(50 * time.Millisecond)
	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusWaiting {
		t.Fatalf("task should still be waiting during settle delay, got %s", got.Status)
	}

	// Poll until auto-submit transitions the task out of waiting.
	waittest.For(t, testwait.Limit, func() bool {
		got, _ := h.store.GetTask(ctx, task.ID)
		return got.Status != store.TaskStatusWaiting
	})
}

// TestUpdateEnvConfig_InvalidatesParallelLimitCache verifies that calling
// UpdateEnvConfig with a new MaxParallelTasks value invalidates the in-process
// cache so that the next call to maxConcurrentTasks reflects the new limit.
func TestUpdateEnvConfig_InvalidatesParallelLimitCache(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

	// Prime the cache. Host mode caps parallelism to 1 when no explicit
	// WALLFACER_MAX_PARALLEL is set — the value is what matters for cache
	// invalidation, not the specific number.
	initial := h.maxConcurrentTasks()
	if initial < 1 {
		t.Fatalf("initial parallel cap should be positive; got %d", initial)
	}

	// Call UpdateEnvConfig to change max_parallel_tasks to 9.
	newLimit := 9
	body, _ := json.Marshal(map[string]any{"max_parallel_tasks": newLimit}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPut, "/api/env", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.UpdateEnvConfig(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("UpdateEnvConfig: want 204, got %d: %s", w.Code, w.Body.String())
	}

	// The cache should have been invalidated; the next call must return 9.
	got := h.maxConcurrentTasks()
	if got != newLimit {
		t.Fatalf("after UpdateEnvConfig: want %d, got %d", newLimit, got)
	}
}

// TestUpdateEnvConfig_InvalidatesTestParallelLimitCache mirrors the above for
// the test-parallel limit.
func TestUpdateEnvConfig_InvalidatesTestParallelLimitCache(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

	initial := h.maxTestConcurrentTasks()
	if initial != constants.DefaultMaxTestConcurrentTasks {
		t.Fatalf("initial: want %d, got %d", constants.DefaultMaxTestConcurrentTasks, initial)
	}

	newLimit := 6
	body, _ := json.Marshal(map[string]any{"max_test_parallel_tasks": newLimit}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPut, "/api/env", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.UpdateEnvConfig(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("UpdateEnvConfig: want 204, got %d: %s", w.Code, w.Body.String())
	}

	got := h.maxTestConcurrentTasks()
	if got != newLimit {
		t.Fatalf("after UpdateEnvConfig: want %d, got %d", newLimit, got)
	}
}

// TestTryAutoSubmit_SkipsTaskWithRecentFetchError verifies that a waiting task
// whose LastFetchErrorAt is within the 5-minute window is NOT selected for
// auto-submission, even when it has passed testing and its worktrees are up to date.
func TestTryAutoSubmit_SkipsTaskWithRecentFetchError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutosubmit(true)

	ctx := context.Background()

	// Use a real git repo WITH a remote so the stale-fetch guard applies.
	repo := setupRepo(t)
	origin := t.TempDir()
	gitRun(t, origin, "init", "--bare")
	gitRun(t, repo, "remote", "add", "origin", origin)
	gitRun(t, repo, "push", "-u", "origin", "main")

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "fetch-error guard test"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("ForceUpdateTaskStatus waiting: %v", err)
	}
	// Mark as passing verification.
	if err := h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass"); err != nil {
		t.Fatalf("UpdateTaskTestRun pass: %v", err)
	}
	// Set worktree paths so the task passes the worktree eligibility checks.
	if err := h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: repo}, "task-branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	// Simulate a recent git fetch failure on this task.
	if err := h.store.RecordFetchFailure(ctx, task.ID, "dial tcp: connection refused"); err != nil {
		t.Fatalf("RecordFetchFailure: %v", err)
	}

	showChecked(t, h, task.ID)
	h.tryAutoSubmit(ctx)

	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	// The stale-fetch guard must keep the task in waiting.
	if got.Status != store.TaskStatusWaiting {
		t.Errorf("expected task still waiting after stale fetch guard, got %s", got.Status)
	}
}

// TestTryAutoSubmit_LocalRepoIgnoresStaleFetchError verifies that a task on
// a local-only git repo (no origin remote) is auto-submitted even when
// LastFetchErrorAt is set. Before the fix, the stale-fetch guard blocked
// auto-submit regardless of whether the task had repos that actually needed
// remote checks.
func TestTryAutoSubmit_LocalRepoIgnoresStaleFetchError(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutosubmit(true)

	ctx := context.Background()

	// Local-only git repo: no origin remote configured.
	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "local repo stale fetch test"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("ForceUpdateTaskStatus waiting: %v", err)
	}
	if err := h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass"); err != nil {
		t.Fatalf("UpdateTaskTestRun pass: %v", err)
	}
	if err := h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	// Simulate a stale fetch failure (from before the HasOriginRemote fix).
	if err := h.store.RecordFetchFailure(ctx, task.ID, "fatal: 'origin' does not appear to be a git repository"); err != nil {
		t.Fatalf("RecordFetchFailure: %v", err)
	}

	showChecked(t, h, task.ID)
	h.tryAutoSubmit(ctx)
	// Local-only repos have no remote, so the stale-fetch guard must not apply.
	waitLanded(t, h.store, task.ID)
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
	h, envPath := newTestHandlerWithEnv(t)
	// The runner caps default parallel to 1 to avoid claude/codex state
	// races; opt into a higher limit so this test exercises the
	// promote-up-to-N path independently of that cap.
	limit := "5"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxParallel: &limit}); err != nil {
		t.Fatalf("envconfig.Update: %v", err)
	}
	h.runner = &runnertest.MockRunner{}
	h.cachedMaxParallel.Invalidate()
	h.SetAutoimplement(true)

	ctx := context.Background()

	// Create 3 backlog tasks.
	var taskIDs []uuid.UUID
	for i := range 3 {
		task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
			Prompt: fmt.Sprintf("task %d", i),
		})
		if err != nil {
			t.Fatalf("CreateTask[%d]: %v", i, err)
		}
		taskIDs = append(taskIDs, task.ID)
	}

	// Default max concurrent is 5, so all 3 should be promoted in one call.
	h.tryAutoPromote(ctx)

	for i, id := range taskIDs {
		got, err := h.store.GetTask(ctx, id)
		if err != nil {
			t.Fatalf("GetTask[%d]: %v", i, err)
		}
		if !hasStarted(got.Status) {
			t.Errorf("task[%d] status = %q, want in_progress — tryAutoPromote must promote all eligible tasks in one pass", i, got.Status)
		}
	}
}

// TestCheckAndSyncWaitingTasks_SkipsAlreadyPromotedTask verifies that the sync
// watcher does not trip its circuit breaker when another watcher (e.g. auto-test)
// has already promoted a waiting task to in_progress between the snapshot read
// and the status transition.
func TestCheckAndSyncWaitingTasks_SkipsAlreadyPromotedTask(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, nil)
	h.SetAutoimplement(true)
	ctx := context.Background()

	// Create a git repo with a remote so the sync watcher's fetch/behind checks apply.
	origin := t.TempDir()
	gitRun(t, origin, "init", "--bare")
	repo := setupRepo(t)
	gitRun(t, repo, "remote", "add", "origin", origin)
	gitRun(t, repo, "push", "-u", "origin", "main")

	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "sync race test"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	// Add a commit to main so the worktree is behind (sync watcher would want to sync).
	_ = os.WriteFile(filepath.Join(repo, "upstream.txt"), []byte("upstream\n"), 0644)
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "upstream commit")

	// Simulate another watcher promoting the task to in_progress before the
	// sync watcher's Phase 2 runs.
	_ = h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	// Run the sync watcher — it should see the task as in_progress under the
	// lock and skip it, NOT trip the circuit breaker.
	h.checkAndSyncWaitingTasks(ctx)

	// The auto-sync breaker must remain closed (healthy).
	if h.breakers["auto-sync"].isOpen() {
		t.Error("auto-sync circuit breaker should not have tripped for an already-promoted task")
	}
}

func TestAutoPromoter_SkipsLockedTask(t *testing.T) {
	t.Parallel()
	h := newAgentSessionHandlerWithThreads(t)
	h.SetAutoimplement(true)

	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "locked task"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Pin the agent session thread to this task and mark it busy (in-flight turn).
	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	if len(threads) == 0 {
		t.Fatal("expected at least one thread")
	}
	threadID := threads[0].ID
	cs, _ := tm.Store(threadID)
	_ = cs.SaveSession(agentsession.ResumeInfo{FocusedTask: task.ID.String()})
	defer beginTurn(t, h.agentSession, threadID).End()

	// tryAutoPromote must skip the locked task even though there is capacity.
	h.tryAutoPromote(ctx)

	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("task status = %q, want backlog — locked task must not be promoted", got.Status)
	}
}
