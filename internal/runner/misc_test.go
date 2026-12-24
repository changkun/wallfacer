// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/circuitbreaker"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// ---------------------------------------------------------------------------
// Runner getters
// ---------------------------------------------------------------------------

// TestRunnerCommand verifies that Command() returns the configured binary path.
func TestRunnerCommand(t *testing.T) {
	r := newTestRunner(t)
	if r.Command() != "podman" {
		t.Fatalf("expected command 'podman', got %q", r.Command())
	}
}

// TestWorkspacesEmpty verifies that Workspaces() returns nil when no
// workspaces are configured.
func TestWorkspacesEmpty(t *testing.T) {
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{Command: "echo"})
	t.Cleanup(func() { r.Shutdown() })
	if r.Workspaces() != nil {
		t.Fatal("expected nil when workspaces is empty")
	}
}

// TestWorkspacesMultiple verifies that Workspaces() correctly splits a
// space-separated workspace list.
func TestWorkspacesMultiple(t *testing.T) {
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
		Command:    "echo",
		Workspaces: []string{"/a", "/b", "/c"},
	})
	t.Cleanup(func() { r.Shutdown() })
	ws := r.Workspaces()
	if len(ws) != 3 {
		t.Fatalf("expected 3 workspaces, got %d: %v", len(ws), ws)
	}
	if ws[0] != "/a" || ws[1] != "/b" || ws[2] != "/c" {
		t.Fatalf("unexpected workspaces: %v", ws)
	}
}

// TestWorkspacesMethod_PathsWithSpaces verifies that workspace paths containing
// spaces are preserved intact through the Runner (regression test for the
// strings.Fields roundtrip bug).
func TestWorkspacesMethod_PathsWithSpaces(t *testing.T) {
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	pathWithSpaces := "/home/user/My Project/repo"
	r := NewRunner(s, RunnerConfig{
		Command:    "echo",
		Workspaces: []string{pathWithSpaces, "/normal/path"},
	})
	t.Cleanup(func() { r.Shutdown() })
	ws := r.Workspaces()
	if len(ws) != 2 {
		t.Fatalf("expected 2 workspaces, got %d: %v", len(ws), ws)
	}
	if ws[0] != pathWithSpaces {
		t.Errorf("workspace[0] = %q, want %q", ws[0], pathWithSpaces)
	}
	if ws[1] != "/normal/path" {
		t.Errorf("workspace[1] = %q, want %q", ws[1], "/normal/path")
	}
}

// ---------------------------------------------------------------------------
// isConflictError
// ---------------------------------------------------------------------------

func TestIsConflictErrorNil(t *testing.T) {
	if isConflictError(nil) {
		t.Fatal("nil should not be a conflict error")
	}
}

func TestIsConflictErrorNonConflict(t *testing.T) {
	if isConflictError(fmt.Errorf("some regular error")) {
		t.Fatal("a regular error should not be a conflict error")
	}
}

func TestIsConflictErrorWrappedErrConflict(t *testing.T) {
	err := fmt.Errorf("rebase failed: %w", gitutil.ErrConflict)
	if !isConflictError(err) {
		t.Fatal("wrapped ErrConflict should be detected as a conflict error")
	}
}

func TestIsConflictErrorDirectString(t *testing.T) {
	// A plain string error that happens to contain "rebase conflict" is NOT
	// a conflict error unless it actually wraps ErrConflict via %w.
	err := fmt.Errorf("rebase conflict occurred")
	if isConflictError(err) {
		t.Fatal("plain string error should not be detected as a conflict error without wrapping ErrConflict")
	}
}

func TestIsConflictErrorConflictError(t *testing.T) {
	// *ConflictError wraps ErrConflict via Unwrap() and must be detected.
	err := &gitutil.ConflictError{
		WorktreePath:    "/tmp/wt",
		ConflictedFiles: []string{"foo.go"},
	}
	if !isConflictError(err) {
		t.Fatal("*ConflictError should be detected as a conflict error")
	}
}

// ---------------------------------------------------------------------------
// cmdexec.Git
// ---------------------------------------------------------------------------

// TestCmdexecGitSuccess verifies that cmdexec.Git executes git commands successfully.
func TestCmdexecGitSuccess(t *testing.T) {
	repo := setupTestRepo(t)
	if err := cmdexec.Git(repo, "status").Run(); err != nil {
		t.Fatalf("cmdexec.Git status should succeed: %v", err)
	}
}

// TestCmdexecGitInvalidDir verifies that cmdexec.Git returns an error for a non-existent
// directory.
func TestCmdexecGitInvalidDir(t *testing.T) {
	err := cmdexec.Git("/nonexistent/xyz/path/abc", "status").Run()
	if err == nil {
		t.Fatal("expected error for non-existent directory")
	}
}

// ---------------------------------------------------------------------------
// setupWorktrees — idempotent path
// ---------------------------------------------------------------------------

// TestSetupWorktreesIdempotent verifies that calling setupWorktrees twice for
// the same taskID returns the same paths without error (idempotent behavior).
func TestSetupWorktreesIdempotent(t *testing.T) {
	repo := setupTestRepo(t)
	_, runner := setupTestRunner(t, []string{repo})
	taskID := uuid.New()

	wt1, br1, err := runner.setupWorktrees(taskID)
	if err != nil {
		t.Fatal("first setupWorktrees:", err)
	}
	t.Cleanup(func() { runner.CleanupWorktrees(taskID, wt1, br1) })

	// Second call — worktree directory already exists, should be reused.
	wt2, _, err := runner.setupWorktrees(taskID)
	if err != nil {
		t.Fatal("second (idempotent) setupWorktrees:", err)
	}
	if wt1[repo] != wt2[repo] {
		t.Errorf("expected same worktree path on second call: %q vs %q", wt1[repo], wt2[repo])
	}
}

// TestResolveConflictsSuccess verifies that resolveConflicts returns nil when
// the container exits successfully with a valid result.
func TestResolveConflictsSuccess(t *testing.T) {
	cmd := fakeCmdScript(t, endTurnOutput, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "conflict resolve test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	repoPath := t.TempDir()
	worktreePath := t.TempDir()

	if err := r.resolveConflicts(ctx, task.ID, repoPath, worktreePath, "", "main", ConflictResolverTriggerCommit, 1, 3); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	events, err := s.GetEvents(ctx, task.ID)
	if err != nil {
		t.Fatalf("get events: %v", err)
	}
	var started, succeeded bool
	for _, ev := range events {
		if ev.EventType != store.EventTypeSystem {
			continue
		}
		var data map[string]any
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			t.Fatalf("unmarshal event: %v", err)
		}
		if data["phase"] == "conflict_resolver" && data["status"] == "started" {
			started = true
		}
		if data["phase"] == "conflict_resolver" && data["status"] == "succeeded" {
			succeeded = true
		}
	}
	if !started || !succeeded {
		t.Fatalf("expected conflict_resolver started and succeeded events, got started=%v succeeded=%v", started, succeeded)
	}
}

// ---------------------------------------------------------------------------
// CleanupWorktrees (exported)
// ---------------------------------------------------------------------------

// TestCleanupWorktreesExported verifies the exported CleanupWorktrees removes
// worktree directories and git branches.
func TestCleanupWorktreesExported(t *testing.T) {
	repo := setupTestRepo(t)
	_, runner := setupTestRunner(t, []string{repo})
	taskID := uuid.New()

	wt, br, err := runner.setupWorktrees(taskID)
	if err != nil {
		t.Fatal(err)
	}
	worktreePath := wt[repo]
	if _, err := os.Stat(worktreePath); err != nil {
		t.Fatal("worktree should exist before cleanup:", err)
	}

	runner.CleanupWorktrees(taskID, wt, br)

	if _, err := os.Stat(worktreePath); !os.IsNotExist(err) {
		t.Fatal("worktree should be removed after exported CleanupWorktrees")
	}
}

// ---------------------------------------------------------------------------
// Commit (exported) — error path
// ---------------------------------------------------------------------------

// TestCommitNonExistentTask verifies that the exported Commit does not panic
// when the task does not exist in the store.
func TestCommitNonExistentTask(t *testing.T) {
	_, r := setupRunnerWithCmd(t, nil, "echo")
	// Should return early without panicking.
	_ = r.Commit(uuid.New(), "")

}

// ---------------------------------------------------------------------------
// runContainer
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GenerateTitle
// ---------------------------------------------------------------------------

const titleOutput = `{"result":"Fix Login Bug","session_id":"sess1","stop_reason":"end_turn","is_error":false}`

func TestGenerateTitlePublishesLoadingState(t *testing.T) {
	for _, output := range []string{titleOutput, ""} {
		t.Run(output, func(t *testing.T) {
			s, r := setupRunnerWithCmd(t, nil, fakeCmdScript(t, output, 0))
			task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "Fix login", Timeout: 5})
			if err != nil {
				t.Fatal(err)
			}
			id, changes := s.Subscribe()
			defer s.Unsubscribe(id)
			r.GenerateTitle(task.ID, task.Prompt)
			started := false
			for {
				select {
				case change := <-changes:
					raw, _ := json.Marshal(change, jsonopt.Write)
					started = started || strings.Contains(string(raw), `"title_generating":true`)
				default:
					if !started {
						t.Fatal("title generation never published its loading state")
					}
					final, _ := s.GetTask(t.Context(), task.ID)
					raw, _ := json.Marshal(final, jsonopt.Write)
					if strings.Contains(string(raw), `"title_generating":true`) {
						t.Fatal("title generation stayed busy after completion")
					}
					return
				}
			}
		})
	}
}

// TestGenerateTitleSuccess verifies that a valid container output sets the
// task title.
func TestGenerateTitleSuccess(t *testing.T) {
	cmd := fakeCmdScript(t, titleOutput, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Fix the login bug in the authentication module", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "Fix Login Bug" {
		t.Fatalf("expected title 'Fix Login Bug', got %q", updated.Title)
	}
}

// TestGenerateTitleAcceptsValidOutputOnNonZeroExit verifies that title
// generation still succeeds when the agent exits non-zero after emitting a
// valid final result payload.
func TestGenerateTitleAcceptsValidOutputOnNonZeroExit(t *testing.T) {
	cmd := fakeCmdScript(t, titleOutput, 1)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Fix the login bug in the authentication module", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "Fix Login Bug" {
		t.Fatalf("expected title 'Fix Login Bug', got %q", updated.Title)
	}
}

// TestGenerateTitleSkipsExistingTitle verifies that GenerateTitle is a no-op
// when the task already has a title.
func TestGenerateTitleSkipsExistingTitle(t *testing.T) {
	// Command exits 1 — if it were called, GenerateTitle would fail to set a title.
	cmd := fakeCmdScript(t, "", 1)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test prompt", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskTitle(ctx, task.ID, "Pre-set Title"); err != nil {
		t.Fatal(err)
	}

	// Should return immediately without calling the container.
	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "Pre-set Title" {
		t.Fatalf("expected title to remain 'Pre-set Title', got %q", updated.Title)
	}
}

// TestGenerateTitleFallbackOnContainerError verifies that GenerateTitle does
// not set a title (silently drops the error) when the container fails.
func TestGenerateTitleFallbackOnContainerError(t *testing.T) {
	cmd := fakeCmdScript(t, "", 1) // always fails
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test prompt", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "" {
		t.Fatalf("expected empty title when container fails, got %q", updated.Title)
	}
}

// TestGenerateTitleBlankResult verifies that a blank result from the container
// does not set the title.
func TestGenerateTitleBlankResult(t *testing.T) {
	blankOutput := `{"result":"","session_id":"s1","stop_reason":"end_turn","is_error":false}`
	cmd := fakeCmdScript(t, blankOutput, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test prompt", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "" {
		t.Fatalf("expected empty title for blank container result, got %q", updated.Title)
	}
}

// TestGenerateTitleNDJSONOutput verifies that NDJSON output from the container
// is parsed correctly and the result is used as the title.
func TestGenerateTitleNDJSONOutput(t *testing.T) {
	ndjson := `{"type":"system","subtype":"init"}
{"type":"assistant","content":"thinking..."}
{"result":"Add Auth Feature","session_id":"s1","stop_reason":"end_turn","is_error":false}`
	cmd := fakeCmdScript(t, ndjson, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "add authentication feature", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "Add Auth Feature" {
		t.Fatalf("expected title 'Add Auth Feature', got %q", updated.Title)
	}
}

// TestGenerateTitleUnknownTask verifies that GenerateTitle does not panic when
// the task does not exist in the store.
func TestGenerateTitleUnknownTask(t *testing.T) {
	cmd := fakeCmdScript(t, titleOutput, 0)
	_, r := setupRunnerWithCmd(t, nil, cmd)
	// Should not panic.
	r.GenerateTitle(uuid.New(), "some prompt")
}

// ---------------------------------------------------------------------------
// runContainer additional paths
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// slugifyPrompt
// ---------------------------------------------------------------------------

func TestSlugifyPrompt(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		maxLen int
		want   string
	}{
		{"simple words", "Add dark mode", 30, "add-dark-mode"},
		{"special chars", "Fix bug: in #42!", 20, "fix-bug-in-42"},
		{"leading spaces", "  hello world", 20, "hello-world"},
		{"consecutive spaces", "a  b  c", 20, "a-b-c"},
		{"empty string", "", 20, "task"},
		{"all special", "!@#$%", 20, "task"},
		{"truncate", "abcdefghijklmnopqrstuvwxyz", 10, "abcdefghij"},
		{"truncate at dash boundary", "add dark mode toggle feature", 12, "add-dark-mod"},
		{"numbers preserved", "fix issue 123", 20, "fix-issue-123"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := slugifyPrompt(tc.input, tc.maxLen)
			if got != tc.want {
				t.Errorf("slugifyPrompt(%q, %d) = %q, want %q", tc.input, tc.maxLen, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// parseTestVerdict
// ---------------------------------------------------------------------------

func TestParseTestVerdict(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{"bold PASS marker", "The implementation is complete. **PASS**", "pass"},
		{"trailing PASS", "All tests passed.\nPASS", "pass"},
		{"bold FAIL marker", "Build failed. **FAIL**", "fail"},
		{"trailing FAIL", "Requirements not met.\nFAIL", "fail"},
		{"no verdict", "Some output with no verdict", ""},
		{"empty", "", ""},
		{"lowercase trailing pass is matched", "everything looks good. pass", "pass"},
		{"lowercase mid-sentence fail not matched", "fail detected in the middle", ""},
		// Trailing punctuation cases.
		{"PASS with period", "All tests pass.\n\n**PASS**.", "pass"},
		{"PASS period no bold", "All tests pass. PASS.", "pass"},
		{"FAIL exclamation", "Build failed. FAIL!", "fail"},
		{"FAIL colon", "Requirements unmet. FAIL:", "fail"},
		// Verdict after label on last line.
		{"verdict label PASS", "Summary of checks.\nResult: PASS", "pass"},
		{"verdict label FAIL", "Summary of checks.\nVerdict: FAIL", "fail"},
		// Trailing blank lines should be skipped.
		{"trailing blank lines", "All good.\nPASS\n\n\n", "pass"},
		// Bold PASS/FAIL with details on subsequent lines.
		{"bold PASS then details", "**PASS**\nDetails: all 5 tests passed.", "pass"},
		{"bold FAIL then details", "**FAIL**\nDetails: test_foo failed.", "fail"},
		{"labeled PASS", "Summary: PASS", "pass"},
		{"labeled FAIL", "Status: failed", "fail"},
		{"status PASSED", "Verification status: PASSED", "pass"},
		{"outcome FAILURE", "Outcome: FAILURE", "fail"},
		{"PASS with emoji", "All checks complete. PASS ✅", "pass"},
		{"negated pass is fail", "NOT PASS: still missing one case", "fail"},
		// Content-level inference: Mocha/Jest "N passing" style.
		{"mocha N passing", "  5 passing (23ms)", "pass"},
		{"mocha N passing with text", "Running suite\n  5 passing (100ms)\n  2 pending", "pass"},
		{"mocha N passing N failing returns fail", "  5 passing\n  1 failing", "fail"},
		// Content-level inference: "all tests passed" phrases.
		{"all tests passed", "All tests passed", "pass"},
		{"all N tests passed", "All 10 tests passed successfully.", "pass"},
		{"all checks passed", "All checks passed", "pass"},
		// Content-level inference: Go test "ok  package" at line start.
		{"go test ok", "ok  github.com/foo/bar\t0.003s", "pass"},
		{"go test ok multiline", "--- PASS: TestFoo (0.00s)\nok  github.com/foo/bar  0.003s", "pass"},
		// Content-level inference: Maven/Gradle BUILD SUCCESS.
		{"maven build success", "[INFO] BUILD SUCCESS", "pass"},
		// Content-level inference: pytest/rspec "N passed".
		{"pytest N passed", "5 passed in 0.23s", "pass"},
		{"pytest N tests passed", "10 tests passed in 1.2s", "pass"},
		{"rspec N examples passed", "5 examples, 3 passed", "pass"},
		// Content-level inference: mixed pass/fail correctly returns fail.
		{"mixed N passed N failed", "5 passed, 1 failed", "fail"},
		{"mixed passed and failed text", "10 tests passed\n2 tests failed", "fail"},
		// Content-level inference: informal pass indicators.
		{"all green", "runs all 4 CLI cases against it (0.5 s, all green).", "pass"},
		{"passes succeed", "Both passes succeed:\n- make test-integration\n- make test", "pass"},
		{"tests succeed", "All tests succeed on first try.", "pass"},
		// LLM-style verdict inference: test agent concludes pass without marker.
		{"satisfies every requirement", "The workflow satisfies every requirement. No issues found.", "pass"},
		{"satisfies all requirements", "The implementation satisfies all requirements listed above.", "pass"},
		{"no changes needed", "No changes are needed — the code is correct.", "pass"},
		{"no changes required", "No changes required to meet the acceptance criteria.", "pass"},
		{"meets all requirements", "The code meets all requirements specified in the task.", "pass"},
		{"all requirements met", "All requirements are met as verified by running the tests.", "pass"},
		{"correct as written", "The workflow is correct as written.", "pass"},
		{"correct as-is", "The implementation is correct as-is.", "pass"},
		// LLM-style: failure guard prevents false pass.
		{"satisfies but requirement not met", "Satisfies every requirement except one.\nRequirement not met: missing lint step.", ""},
		{"no changes needed but fails to meet", "No changes needed for A, but fails to satisfy B.", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseTestVerdict(tc.input, nil, nil)
			if got != tc.expected {
				t.Errorf("parseTestVerdict(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Runner accessors
// ---------------------------------------------------------------------------

// TestRunnerEnvFile verifies that EnvFile() returns the configured env file path.
func TestRunnerEnvFile(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("KEY=val\n"), 0644); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{Command: "echo", EnvFile: envFile})
	t.Cleanup(func() { r.Shutdown() })
	if r.EnvFile() != envFile {
		t.Errorf("EnvFile() = %q, want %q", r.EnvFile(), envFile)
	}
}

// TestRunnerWorktreesDir verifies that WorktreesDir() returns the configured worktrees directory.
func TestRunnerWorktreesDir(t *testing.T) {
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	wtDir := filepath.Join(t.TempDir(), "worktrees")
	r := NewRunner(s, RunnerConfig{Command: "echo", WorktreesDir: wtDir})
	t.Cleanup(func() { r.Shutdown() })
	if r.WorktreesDir() != wtDir {
		t.Errorf("WorktreesDir() = %q, want %q", r.WorktreesDir(), wtDir)
	}
}

// TestRunnerPendingGoroutines verifies PendingGoroutines() returns an empty
// slice when no background goroutines are running.
func TestRunnerPendingGoroutines(t *testing.T) {
	_, r := setupTestRunner(t, nil)
	pending := r.PendingGoroutines()
	if len(pending) != 0 {
		t.Errorf("expected 0 pending goroutines initially, got %d: %v", len(pending), pending)
	}
}

// TestContainerCircuitBreaker verifies that the container circuit breaker
// accessors work correctly: Allow/Open/State/Failures/RecordContainerFailure.
func TestContainerCircuitBreaker(t *testing.T) {
	_, r := setupTestRunner(t, nil)

	// Initially circuit should be closed (Allow=true, Open=false).
	if !r.ContainerCircuitAllow() {
		t.Error("expected ContainerCircuitAllow=true initially")
	}
	if r.ContainerCircuitOpen() {
		t.Error("expected ContainerCircuitOpen=false initially")
	}
	if r.ContainerCircuitFailures() != 0 {
		t.Errorf("expected 0 failures initially, got %d", r.ContainerCircuitFailures())
	}
	if r.ContainerCircuitState() == "" {
		t.Error("expected non-empty circuit state")
	}

	// Record a failure.
	r.RecordContainerFailure()
	if r.ContainerCircuitFailures() != 1 {
		t.Errorf("expected 1 failure after RecordContainerFailure, got %d", r.ContainerCircuitFailures())
	}
}

// TestContainerCircuitOpen_DoesNotConsumeProbe verifies that the read-only
// ContainerCircuitOpen accessor (used by the Prometheus gauge on every scrape)
// does not steal the half-open recovery probe. Before the fix it delegated to
// the mutating Allow(), so a scrape on an elapsed-open breaker performed the
// open->half-open transition itself, consuming the probe meant for a real
// launch and making the gauge flap.
func TestContainerCircuitOpen_DoesNotConsumeProbe(t *testing.T) {
	_, r := setupTestRunner(t, nil)
	// Trip the breaker after one failure with a short open window so a probe
	// becomes available quickly.
	r.containerCB = circuitbreaker.New(1, 10*time.Millisecond)
	r.RecordContainerFailure()

	// Wait past the open window so the half-open probe is available.
	time.Sleep(25 * time.Millisecond)

	// Repeated metrics scrapes must keep reading "open" and must NOT consume
	// the probe.
	for i := range 5 {
		if !r.ContainerCircuitOpen() {
			t.Fatalf("scrape %d: expected circuit to read open", i)
		}
	}

	// The real launch decision must still get the half-open probe.
	if !r.ContainerCircuitAllow() {
		t.Fatal("recovery probe was stolen by read-only scrapes; real launch blocked")
	}
}

// ---------------------------------------------------------------------------
// sandboxForTask / modelFromEnvForSandbox / titleModelFromEnvForSandbox
// ---------------------------------------------------------------------------

// TestSandboxForTask_NilTask_DefaultsToDefaultHarness verifies that
// sandboxForTask with a nil task falls back to the configured default harness.
// Pinning the assertion to harness.Default() (not a literal "claude") keeps the
// decoupling contract: when the native default changes, the resolver follows.
func TestSandboxForTask_NilTask_DefaultsToDefaultHarness(t *testing.T) {
	_, r := setupRunnerWithCmd(t, nil, "echo")
	result := r.sandboxForTask(nil)
	if result != harness.Default() {
		t.Errorf("sandboxForTask(nil) = %q, want %q", result, harness.Default())
	}
}

// TestSandboxForTask_TaskWithSandbox verifies that sandboxForTask returns the
// sandbox set on the task.
func TestSandboxForTask_TaskWithSandbox(t *testing.T) {
	_, r := setupRunnerWithCmd(t, nil, "echo")
	task := &store.Task{Sandbox: "codex"}
	result := r.sandboxForTask(task)
	if result != "codex" {
		t.Errorf("sandboxForTask(task{Sandbox:codex}) = %q, want %q", result, "codex")
	}
}

// TestSandboxForTask_EmptyTask_DefaultsToDefaultHarness verifies that a task
// with no sandbox configured falls back to the configured default harness.
// Asserts against harness.Default() so the decoupling holds when the default
// changes.
func TestSandboxForTask_EmptyTask_DefaultsToDefaultHarness(t *testing.T) {
	_, r := setupRunnerWithCmd(t, nil, "echo")
	task := &store.Task{}
	result := r.sandboxForTask(task)
	if result != harness.Default() {
		t.Errorf("sandboxForTask(empty task) = %q, want %q", result, harness.Default())
	}
}

// TestModelFromEnv_NoEnvFile verifies that modelFromEnvForSandbox returns an empty
// string when no env file is configured.
func TestModelFromEnv_NoEnvFile(t *testing.T) {
	_, r := setupRunnerWithCmd(t, nil, "echo")
	// setupRunnerWithCmd leaves envFile empty.
	result := r.modelFromEnvForSandbox(harness.Claude)
	if result != "" {
		t.Errorf("modelFromEnvForSandbox with no env file = %q, want %q", result, "")
	}
}

// TestModelFromEnv_WithEnvFile verifies that modelFromEnvForSandbox reads the model
// from a populated env file.
func TestModelFromEnv_WithEnvFile(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("CLAUDE_DEFAULT_MODEL=claude-opus-4-5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
		Command: "echo",
		EnvFile: envFile,
	})
	t.Cleanup(func() { r.Shutdown() })
	result := r.modelFromEnvForSandbox(harness.Claude)
	if result != "claude-opus-4-5" {
		t.Errorf("modelFromEnvForSandbox = %q, want %q", result, "claude-opus-4-5")
	}
}

// TestModelFromEnv_BadEnvFile verifies that modelFromEnvForSandbox returns empty string
// when the env file cannot be parsed.
func TestModelFromEnv_BadEnvFile(t *testing.T) {
	// Point to a non-existent file.
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
		Command: "echo",
		EnvFile: "/nonexistent/path/.env",
	})
	t.Cleanup(func() { r.Shutdown() })
	result := r.modelFromEnvForSandbox(harness.Claude)
	if result != "" {
		t.Errorf("modelFromEnvForSandbox with bad env file = %q, want %q", result, "")
	}
}

// TestTitleModelFromEnv_NoEnvFile verifies that titleModelFromEnvForSandbox returns an
// empty string when no env file is configured.
func TestTitleModelFromEnv_NoEnvFile(t *testing.T) {
	_, r := setupRunnerWithCmd(t, nil, "echo")
	result := r.titleModelFromEnvForSandbox(harness.Claude)
	if result != "" {
		t.Errorf("titleModelFromEnvForSandbox with no env file = %q, want %q", result, "")
	}
}

// TestTitleModelFromEnv_WithTitleModel verifies that titleModelFromEnvForSandbox returns
// the title-specific model when set.
func TestTitleModelFromEnv_WithTitleModel(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	content := "CLAUDE_DEFAULT_MODEL=claude-opus-4-5\nCLAUDE_TITLE_MODEL=claude-haiku-4-5\n"
	if err := os.WriteFile(envFile, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
		Command: "echo",
		EnvFile: envFile,
	})
	t.Cleanup(func() { r.Shutdown() })
	result := r.titleModelFromEnvForSandbox(harness.Claude)
	if result != "claude-haiku-4-5" {
		t.Errorf("titleModelFromEnvForSandbox = %q, want %q", result, "claude-haiku-4-5")
	}
}

// TestTitleModelFromEnv_FallsBackToDefaultModel verifies that titleModelFromEnvForSandbox
// returns the default model when no title-specific model is set.
func TestTitleModelFromEnv_FallsBackToDefaultModel(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("CLAUDE_DEFAULT_MODEL=claude-opus-4-5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
		Command: "echo",
		EnvFile: envFile,
	})
	t.Cleanup(func() { r.Shutdown() })
	result := r.titleModelFromEnvForSandbox(harness.Claude)
	if result != "claude-opus-4-5" {
		t.Errorf("titleModelFromEnvForSandbox fallback = %q, want %q", result, "claude-opus-4-5")
	}
}
