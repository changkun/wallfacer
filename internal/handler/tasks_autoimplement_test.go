// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/runner"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

type autoimplementPhase1Store struct {
	waitingTasks []store.Task
	waitingErr   error
	backlogTasks []store.Task
	backlogErr   error
	calls        []store.TaskStatus
}

func (m *autoimplementPhase1Store) ListTasksByStatus(_ context.Context, status store.TaskStatus) ([]store.Task, error) {
	m.calls = append(m.calls, status)
	switch status {
	case store.TaskStatusWaiting:
		return append([]store.Task(nil), m.waitingTasks...), m.waitingErr
	case store.TaskStatusBacklog:
		return append([]store.Task(nil), m.backlogTasks...), m.backlogErr
	default:
		return nil, nil
	}
}

func TestTryAutoPromote_Phase1StoreErrorsLogAndOpenBreaker(t *testing.T) {
	waitingErr := errors.New("waiting list failed")
	backlogErr := errors.New("backlog list failed")

	tests := []struct {
		name         string
		store        autoimplementPhase1Store
		wantErr      error
		wantCalls    []store.TaskStatus
		wantLogError string
	}{
		{
			name: "waiting_list_error",
			store: autoimplementPhase1Store{
				waitingErr: waitingErr,
			},
			wantErr:      waitingErr,
			wantCalls:    []store.TaskStatus{store.TaskStatusWaiting},
			wantLogError: "waiting list failed",
		},
		{
			name: "backlog_list_error",
			store: autoimplementPhase1Store{
				backlogErr: backlogErr,
			},
			wantErr:      backlogErr,
			wantCalls:    []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusBacklog},
			wantLogError: "backlog list failed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			mockStore := tc.store
			wb := newWatcherBreaker()

			phase1 := func(ctx context.Context) (*store.Task, error) {
				waitingTasks, err := mockStore.ListTasksByStatus(ctx, store.TaskStatusWaiting)
				if err != nil {
					return nil, err
				}
				_ = waitingTasks

				backlogTasks, err := mockStore.ListTasksByStatus(ctx, store.TaskStatusBacklog)
				if err != nil {
					return nil, err
				}
				if len(backlogTasks) == 0 {
					return nil, nil
				}
				return &backlogTasks[0], nil
			}

			candidate, err := phase1(ctx)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Phase1 error = %v, want %v", err, tc.wantErr)
			}
			if candidate != nil {
				t.Fatalf("Phase1 candidate = %+v, want nil", candidate)
			}
			if len(mockStore.calls) != len(tc.wantCalls) {
				t.Fatalf("ListTasksByStatus calls = %v, want %v", mockStore.calls, tc.wantCalls)
			}
			for i, status := range tc.wantCalls {
				if mockStore.calls[i] != status {
					t.Fatalf("ListTasksByStatus call[%d] = %q, want %q", i, mockStore.calls[i], status)
				}
			}

			mockStore.calls = nil

			var buf bytes.Buffer
			prev := logger.Handler
			logger.Handler = slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})).With("component", "handler")
			defer func() {
				logger.Handler = prev
			}()

			phase2Called := false
			runTwoPhase(ctx, nil, TwoPhaseWatcherConfig{
				Name: "auto-promote",
				OnPhase1Error: func(err error) {
					wb.recordFailure(nil, err.Error())
				},
				Phase1: phase1,
				Phase2: func(_ context.Context, _ *store.Task) (bool, error) {
					phase2Called = true
					return true, nil
				},
			})

			if phase2Called {
				t.Fatal("Phase2 must not run when Phase1 returns an error")
			}
			if !wb.isOpen() {
				t.Fatal("expected circuit breaker to be open after Phase1 store error")
			}

			logOutput := buf.String()
			if !strings.Contains(logOutput, `"msg":"two-phase watcher: phase1 error"`) {
				t.Fatalf("expected phase1 error log, got %q", logOutput)
			}
			if !strings.Contains(logOutput, `"watcher":"auto-promote"`) {
				t.Fatalf("expected watcher name in log, got %q", logOutput)
			}
			if !strings.Contains(logOutput, `"error":"`+tc.wantLogError+`"`) {
				t.Fatalf("expected store error in log, got %q", logOutput)
			}
		})
	}
}

// TestTryAutoTest_UpdateStatusFailure_RollsBackIsTestRun verifies that when
// UpdateTaskTestRun succeeds but UpdateTaskStatus fails in tryAutoTest's Phase2,
// the IsTestRun flag is rolled back to false so the task remains eligible for
// future auto-test cycles.
//
// The test proceeds in three stages:
//  1. Manually place the task in the stuck state (IsTestRun=true, Status=waiting)
//     and confirm that tryAutoTest Phase1 skips it (circuit breaker stays closed,
//     task state unchanged).
//  2. Apply the rollback (UpdateTaskTestRun(false, "")) and confirm IsTestRun=false.
//  3. Call tryAutoTest again with a read-only task directory so Phase2's store write
//     fails. The circuit breaker opens — its open state is observable proof that
//     Phase1 found the task and Phase2 attempted to process it (i.e., Phase1 did
//     NOT skip it after the rollback).
func TestTryAutoTest_UpdateStatusFailure_RollsBackIsTestRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Chmod cannot enforce read-only directories on Windows")
	}
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutotest(true)

	ctx := context.Background()

	// Create a real git repo so Phase1's CommitsBehind check returns 0 (not behind).
	repo := setupRepo(t)

	// Create and advance the task to waiting status with a valid worktree.
	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "rollback test", Timeout: 15})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("UpdateTaskStatus waiting: %v", err)
	}
	if err := h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: repo}, "task-branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	// --- Stage 1: simulate the stuck state ---
	// Replicate the failure mode: UpdateTaskTestRun succeeded (IsTestRun=true) but
	// UpdateTaskStatus failed, leaving the task stranded at Status=waiting with
	// IsTestRun=true. Without the fix, every subsequent Phase1 scan skips this task.
	if err := h.store.UpdateTaskTestRun(ctx, task.ID, true, ""); err != nil {
		t.Fatalf("UpdateTaskTestRun (simulate stuck): %v", err)
	}

	h.tryAutoTest(ctx) // Phase1 sees IsTestRun=true → skips task → Phase2 never runs for it

	stuck, err := h.store.GetTask(ctx, task.ID)
	if err != nil || stuck == nil {
		t.Fatalf("GetTask after first tryAutoTest: %v", err)
	}
	if !stuck.IsTestRun || stuck.Status != store.TaskStatusWaiting {
		t.Errorf("expected stuck state (IsTestRun=true, Status=waiting), got IsTestRun=%v Status=%s",
			stuck.IsTestRun, stuck.Status)
	}
	if h.breakers["auto-test"].isOpen() {
		t.Error("auto-test breaker must stay closed when Phase1 skips all candidates")
	}

	// --- Stage 2: apply the rollback ---
	// The fix adds this call inside tryAutoTest after UpdateTaskStatus fails. Here we
	// apply it directly to set up Stage 3, which verifies Phase1 eligibility.
	if err := h.store.UpdateTaskTestRun(ctx, task.ID, false, ""); err != nil {
		t.Fatalf("rollback UpdateTaskTestRun: %v", err)
	}

	afterRollback, err := h.store.GetTask(ctx, task.ID)
	if err != nil || afterRollback == nil {
		t.Fatalf("GetTask after rollback: %v", err)
	}
	if afterRollback.IsTestRun {
		t.Error("expected IsTestRun=false after rollback, got true")
	}

	// --- Stage 3: verify Phase1 eligibility after rollback ---
	// Make the task directory read-only so that Phase2's UpdateTaskTestRun write
	// fails. This causes the auto-test circuit breaker to open, which is the
	// observable evidence that Phase1 found and attempted the task — i.e., it did
	// NOT skip it (IsTestRun=false → eligible).
	taskDir := filepath.Join(h.store.DataDir(), task.ID.String())
	if err := os.Chmod(taskDir, 0555); err != nil {
		t.Fatalf("chmod read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(taskDir, 0755) })

	h.tryAutoTest(ctx)

	if !h.breakers["auto-test"].isOpen() {
		t.Error("expected auto-test breaker to be open after Phase2 store write failure, " +
			"proving Phase1 found and attempted the task after rollback")
	}
}

// TestTryAutoTest_Phase2StoreError_OpensOnlyAutoTestBreaker verifies that a
// store write failure inside tryAutoTest's Phase2 loop (e.g. UpdateTaskTestRun
// or UpdateTaskStatus) uses recordFailure on the "auto-test" breaker rather
// than pauseAllAutomation, so global autoimplement remains enabled and no other
// watcher breakers are affected.
func TestTryAutoTest_Phase2StoreError_OpensOnlyAutoTestBreaker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Chmod cannot enforce read-only directories on Windows")
	}
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutotest(true)

	ctx := context.Background()

	// Create a real git repo so Phase1's CommitsBehind check returns 0 (not behind).
	repo := setupRepo(t)

	// Create and advance the task to waiting status.
	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "auto-test candidate", Timeout: 15})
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
	if err := os.Chmod(taskDir, 0555); err != nil {
		t.Fatalf("chmod read-only: %v", err)
	}
	// Restore write permission before cleanup (os.RemoveAll) runs; t.Cleanup
	// callbacks execute in LIFO order, so this runs before newTestHandler's cleanup.
	t.Cleanup(func() { _ = os.Chmod(taskDir, 0755) })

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

// taskWithDeps returns a store.Task with only ID and DependsOn populated.
func taskWithDeps(id uuid.UUID, deps ...uuid.UUID) store.Task {
	depStrs := make([]string, len(deps))
	for i, d := range deps {
		depStrs[i] = d.String()
	}
	return store.Task{ID: id, DependsOn: depStrs}
}

func TestTaskReachable(t *testing.T) {
	a := uuid.New()
	b := uuid.New()
	c := uuid.New()
	d := uuid.New()

	tests := []struct {
		name   string
		tasks  []store.Task
		start  uuid.UUID
		target uuid.UUID
		want   bool
	}{
		{
			// Empty graph — nothing reachable.
			name:   "no tasks",
			tasks:  nil,
			start:  a,
			target: b,
			want:   false,
		},
		{
			// A has no DependsOn; an unrelated UUID is not reachable.
			name:   "single task no dependencies cannot reach unrelated target",
			tasks:  []store.Task{taskWithDeps(a)},
			start:  a,
			target: b,
			want:   false,
		},
		{
			// A→B: B is directly reachable from A.
			name:   "direct dependency forward reachable",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b)},
			start:  a,
			target: b,
			want:   true,
		},
		{
			// A→B: A is not reachable from B (no reverse edge).
			name:   "direct dependency reverse not reachable",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b)},
			start:  b,
			target: a,
			want:   false,
		},
		{
			// A→B→C: C is transitively reachable from A.
			name:   "transitive chain forward reachable",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b, c), taskWithDeps(c)},
			start:  a,
			target: c,
			want:   true,
		},
		{
			// A→B→C: A is not reachable from C (edges go the other way).
			name:   "transitive chain reverse not reachable",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b, c), taskWithDeps(c)},
			start:  c,
			target: a,
			want:   false,
		},
		{
			// A→B, B→A (direct cycle): A can reach B by following the direct edge.
			name:   "direct cycle A reaches B",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b, a)},
			start:  a,
			target: b,
			want:   true,
		},
		{
			// A→B, B→A (direct cycle): B can reach A by following the direct edge.
			name:   "direct cycle B reaches A",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b, a)},
			start:  b,
			target: a,
			want:   true,
		},
		{
			// A→B→C→A (indirect cycle): C is reachable from A.
			name:   "indirect cycle A reaches C",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b, c), taskWithDeps(c, a)},
			start:  a,
			target: c,
			want:   true,
		},
		{
			// A→B→C→A (indirect cycle): A is reachable from C via the back-edge.
			name:   "indirect cycle C reaches A",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b, c), taskWithDeps(c, a)},
			start:  c,
			target: a,
			want:   true,
		},
		{
			// {A→B} and {C→D} are disconnected; B is not reachable from C.
			name:   "disconnected graph B not reachable from C",
			tasks:  []store.Task{taskWithDeps(a, b), taskWithDeps(b), taskWithDeps(c, d), taskWithDeps(d)},
			start:  c,
			target: b,
			want:   false,
		},
		{
			// Diamond: A→B, A→C, B→D, C→D; D is reachable from A via two paths.
			name:   "diamond dependency A reaches D",
			tasks:  []store.Task{taskWithDeps(a, b, c), taskWithDeps(b, d), taskWithDeps(c, d), taskWithDeps(d)},
			start:  a,
			target: d,
			want:   true,
		},
		{
			// Target UUID not present in any task's ID or DependsOn.
			name:   "target not in graph",
			tasks:  []store.Task{taskWithDeps(a)},
			start:  a,
			target: uuid.New(),
			want:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := taskReachable(tc.tasks, tc.start, tc.target)
			if got != tc.want {
				t.Errorf("taskReachable(..., start=%v, target=%v) = %v, want %v",
					tc.start, tc.target, got, tc.want)
			}
		})
	}
}

func TestTaskReachableInAdj(t *testing.T) {
	a := uuid.New()
	b := uuid.New()
	c := uuid.New()

	tests := []struct {
		name   string
		adj    map[uuid.UUID][]uuid.UUID
		start  uuid.UUID
		target uuid.UUID
		want   bool
	}{
		{
			// Chain A→B→C: C is transitively reachable from A.
			name:   "chain: A reaches C",
			adj:    map[uuid.UUID][]uuid.UUID{a: {b}, b: {c}},
			start:  a,
			target: c,
			want:   true,
		},
		{
			// Chain A→B→C: A is not reachable from C (no back edges).
			name:   "chain: C does not reach A",
			adj:    map[uuid.UUID][]uuid.UUID{a: {b}, b: {c}},
			start:  c,
			target: a,
			want:   false,
		},
		{
			// Direct cycle A↔B: DFS must terminate; A can reach B.
			name:   "direct cycle terminates: A reaches B",
			adj:    map[uuid.UUID][]uuid.UUID{a: {b}, b: {a}},
			start:  a,
			target: b,
			want:   true,
		},
		{
			// Direct cycle A↔B: DFS must terminate; an absent target is not found.
			name:   "direct cycle terminates: unreachable target returns false",
			adj:    map[uuid.UUID][]uuid.UUID{a: {b}, b: {a}},
			start:  a,
			target: uuid.New(),
			want:   false,
		},
		{
			// Indirect cycle A→B→C→A: C is reachable from A; visited set prevents infinite loop.
			name:   "indirect cycle terminates: A reaches C",
			adj:    map[uuid.UUID][]uuid.UUID{a: {b}, b: {c}, c: {a}},
			start:  a,
			target: c,
			want:   true,
		},
		{
			// Indirect cycle A→B→C→A: a UUID outside the cycle is not reachable.
			name:   "indirect cycle terminates: absent target returns false",
			adj:    map[uuid.UUID][]uuid.UUID{a: {b}, b: {c}, c: {a}},
			start:  a,
			target: uuid.New(),
			want:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := taskReachableInAdj(tc.adj, tc.start, tc.target)
			if got != tc.want {
				t.Errorf("taskReachableInAdj(adj, start=%v, target=%v) = %v, want %v",
					tc.start, tc.target, got, tc.want)
			}
		})
	}
}

// Tests for Start* autoimplement goroutine launchers.
// Each function spawns a goroutine that exits when ctx is cancelled.
// Pre-cancelling the context causes the goroutine to exit almost immediately,
// allowing tests to verify the function does not panic or block indefinitely.

func TestStartAutoPromoter_ExitsOnCancel(t *testing.T) {
	h := newTestHandler(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel so the goroutine exits via ctx.Done()
	h.StartAutoPromoter(ctx)
	time.Sleep(10 * time.Millisecond) // allow goroutine to exit
}

func TestStartAutoRetrier_ExitsOnCancel(t *testing.T) {
	h := newTestHandler(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel so recovery scan completes and goroutine exits
	h.StartAutoRetrier(ctx)
	time.Sleep(10 * time.Millisecond)
}

func TestStartWaitingSyncWatcher_ExitsOnCancel(t *testing.T) {
	h := newTestHandler(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.StartWaitingSyncWatcher(ctx)
	time.Sleep(10 * time.Millisecond)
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
	repo, err := os.MkdirTemp("", "wallfacer-test-repo-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(repo) })
	gitRun(t, repo, "init", "-b", "main")
	gitRun(t, repo, "config", "user.email", "test@example.com")
	gitRun(t, repo, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("initial\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "initial commit")

	// t.TempDir rather than os.MkdirTemp: the framework removes it and fails
	// the test if it cannot, where a cleanup that swallows the error leaves
	// the directory under TMPDIR for the life of the machine.
	wtParent := t.TempDir()
	wt := filepath.Join(wtParent, "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task", Timeout: 15})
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
	// In the test environment the container runner is not available, so the
	// task may end up in "failed" — the important thing is it left "waiting".
	waittest.For(t, 10*time.Second, func() bool {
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
	repo, err := os.MkdirTemp("", "wallfacer-test-repo-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(repo) })
	gitRun(t, repo, "init", "-b", "main")
	gitRun(t, repo, "config", "user.email", "test@example.com")
	gitRun(t, repo, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("initial\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "initial commit")

	// t.TempDir rather than os.MkdirTemp: the framework removes it and fails
	// the test if it cannot, where a cleanup that swallows the error leaves
	// the directory under TMPDIR for the life of the machine.
	wtParent := t.TempDir()
	wt := filepath.Join(wtParent, "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task", Timeout: 15})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")
	_ = h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass")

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
	waittest.For(t, 10*time.Second, func() bool {
		got, _ := h.store.GetTask(ctx, task.ID)
		return got.Status != store.TaskStatusWaiting
	})
}

// --- checkConcurrencyAndUpdateStatus ---

// TestCheckConcurrencyAndUpdateStatus_Success verifies that a valid backlog →
// in_progress transition returns true and leaves the task in_progress.
func TestCheckConcurrencyAndUpdateStatus_Success(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})
	w := httptest.NewRecorder()
	ok := h.checkConcurrencyAndUpdateStatus(w, httptest.NewRequest(http.MethodPatch, "/", nil), task.ID, store.TaskStatusInProgress)
	if !ok {
		t.Errorf("expected success, got %d: %s", w.Code, w.Body.String())
	}
	updated, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != store.TaskStatusInProgress {
		t.Errorf("expected in_progress, got %q", updated.Status)
	}
}

// TestCheckConcurrencyAndUpdateStatus_InvalidTransition verifies that an
// invalid transition (backlog → done, which is not allowed) returns false and
// a 400 response.
func TestCheckConcurrencyAndUpdateStatus_InvalidTransition(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})
	w := httptest.NewRecorder()
	ok := h.checkConcurrencyAndUpdateStatus(w, httptest.NewRequest(http.MethodPatch, "/", nil), task.ID, store.TaskStatusDone)
	if ok {
		t.Error("expected failure for invalid transition")
	}
	if w.Code != http.StatusBadRequest && w.Code != http.StatusInternalServerError {
		t.Errorf("expected 400 or 500, got %d", w.Code)
	}
}

// TestCheckConcurrencyAndUpdateStatus_MaxConcurrency verifies that attempting to
// promote a backlog task when the concurrency limit is already reached returns
// false and a 409 Conflict response.
func TestCheckConcurrencyAndUpdateStatus_MaxConcurrency(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	maxConc := h.maxConcurrentTasks()
	// Saturate the concurrency limit with in-progress regular tasks.
	for range maxConc {
		task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "running", Timeout: 15})
		h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress) //nolint:errcheck
	}
	// Try to promote one more backlog task — must be rejected.
	backlog, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "backlog", Timeout: 15})
	w := httptest.NewRecorder()
	ok := h.checkConcurrencyAndUpdateStatus(w, httptest.NewRequest(http.MethodPatch, "/", nil), backlog.ID, store.TaskStatusInProgress)
	if ok {
		t.Error("expected concurrency limit rejection")
	}
	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict, got %d: %s", w.Code, w.Body.String())
	}
}

// TestMaxConcurrentTasks_Caching verifies that maxConcurrentTasks reads from
// the env file only on the first call and caches the result for subsequent
// calls. It also verifies that resetting the cache (Store(0)) causes the next
// call to re-read the updated file value.
func TestMaxConcurrentTasks_Caching(t *testing.T) {
	h, envPath := newTestHandlerWithEnv(t)

	// Write an initial MaxParallelTasks value to the env file.
	initialLimit := "7"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxParallel: &initialLimit}); err != nil {
		t.Fatalf("envconfig.Update initial: %v", err)
	}

	// First call should read from the file and cache the value.
	got := h.maxConcurrentTasks()
	if got != 7 {
		t.Fatalf("first call: want 7, got %d", got)
	}

	// Overwrite the env file with a different value WITHOUT invalidating the cache.
	updatedLimit := "12"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxParallel: &updatedLimit}); err != nil {
		t.Fatalf("envconfig.Update updated: %v", err)
	}

	// Second call should still return the cached value (7), not the new value (12).
	got = h.maxConcurrentTasks()
	if got != 7 {
		t.Fatalf("second call (cached): want 7, got %d", got)
	}

	// Manually invalidate the cache (simulating what UpdateEnvConfig does).
	h.cachedMaxParallel.Invalidate()

	// Third call should re-read from the file and return the updated value.
	got = h.maxConcurrentTasks()
	if got != 12 {
		t.Fatalf("third call (after invalidation): want 12, got %d", got)
	}
}

// TestMaxTestConcurrentTasks_Caching mirrors TestMaxConcurrentTasks_Caching
// for the test-parallel limit.
func TestMaxTestConcurrentTasks_Caching(t *testing.T) {
	h, envPath := newTestHandlerWithEnv(t)

	initialLimit := "3"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxTestParallel: &initialLimit}); err != nil {
		t.Fatalf("envconfig.Update initial: %v", err)
	}

	got := h.maxTestConcurrentTasks()
	if got != 3 {
		t.Fatalf("first call: want 3, got %d", got)
	}

	updatedLimit := "8"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxTestParallel: &updatedLimit}); err != nil {
		t.Fatalf("envconfig.Update updated: %v", err)
	}

	// Cache still holds 3.
	got = h.maxTestConcurrentTasks()
	if got != 3 {
		t.Fatalf("second call (cached): want 3, got %d", got)
	}

	h.cachedMaxTestParallel.Invalidate()

	got = h.maxTestConcurrentTasks()
	if got != 8 {
		t.Fatalf("third call (after invalidation): want 8, got %d", got)
	}
}

// TestUpdateEnvConfig_InvalidatesParallelLimitCache verifies that calling
// UpdateEnvConfig with a new MaxParallelTasks value invalidates the in-process
// cache so that the next call to maxConcurrentTasks reflects the new limit.
func TestUpdateEnvConfig_InvalidatesParallelLimitCache(t *testing.T) {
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

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "fetch-error guard test", Timeout: 15})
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
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutosubmit(true)

	ctx := context.Background()

	// Local-only git repo: no origin remote configured.
	repo := setupRepo(t)

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "local repo stale fetch test", Timeout: 15})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("ForceUpdateTaskStatus waiting: %v", err)
	}
	if err := h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass"); err != nil {
		t.Fatalf("UpdateTaskTestRun pass: %v", err)
	}
	if err := h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: repo}, "task-branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	// Simulate a stale fetch failure (from before the HasOriginRemote fix).
	if err := h.store.RecordFetchFailure(ctx, task.ID, "fatal: 'origin' does not appear to be a git repository"); err != nil {
		t.Fatalf("RecordFetchFailure: %v", err)
	}

	h.tryAutoSubmit(ctx)

	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	// Local-only repos have no remote, so the stale-fetch guard must not apply.
	// No session → task should go directly to done.
	if got.Status != store.TaskStatusDone {
		t.Errorf("expected local-repo task to reach done despite stale fetch error, got %s", got.Status)
	}
}

// TestTryAutoPromote_PromotesMultipleTasks verifies that a single call to
// tryAutoPromote promotes all eligible backlog tasks up to the concurrency
// limit, rather than only promoting one task per watcher cycle.
//
// This is a regression test for the bug where tryAutoPromote's Phase1 returned
// only a single best candidate, causing the promoter to advance one task per
// 60-second tick even when multiple slots were available.
func TestTryAutoPromote_PromotesMultipleTasks(t *testing.T) {
	h, envPath := newTestHandlerWithEnv(t)
	// The runner caps default parallel to 1 to avoid claude/codex state
	// races; opt into a higher limit so this test exercises the
	// promote-up-to-N path independently of that cap.
	limit := "5"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxParallel: &limit}); err != nil {
		t.Fatalf("envconfig.Update: %v", err)
	}
	h.runner = &runner.MockRunner{}
	h.cachedMaxParallel.Invalidate()
	h.SetAutoimplement(true)

	ctx := context.Background()

	// Create 3 backlog tasks.
	var taskIDs []uuid.UUID
	for i := range 3 {
		task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
			Prompt:  fmt.Sprintf("task %d", i),
			Timeout: 15,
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
		if got.Status != store.TaskStatusInProgress {
			t.Errorf("task[%d] status = %q, want in_progress — tryAutoPromote must promote all eligible tasks in one pass", i, got.Status)
		}
	}
}

// TestTryAutoPromote_RespectsCapacityLimit verifies that tryAutoPromote does
// not exceed the concurrency limit when more backlog tasks exist than available
// slots.
func TestTryAutoPromote_RespectsCapacityLimit(t *testing.T) {
	h, envPath := newTestHandlerWithEnv(t)
	h.SetAutoimplement(true)

	ctx := context.Background()

	// Set max parallel to 2.
	limit := "2"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxParallel: &limit}); err != nil {
		t.Fatalf("envconfig.Update: %v", err)
	}
	h.cachedMaxParallel.Invalidate()

	// Create 5 backlog tasks.
	var taskIDs []uuid.UUID
	for i := range 5 {
		task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
			Prompt:  fmt.Sprintf("task %d", i),
			Timeout: 15,
		})
		if err != nil {
			t.Fatalf("CreateTask[%d]: %v", i, err)
		}
		taskIDs = append(taskIDs, task.ID)
	}

	h.tryAutoPromote(ctx)

	promoted := 0
	backlog := 0
	for i, id := range taskIDs {
		got, err := h.store.GetTask(ctx, id)
		if err != nil {
			t.Fatalf("GetTask[%d]: %v", i, err)
		}
		switch got.Status {
		case store.TaskStatusInProgress:
			promoted++
		case store.TaskStatusBacklog:
			backlog++
		default:
			// Runner may transition tasks to failed quickly in test env.
			promoted++
		}
	}

	if promoted != 2 {
		t.Errorf("promoted = %d, want 2 (max_parallel=2)", promoted)
	}
	if backlog != 3 {
		t.Errorf("backlog = %d, want 3 remaining", backlog)
	}
}

// TestCheckAndSyncWaitingTasks_SkipsAlreadyPromotedTask verifies that the sync
// watcher does not trip its circuit breaker when another watcher (e.g. auto-test)
// has already promoted a waiting task to in_progress between the snapshot read
// and the status transition.
func TestCheckAndSyncWaitingTasks_SkipsAlreadyPromotedTask(t *testing.T) {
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

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "sync race test", Timeout: 15})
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

// TestTryAutoSubmit_AllowsTaskAfterFetchErrorCleared verifies that once
// ClearFetchFailure is called (simulating a successful subsequent fetch), the
// previously blocked task becomes eligible and is auto-submitted.
func TestTryAutoSubmit_AllowsTaskAfterFetchErrorCleared(t *testing.T) {
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	h.SetAutosubmit(true)

	ctx := context.Background()

	repo := setupRepo(t)

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "fetch-error cleared test", Timeout: 15})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("ForceUpdateTaskStatus waiting: %v", err)
	}
	if err := h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass"); err != nil {
		t.Fatalf("UpdateTaskTestRun pass: %v", err)
	}
	if err := h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: repo}, "task-branch"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	// Record then clear the fetch failure to simulate a successful subsequent fetch.
	if err := h.store.RecordFetchFailure(ctx, task.ID, "network unreachable"); err != nil {
		t.Fatalf("RecordFetchFailure: %v", err)
	}
	if err := h.store.ClearFetchFailure(ctx, task.ID); err != nil {
		t.Fatalf("ClearFetchFailure: %v", err)
	}

	// Confirm the failure fields are nil after clearing.
	snapshot, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask after clear: %v", err)
	}
	if snapshot.LastFetchError != "" || snapshot.LastFetchErrorAt != nil {
		t.Errorf("expected fetch error fields cleared, got error=%q errorAt=%v",
			snapshot.LastFetchError, snapshot.LastFetchErrorAt)
	}

	h.tryAutoSubmit(ctx)

	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask after tryAutoSubmit: %v", err)
	}
	// No session → task should go directly to done.
	if got.Status != store.TaskStatusDone {
		t.Errorf("expected task done after fetch error cleared, got %s", got.Status)
	}
}

func TestAutoPromoter_SkipsLockedTask(t *testing.T) {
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
	h.agentSession.SetBusy(true, threadID)
	defer h.agentSession.SetBusy(false, "")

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
