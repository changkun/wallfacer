// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// setupRunnerWithCmd creates a Store and Runner for testing with a custom
// agent command. Useful when tests need to control agent output.
// Accepts testing.TB so it can be used from both *testing.T and *testing.B.
func setupRunnerWithCmd(t testing.TB, workspaces []string, cmd agentCmd) (*store.Store, *Runner) {
	t.Helper()
	// Use os.MkdirTemp with manual cleanup instead of t.TempDir() for the store
	// directory. Background goroutines (oversight, event writes) may still hold
	// file handles when TempDir's strict cleanup runs, causing "directory not
	// empty" errors. Manual cleanup with os.RemoveAll tolerates this race.
	// Prefer /dev/shm (tmpfs) on Linux to avoid overlayfs ENOTEMPTY issues.
	var dataDir string
	if dir, err := os.MkdirTemp("/dev/shm", "wallfacer-test-*"); err == nil {
		dataDir = dir
	} else {
		var err2 error
		dataDir, err2 = os.MkdirTemp("", "wallfacer-test-*")
		if err2 != nil {
			t.Fatal(err2)
		}
	}
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	worktreesDir := filepath.Join(t.TempDir(), "worktrees")
	if err := os.MkdirAll(worktreesDir, 0755); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(s, RunnerConfig{Code: computer.With(cmd.backend(t), worktreesDir, ""), Workspaces: workspaces, WorktreesDir: worktreesDir})
	t.Cleanup(func() { r.Shutdown() })
	return s, r
}

// JSON fixtures for agent output tests.
const (
	endTurnOutput = `{"result":"task complete","session_id":"sess1","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.001}`
	waitingOutput = `{"result":"need feedback","session_id":"sess1","stop_reason":"","is_error":false,"total_cost_usd":0.001}`
)

// ---------------------------------------------------------------------------
// Run — state transitions
// ---------------------------------------------------------------------------

// TestRunRecordsObservedModel verifies that the model the harness reports in
// its init line supersedes the requested model in task provenance. With no env
// default and no per-task override, the start-time capture leaves ModelName
// empty; the observed model from the stream must fill it.
func TestRunRecordsObservedModel(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	// Claude stream-json: an init line carrying the session-primary model,
	// then a terminal result line.
	output := `{"type":"system","subtype":"init","model":"claude-opus-4-8[1m]","session_id":"sess1"}
{"result":"task complete","session_id":"sess1","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.001}`
	cmd := fakeCmdScript(t, output, 0)
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Observed model test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Environment == nil {
		t.Fatal("expected execution environment to be recorded")
	}
	if updated.Environment.ModelName != "claude-opus-4-8[1m]" {
		t.Errorf("Environment.ModelName = %q, want %q (observed model should supersede)",
			updated.Environment.ModelName, "claude-opus-4-8[1m]")
	}
}

// ---------------------------------------------------------------------------
// SyncWorktrees
// ---------------------------------------------------------------------------

// TestSyncWorktreesNoWorktreePaths verifies SyncWorktrees on a task that has
// no WorktreePaths (e.g. a task that never started) — should complete without
// error and restore the status.
func TestSyncWorktreesNoWorktreePaths(t *testing.T) {
	t.Parallel()
	s, runner := setupTestRunner(t, nil)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "no worktrees sync test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}

	// No WorktreePaths set — the sync loop is a no-op.
	runner.SyncWorktrees(task.ID, "waiting")

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != "waiting" {
		t.Fatalf("expected status=waiting, got %q", updated.Status)
	}
}

// TestRunCostMultiTurn verifies that per-invocation cost and token values from
// each agent invocation are accumulated correctly. The agent's -p mode
// reports per-invocation totals (not session-cumulative), so each turn's values
// represent only that turn's consumption and should be summed directly.
func TestRunCostMultiTurn(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	// Turn 1: max_tokens, per-invocation cost 0.03, tokens 100/50
	// Turn 2: end_turn, per-invocation cost 0.02, tokens 80/40
	// Total: 0.03 + 0.02 = 0.05 cost, 100+80=180 input, 50+40=90 output
	turn1 := `{"result":"partial","session_id":"s1","stop_reason":"max_tokens","is_error":false,"total_cost_usd":0.03,"usage":{"input_tokens":100,"output_tokens":50}}`
	turn2 := `{"result":"done","session_id":"s1","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.02,"usage":{"input_tokens":80,"output_tokens":40}}`
	cmd := fakeStatefulCmd(t, []string{turn1, turn2})
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Multi-turn cost test"})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	updated, _ := s.GetTask(ctx, task.ID)
	// Without the summary of the turns, which is written in the background and may be there already.
	used := updated.UsageBreakdown[store.SandboxActivityImplementation]
	// Cost should be 0.05 (sum of per-invocation: 0.03 + 0.02).
	if used.CostUSD < 0.049 || used.CostUSD > 0.051 {
		t.Errorf("CostUSD = %f, want ~0.05", used.CostUSD)
	}
	// Tokens should be 180/90 (sum of per-invocation: 100+80, 50+40).
	if used.InputTokens != 180 {
		t.Errorf("InputTokens = %d, want 180", used.InputTokens)
	}
	if used.OutputTokens != 90 {
		t.Errorf("OutputTokens = %d, want 90", used.OutputTokens)
	}
}

// TestRunCostResumedFromWaiting verifies that cost/token values are summed
// correctly when a task goes waiting → in_progress (feedback resume). Each
// agent invocation reports per-invocation values that are accumulated,
// including oversight sub-agent calls that are now also tracked.
func TestRunCostResumedFromWaiting(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	// call1: waiting (stop_reason=""), per-invocation cost 0.03, tokens 100/50.
	// call2: end_turn,               per-invocation cost 0.04, tokens 150/70.
	//
	// Invocation sequence (fakeStatefulCmd counter):
	//   0 → call1: implementation turn 1 (→ waiting)         +0.03, +100in, +50out
	//   1 → call2: oversight for waiting  (synchronous)       +0.04, +150in, +70out
	//   2 → call2: implementation turn 2  (→ done)            +0.04, +150in, +70out
	//   3 → call2: commit message gen     (not accumulated)
	//   4 → call2: oversight for done     (background goroutine)
	//                                                          +0.04, +150in, +70out
	// Grand total: 0.15, 550 input, 260 output.
	call1 := `{"result":"need input","session_id":"s1","stop_reason":"","is_error":false,"total_cost_usd":0.03,"usage":{"input_tokens":100,"output_tokens":50}}`
	call2 := `{"result":"done","session_id":"s1","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.04,"usage":{"input_tokens":150,"output_tokens":70}}`
	cmd := fakeStatefulCmd(t, []string{call1, call2})
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Waiting resume cost test"})
	if err != nil {
		t.Fatal(err)
	}

	// First Run: goes to waiting.
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)
	// The summary takes the next output. Waiting on the group would end it.
	WaitUntil(t, "the summary is written", func() bool { return len(r.PendingGoroutines()) == 0 })
	waiting, _ := s.GetTask(ctx, task.ID)
	if waiting.Status != "waiting" {
		t.Fatalf("expected waiting, got %q", waiting.Status)
	}

	// Second Run (feedback resume): goes to waiting (pending review).
	if _, err := s.Post(ctx, task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "continue"}); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)
	// Wait for all background goroutines (oversight) to finish so the
	// cost totals are deterministic before we read the final values.
	r.backgroundWg.Wait()
	final, _ := s.GetTask(ctx, task.ID)
	if final.Status != "waiting" {
		t.Fatalf("expected waiting, got %q", final.Status)
	}

	// Total cost: 0.03 (impl1) + 0.04 (oversight-waiting) + 0.04 (impl2) + 0.04 (oversight-waiting2) = 0.15.
	if final.Usage.CostUSD < 0.149 || final.Usage.CostUSD > 0.151 {
		t.Errorf("CostUSD = %f, want ~0.15", final.Usage.CostUSD)
	}
	// Tokens: 100+150+150+150=550 input, 50+70+70+70=260 output.
	if final.Usage.InputTokens != 550 {
		t.Errorf("InputTokens = %d, want 550", final.Usage.InputTokens)
	}
	if final.Usage.OutputTokens != 260 {
		t.Errorf("OutputTokens = %d, want 260", final.Usage.OutputTokens)
	}
	// UsageBreakdown should separate implementation and oversight costs.
	bd := final.UsageBreakdown
	if bd == nil {
		t.Fatal("UsageBreakdown is nil")
	}
	if impl, ok := bd["implementation"]; !ok {
		t.Error("missing implementation breakdown")
	} else if impl.CostUSD < 0.069 || impl.CostUSD > 0.071 {
		// Turn 1 (0.03) + Turn 2 (0.04) = 0.07.
		t.Errorf("implementation CostUSD = %f, want ~0.07", impl.CostUSD)
	}
	if ov, ok := bd["oversight"]; !ok {
		t.Error("missing oversight breakdown")
	} else if ov.CostUSD < 0.079 || ov.CostUSD > 0.081 {
		// Waiting oversight (0.04) + waiting oversight2 (0.04) = 0.08.
		t.Errorf("oversight CostUSD = %f, want ~0.08", ov.CostUSD)
	}
}

// TestSyncWorktreesPrevStatusRestored verifies that SyncWorktrees restores
// a failed task to waiting (not back to failed, which would cause a retry
// loop), while non-failed tasks are restored to their original prevStatus.
func TestSyncWorktreesPrevStatusRestored(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, runner := setupTestRunner(t, []string{repo})
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "status restore test"})
	if err != nil {
		t.Fatal(err)
	}

	wt, br, err := runner.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { runner.CleanupWorktrees(task.ID, wt, br) })

	if err := s.UpdateTaskWorktrees(ctx, task.ID, wt, br); err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}

	// A failed task should be restored to "waiting" after a successful sync,
	// not back to "failed" (which would cause a retry loop).
	runner.SyncWorktrees(task.ID, "failed")

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != store.TaskStatusWaiting {
		t.Fatalf("expected status=waiting after syncing a failed task, got %q", updated.Status)
	}
}

// TestRunWaitingFeedbackDonePreservesChanges is the critical end-to-end test
// for the exact bug scenario: in_progress → waiting → (feedback) → in_progress → done.
// It verifies that all changes from both runs are preserved on the default branch.
func TestRunWaitingFeedbackDonePreservesChanges(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)

	// First call returns waiting (empty stop_reason), second returns end_turn.
	cmd := fakeStatefulCmd(t, []string{waitingOutput, endTurnOutput})
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Waiting→Done test"})
	if err != nil {
		t.Fatal(err)
	}

	// First Run: produces waitingOutput → task goes to "waiting".
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != "waiting" {
		t.Fatalf("expected status=waiting after first run, got %q", updated.Status)
	}
	if len(updated.WorktreePaths) == 0 {
		t.Fatal("WorktreePaths should be populated after first run")
	}

	wt := updated.WorktreePaths[repo]

	// Simulate Claude writing a file during execution (between runs).
	if err := os.WriteFile(filepath.Join(wt, "task-output.txt"), []byte("task result\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Second Run (feedback resume): produces endTurnOutput → task goes to waiting
	// (pending review) instead of directly committing. Changes remain in the worktree.
	if _, err := s.Post(ctx, task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "continue"}); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	final, _ := s.GetTask(ctx, task.ID)
	if final.Status != "waiting" {
		t.Fatalf("expected status=waiting after second run, got %q", final.Status)
	}

	// Verify the file still exists in the worktree (changes preserved for review).
	if _, err := os.Stat(filepath.Join(wt, "task-output.txt")); err != nil {
		t.Fatal("task-output.txt should still exist in worktree:", err)
	}
	content, _ := os.ReadFile(filepath.Join(wt, "task-output.txt"))
	if string(content) != "task result\n" {
		t.Fatalf("unexpected content: %q", content)
	}
}

// TestSyncWorktreesConflictKeepsUncommittedChanges checks a sync that meets a
// conflict while the worktree has changes that are in no commit: the agent finds
// all of them as they were.
func TestSyncWorktreesConflictKeepsUncommittedChanges(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)

	cmd := fakeStatefulCmd(t, []string{waitingOutput})
	s, runner := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "conflict stash test"})
	if err != nil {
		t.Fatal(err)
	}

	wt, br, err := runner.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { runner.CleanupWorktrees(task.ID, wt, br) })

	if err := s.UpdateTaskWorktrees(ctx, task.ID, wt, br); err != nil {
		t.Fatal(err)
	}

	worktreePath := wt[repo]

	// Commit a change on the task branch so the rebase has work to do.
	if err := os.WriteFile(filepath.Join(worktreePath, "README.md"), []byte("# Task version\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, worktreePath, "add", ".")
	gitRun(t, worktreePath, "commit", "-m", "task: modify README")

	// Create an uncommitted change in the worktree (dirty state).
	wipFile := filepath.Join(worktreePath, "wip.txt")
	if err := os.WriteFile(wipFile, []byte("work in progress\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Commit a conflicting change on main (same file, different content).
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Main version\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "main: modify README")

	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}

	runner.SyncWorktrees(task.ID, "waiting")

	// The task committed change ("# Task version") must survive on the
	// branch even after the rebase was aborted.
	readmeContent, readErr := os.ReadFile(filepath.Join(worktreePath, "README.md"))
	if readErr != nil {
		t.Fatal("README.md should exist in worktree after conflict sync:", readErr)
	}
	if !strings.Contains(string(readmeContent), "Task version") {
		t.Fatalf("committed task changes should survive conflict sync, got: %q", readmeContent)
	}

	if content, err := os.ReadFile(wipFile); err != nil || string(content) != "work in progress\n" {
		t.Errorf("wip.txt = %q, %v, want it as it was", content, err)
	}
	if status := gitRun(t, worktreePath, "status", "--porcelain"); status != "?? wip.txt" {
		t.Errorf("status = %q, want the file uncommitted and nothing else", status)
	}
}

// ---------------------------------------------------------------------------
// Mock executor tests
// ---------------------------------------------------------------------------

// setupRunnerWithMockBackend creates a Store and Runner whose agent calls
// are routed through the provided MockSandboxBackend instead of a real
// process. The runner still needs a real git workspace for worktree
// setup; pass a repo returned by NewRepo(t) (or nil for tasks that skip
// worktree setup).
func setupRunnerWithMockBackend(t testing.TB, workspaces []string, mock *MockSandboxBackend) (*store.Store, *Runner) {
	t.Helper()
	s, r := setupRunnerWithCmd(t, workspaces, program("true")) // "true" for rm/kill calls, not used
	r.place = computer.With(mock, r.worktreesDir, "")
	return s, r
}

// filterTaskCalls returns only Launch calls for task execution agents,
// excluding oversight, title, and other background agents.
func filterTaskCalls(calls []executor.Spec) []executor.Spec {
	var filtered []executor.Spec
	for _, c := range calls {
		if strings.HasPrefix(c.Name, "wallfacer-oversight-") ||
			strings.HasPrefix(c.Name, "wallfacer-title-") {
			continue
		}
		filtered = append(filtered, c)
	}
	return filtered
}

// TestMockPauseTurnAutoContinue verifies that stop_reason="pause_turn" on turn 1
// triggers an auto-continue, and the task completes after stop_reason="end_turn"
// on turn 2.
func TestMockPauseTurnAutoContinue(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	mock := &MockSandboxBackend{
		responses: []LaunchResponse{
			{Stdout: []byte(`{"result":"paused","session_id":"sess2","stop_reason":"pause_turn","is_error":false,"total_cost_usd":0.001}`)},
			{Stdout: []byte(`{"result":"done","session_id":"sess2","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.001}`)},
		},
	}
	s, r := setupRunnerWithMockBackend(t, []string{repo}, mock)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "mock pause_turn test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != store.TaskStatusWaiting {
		t.Fatalf("expected status=waiting after pause_turn+end_turn, got %q", updated.Status)
	}
	if updated.Turns < 2 {
		t.Fatalf("expected at least 2 turns after pause_turn auto-continue, got %d", updated.Turns)
	}
	calls := filterTaskCalls(mock.launched())
	if len(calls) != 2 {
		t.Fatalf("expected exactly 2 launches for the task, got %d", len(calls))
	}
}

// TestAPanicFailsTheTask checks that a run that breaks down, in a turn or in a
// step of a flow, leaves a failed task and says so.
func TestAPanicFailsTheTask(t *testing.T) {
	t.Parallel()
	for _, flowID := range []string{"", "steps"} {
		t.Run("flow "+flowID, func(t *testing.T) {
			mock := &MockSandboxBackend{responses: []LaunchResponse{{Panic: true}}}
			s, r := setupRunnerWithMockBackend(t, []string{NewRepo(t)}, mock)
			r.flows = withFlows(flow.Flow{Slug: "steps", Steps: []flow.Step{{AgentSlug: "impl"}}})
			ctx := t.Context()
			task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "break", FlowID: flowID})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
				t.Fatal(err)
			}
			r.Run(task.ID)
			got, err := s.GetTask(ctx, task.ID)
			if err != nil || got.Status != store.TaskStatusFailed || got.FailureCategory != store.FailureCategoryUnknown {
				t.Fatalf("task = %+v, %v, want it failed for an unknown reason", got, err)
			}
			if got.Result == nil || !strings.Contains(*got.Result, "broke down") {
				t.Errorf("result = %v, want what happened", got.Result)
			}
		})
	}
}

// A run that crashes fails its task and leaves the retry to the automation.
func TestRun_CrashFailsTheTask(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, r := setupRunnerWithCmd(t, []string{repo}, fakeCmdScript(t, "", 0))
	ctx := t.Context()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "crash"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	got, err := s.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusFailed || got.FailureCategory != store.FailureCategoryContainerCrash {
		t.Errorf("task is %s with %q, want failed with %q", got.Status, got.FailureCategory, store.FailureCategoryContainerCrash)
	}
	if got.AutoRetryCount != 0 {
		t.Errorf("the run spent %d automatic retries, want none", got.AutoRetryCount)
	}
}
