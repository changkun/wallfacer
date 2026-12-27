// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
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
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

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
	s, runner := setupTestRunner(t, []string{repo})
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "work"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := task.ID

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

// ---------------------------------------------------------------------------
// CleanupWorktrees (exported)
// ---------------------------------------------------------------------------

// TestCleanupWorktreesExported verifies the exported CleanupWorktrees removes
// worktree directories and git branches.
func TestCleanupWorktreesExported(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, runner := setupTestRunner(t, []string{repo})
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "work"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := task.ID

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

// The timeline of a task ends when it is deleted or handed over. Its working copy goes
// afterwards, and that is no fault to log.
//
// It is not parallel, because it stands in for the log of the package.
func TestCleanupWorktrees_AfterTheTaskWasDeleted(t *testing.T) {
	repo := NewRepo(t)
	s, runner := setupTestRunner(t, []string{repo})
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "work"})
	if err != nil {
		t.Fatal(err)
	}
	worktrees, branch, err := runner.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTask(t.Context(), task.ID, ""); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	was := logger.Runner
	logger.Runner = slog.New(slog.NewTextHandler(&log, nil))
	defer func() { logger.Runner = was }()

	runner.CleanupWorktrees(task.ID, worktrees, branch)

	if _, err := os.Stat(worktrees[repo]); !os.IsNotExist(err) {
		t.Error("the working copy is still there:", err)
	}
	if log.Len() > 0 {
		t.Errorf("the log says:\n%s", log.String())
	}
}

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
		_, err := r.runOn(ctx, harness.Pick{Harness: harness.Claude}, agentRun{role: "test", prompt: "go", breaker: r.launchCB})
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
