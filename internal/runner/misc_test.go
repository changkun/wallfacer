// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/circuitbreaker"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// ---------------------------------------------------------------------------
// Runner getters
// ---------------------------------------------------------------------------

// TestWorkspacesEmpty verifies that Workspaces() returns nil when no
// workspaces are configured.
func TestWorkspacesEmpty(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{})
	t.Cleanup(func() { r.Shutdown() })
	if r.Workspaces() != nil {
		t.Fatal("expected nil when workspaces is empty")
	}
}

// TestWorkspacesMultiple verifies that Workspaces() correctly splits a
// space-separated workspace list.
func TestWorkspacesMultiple(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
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
	t.Parallel()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	pathWithSpaces := "/home/user/My Project/repo"
	r := NewRunner(s, RunnerConfig{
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
// cmdexec.Git
// ---------------------------------------------------------------------------

// TestCmdexecGitSuccess verifies that cmdexec.Git executes git commands successfully.
func TestCmdexecGitSuccess(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	if err := cmdexec.Git(repo, "status").Run(); err != nil {
		t.Fatalf("cmdexec.Git status should succeed: %v", err)
	}
}

// TestCmdexecGitInvalidDir verifies that cmdexec.Git returns an error for a non-existent
// directory.
func TestCmdexecGitInvalidDir(t *testing.T) {
	t.Parallel()
	err := cmdexec.Git("/nonexistent/xyz/path/abc", "status").Run()
	if err == nil {
		t.Fatal("expected error for non-existent directory")
	}
}

// ---------------------------------------------------------------------------
// EnsureTaskWorktrees — idempotent path
// ---------------------------------------------------------------------------

// TestEnsureTaskWorktreesIdempotent verifies that calling EnsureTaskWorktrees twice for
// the same taskID returns the same paths without error (idempotent behavior).
func TestEnsureTaskWorktreesIdempotent(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	_, runner := setupTestRunner(t, []string{repo})
	taskID := uuid.New()

	wt1, br1, err := runner.EnsureTaskWorktrees(taskID, nil, "")
	if err != nil {
		t.Fatal("first EnsureTaskWorktrees:", err)
	}
	t.Cleanup(func() { runner.CleanupWorktrees(taskID, wt1, br1) })

	// Second call — worktree directory already exists, should be reused.
	wt2, _, err := runner.EnsureTaskWorktrees(taskID, nil, "")
	if err != nil {
		t.Fatal("second (idempotent) EnsureTaskWorktrees:", err)
	}
	if wt1[repo] != wt2[repo] {
		t.Errorf("expected same worktree path on second call: %q vs %q", wt1[repo], wt2[repo])
	}
}

// TestResolveConflictsSuccess verifies that resolveConflicts returns nil when
// the agent exits successfully with a valid result.
func TestResolveConflictsSuccess(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, endTurnOutput, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "conflict resolve test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	repoPath := t.TempDir()
	worktreePath := t.TempDir()

	if err := r.resolveConflicts(ctx, task.ID, repoPath, worktreePath, "", "main", []string{"a.go"}, ConflictResolverTriggerCommit, 1, 3); err != nil {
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
	t.Parallel()
	repo := NewRepo(t)
	_, runner := setupTestRunner(t, []string{repo})
	taskID := uuid.New()

	wt, br, err := runner.EnsureTaskWorktrees(taskID, nil, "")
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
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, program("echo"))
	// Should return early without panicking.
	_ = r.Commit(uuid.New(), "")

}

// ---------------------------------------------------------------------------
// runAgent
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// GenerateTitle
// ---------------------------------------------------------------------------

const titleOutput = `{"result":"Fix Login Bug","session_id":"sess1","stop_reason":"end_turn","is_error":false}`

func TestGenerateTitlePublishesLoadingState(t *testing.T) {
	t.Parallel()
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

// TestGenerateTitleSuccess verifies that a valid agent output sets the
// task title.
func TestGenerateTitleSuccess(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

	// Should return immediately without calling the agent.
	r.GenerateTitle(task.ID, task.Prompt)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Title != "Pre-set Title" {
		t.Fatalf("expected title to remain 'Pre-set Title', got %q", updated.Title)
	}
}

// TestGenerateTitleFallbackOnAgentError verifies that GenerateTitle does
// not set a title (silently drops the error) when the agent fails.
func TestGenerateTitleFallbackOnAgentError(t *testing.T) {
	t.Parallel()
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
		t.Fatalf("expected empty title when agent fails, got %q", updated.Title)
	}
}

// TestGenerateTitleBlankResult verifies that a blank result from the agent
// does not set the title.
func TestGenerateTitleBlankResult(t *testing.T) {
	t.Parallel()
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
		t.Fatalf("expected empty title for blank agent result, got %q", updated.Title)
	}
}

// TestGenerateTitleNDJSONOutput verifies that NDJSON output from the agent
// is parsed correctly and the result is used as the title.
func TestGenerateTitleNDJSONOutput(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	cmd := fakeCmdScript(t, titleOutput, 0)
	_, r := setupRunnerWithCmd(t, nil, cmd)
	// Should not panic.
	r.GenerateTitle(uuid.New(), "some prompt")
}

// ---------------------------------------------------------------------------
// runAgent additional paths
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// slugifyPrompt
// ---------------------------------------------------------------------------

func TestSlugifyPrompt(t *testing.T) {
	t.Parallel()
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

// TestParseTestVerdict checks what counts as a verdict: the last line that ends
// with one, as the test prompt asks for it, and nothing else.
func TestParseTestVerdict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, in, want string }{
		{"as asked for", "All five checks hold.\n\n**PASS**", "pass"},
		{"as asked for, failed", "The lint step is missing.\n\n**FAIL**\n", "fail"},
		{"at the end of a sentence", "The implementation is complete. **PASS**.", "pass"},
		{"after a label", "Summary of checks.\nVerdict: FAILED!", "fail"},
		{"in small letters with a sign", "result: **passed** \u2705\r\n", "pass"},
		{"with details below", "**FAIL**\n" + strings.Repeat("log line\n", 40), "fail"},
		{"the last one counts", "Expected answer is **PASS**, but tests break. **FAIL**", "fail"},
		{"after a quoted log", "FAIL\nThat was before the fix.\n**PASS**", "pass"},
		{"part of a word", "The login page has a BYPASS", ""},
		{"negated", "This does NOT PASS", ""},
		{"in the middle of a line", "**PASS** is what I would say if it built", ""},
		{"only good news", "All 10 tests passed. The code meets all requirements.", ""},
		{"a log of go test", "--- PASS: TestFoo (0.00s)\nok  example.com/foo  0.003s", ""},
		{"nothing", "", ""},
	} {
		if got := parseTestVerdict(tc.in, nil, nil); got != tc.want {
			t.Errorf("%s: verdict of %q = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

// TestParseTestVerdictCustomPatterns checks that the patterns of the user
// decide before the verdict line, those for a failure first.
func TestParseTestVerdictCustomPatterns(t *testing.T) {
	t.Parallel()
	pass, fail := []string{"[broken", "BUILD OK"}, []string{"[broken", "BOOM"}
	for in, want := range map[string]string{
		"BUILD OK\n**FAIL**":        "pass",
		"BOOM\n**PASS**":            "fail",
		"BUILD OK, and then BOOM":   "fail",
		"nothing of that\n**PASS**": "pass",
		"nothing at all":            "",
	} {
		if got := parseTestVerdict(in, pass, fail); got != want {
			t.Errorf("verdict of %q = %q, want %q", in, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Runner accessors
// ---------------------------------------------------------------------------

// TestRunnerEnvFile verifies that EnvFile() returns the configured env file path.
func TestRunnerEnvFile(t *testing.T) {
	t.Parallel()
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
	r := NewRunner(s, RunnerConfig{EnvFile: envFile})
	t.Cleanup(func() { r.Shutdown() })
	if r.EnvFile() != envFile {
		t.Errorf("EnvFile() = %q, want %q", r.EnvFile(), envFile)
	}
}

// TestRunnerWorktreesDir verifies that WorktreesDir() returns the configured worktrees directory.
func TestRunnerWorktreesDir(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	wtDir := filepath.Join(t.TempDir(), "worktrees")
	r := NewRunner(s, RunnerConfig{WorktreesDir: wtDir})
	t.Cleanup(func() { r.Shutdown() })
	if r.WorktreesDir() != wtDir {
		t.Errorf("WorktreesDir() = %q, want %q", r.WorktreesDir(), wtDir)
	}
}

// TestRunnerPendingGoroutines verifies PendingGoroutines() returns an empty
// slice when no background goroutines are running.
func TestRunnerPendingGoroutines(t *testing.T) {
	t.Parallel()
	_, r := setupTestRunner(t, nil)
	pending := r.PendingGoroutines()
	if len(pending) != 0 {
		t.Errorf("expected 0 pending goroutines initially, got %d: %v", len(pending), pending)
	}
}

// TestLaunchBreaker verifies the accessors of the circuit breaker.
func TestLaunchBreaker(t *testing.T) {
	t.Parallel()
	_, r := setupTestRunner(t, nil)

	// Initially circuit should be closed (Allow=true, Open=false).
	if !r.LaunchBreakerAllow() {
		t.Error("expected LaunchBreakerAllow=true initially")
	}
	if r.LaunchBreakerOpen() {
		t.Error("expected LaunchBreakerOpen=false initially")
	}
	if r.LaunchBreakerFailures() != 0 {
		t.Errorf("expected 0 failures initially, got %d", r.LaunchBreakerFailures())
	}
	if r.LaunchBreakerState() == "" {
		t.Error("expected non-empty circuit state")
	}

	// Record a failure.
	r.launchCB.RecordFailure()
	if r.LaunchBreakerFailures() != 1 {
		t.Errorf("expected 1 failure after a failure, got %d", r.LaunchBreakerFailures())
	}
}

// TestLaunchBreakerOpen_DoesNotConsumeProbe verifies that the read-only
// LaunchBreakerOpen accessor (used by the Prometheus gauge on every scrape)
// does not steal the half-open recovery probe. Before the fix it delegated to
// the mutating Allow(), so a scrape on an elapsed-open breaker performed the
// open->half-open transition itself, consuming the probe meant for a real
// launch and making the gauge flap.
func TestLaunchBreakerOpen_DoesNotConsumeProbe(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		// Trip the breaker after one failure.
		r := &Runner{launchCB: circuitbreaker.New(1, time.Minute)}
		r.launchCB.RecordFailure()

		// Wait past the open window so the half-open probe is available.
		time.Sleep(2 * time.Minute)

		// Repeated metrics scrapes must keep reading "open" and must NOT consume
		// the probe.
		for i := range 5 {
			if !r.LaunchBreakerOpen() {
				t.Fatalf("scrape %d: expected circuit to read open", i)
			}
		}

		// The real launch decision must still get the half-open probe.
		if !r.LaunchBreakerAllow() {
			t.Fatal("recovery probe was stolen by read-only scrapes; real launch blocked")
		}
	})
}

// ---------------------------------------------------------------------------
// sandboxForTask / modelFromEnvForSandbox / titleModelFromEnvForSandbox
// ---------------------------------------------------------------------------

// TestSandboxForTask_NilTask_DefaultsToDefaultHarness verifies that
// sandboxForTask with a nil task falls back to the configured default harness.
// Pinning the assertion to harness.Default() (not a literal "claude") keeps the
// decoupling contract: when the native default changes, the resolver follows.
func TestSandboxForTask_NilTask_DefaultsToDefaultHarness(t *testing.T) {
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, program("echo"))
	result := r.sandboxForTask(nil)
	if result != harness.Default() {
		t.Errorf("sandboxForTask(nil) = %q, want %q", result, harness.Default())
	}
}

// TestSandboxForTask_TaskWithSandbox verifies that sandboxForTask returns the
// sandbox set on the task.
func TestSandboxForTask_TaskWithSandbox(t *testing.T) {
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, program("echo"))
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
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, program("echo"))
	task := &store.Task{}
	result := r.sandboxForTask(task)
	if result != harness.Default() {
		t.Errorf("sandboxForTask(empty task) = %q, want %q", result, harness.Default())
	}
}

// TestModelFromEnv_NoEnvFile verifies that modelFromEnvForSandbox returns an empty
// string when no env file is configured.
func TestModelFromEnv_NoEnvFile(t *testing.T) {
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, program("echo"))
	// setupRunnerWithCmd leaves envFile empty.
	result := r.modelFromEnvForSandbox(harness.Claude)
	if result != "" {
		t.Errorf("modelFromEnvForSandbox with no env file = %q, want %q", result, "")
	}
}

// TestModelFromEnv_WithEnvFile verifies that modelFromEnvForSandbox reads the model
// from a populated env file.
func TestModelFromEnv_WithEnvFile(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	// Point to a non-existent file.
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{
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
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, program("echo"))
	result := r.titleModelFromEnvForSandbox(harness.Claude)
	if result != "" {
		t.Errorf("titleModelFromEnvForSandbox with no env file = %q, want %q", result, "")
	}
}

// TestTitleModelFromEnv_WithTitleModel verifies that titleModelFromEnvForSandbox returns
// the title-specific model when set.
func TestTitleModelFromEnv_WithTitleModel(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
		EnvFile: envFile,
	})
	t.Cleanup(func() { r.Shutdown() })
	result := r.titleModelFromEnvForSandbox(harness.Claude)
	if result != "claude-opus-4-5" {
		t.Errorf("titleModelFromEnvForSandbox fallback = %q, want %q", result, "claude-opus-4-5")
	}
}

// TestLaunchBreakerAllow_LeavesTheTrial checks the way back after agents could
// not be started: the automation asks whether an agent could be, and the launch
// that follows is still let through. One that is stopped in the middle does not
// keep others from being tried.
func TestLaunchBreakerAllow_LeavesTheTrial(t *testing.T) {
	t.Parallel()
	_, r := setupRunnerWithCmd(t, nil, fakeCmdScript(t, happyHeadlessStdout, 0))
	now := time.Now()
	r.launchCB = circuitbreaker.New(1, time.Minute, circuitbreaker.WithClock(func() time.Time { return now }))
	launch := func(ctx context.Context) error {
		_, err := r.runOn(ctx, harness.Claude, agentRun{role: "test", prompt: "go", breaker: r.launchCB, model: func(harness.ID) string { return "" }})
		return err
	}
	r.launchCB.RecordFailure()
	if r.LaunchBreakerAllow() {
		t.Fatal("an agent may be started right after the failure")
	}

	now = now.Add(2 * time.Minute)
	for range 2 { // asking twice is no different
		if !r.LaunchBreakerAllow() {
			t.Fatal("no trial after the pause")
		}
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if err := launch(stopped); !errors.Is(err, context.Canceled) {
		t.Fatalf("the trial that was stopped = %v", err)
	}

	now = now.Add(2 * time.Minute)
	if !r.LaunchBreakerAllow() {
		t.Fatal("no other trial after one that was stopped")
	}
	if err := launch(t.Context()); err != nil || r.LaunchBreakerOpen() {
		t.Errorf("the second trial = %v, breaker %s, want it closed", err, r.LaunchBreakerState())
	}
}
