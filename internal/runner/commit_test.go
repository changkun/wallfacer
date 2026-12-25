// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// validStreamJSON is a minimal well-formed stream-json result object that
// generateCommitMessage expects to receive from the agent.
const validStreamJSON = `{"result":"Add authentication endpoint","session_id":"abc123","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.001}`

// ---------------------------------------------------------------------------
// generateCommitMessage unit tests
// ---------------------------------------------------------------------------

// TestGenerateCommitMessageSuccess verifies that a valid stream-json response
// from the agent is parsed and its result returned as the commit message.
func TestGenerateCommitMessageSuccess(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, validStreamJSON, 0)
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	msg, err := runner.generateCommitMessage(context.Background(), uuid.New(), "Add authentication", "auth.go | 50 ++++", "")
	if err != nil {
		t.Fatalf("generateCommitMessage error: %v", err)
	}

	const want = "Add authentication endpoint"
	if msg != want {
		t.Fatalf("expected %q, got %q", want, msg)
	}
}

func TestGenerateCommitMessageErrorsOnInvalidOutput(t *testing.T) {
	t.Parallel()
	_, runner := setupRunnerWithCmd(t, nil, program("echo")) // outputs its args, not valid JSON

	_, err := runner.generateCommitMessage(context.Background(), uuid.New(), "Fix the login bug", "login.go | 3 +-", "")
	if err == nil {
		t.Fatal("expected error for invalid commit message output")
	}
	if !IsCommitMessageGenerationError(err) {
		t.Fatalf("expected commit message generation error, got %v", err)
	}
}

func TestGenerateCommitMessageErrorsOnCommandError(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, "", 1) // exits 1 with empty output
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	_, err := runner.generateCommitMessage(context.Background(), uuid.New(), "Refactor database layer", "db/*.go | 120 ++--", "")
	if err == nil {
		t.Fatal("expected error for failed commit message command")
	}
	if !IsCommitMessageGenerationError(err) {
		t.Fatalf("expected commit message generation error, got %v", err)
	}
}

func TestGenerateCommitMessageErrorsOnBlankResult(t *testing.T) {
	t.Parallel()
	blankResult := `{"result":"","session_id":"abc","stop_reason":"end_turn","is_error":false}`
	cmd := fakeCmdScript(t, blankResult, 0)
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	_, err := runner.generateCommitMessage(context.Background(), uuid.New(), "Update configuration", "config.go | 5 +-", "")
	if err == nil {
		t.Fatal("expected error for blank commit message result")
	}
}

// TestGenerateCommitMessageMultiline verifies that a multiline commit message
// (subject + blank line + body) produced by the agent is returned intact.
func TestGenerateCommitMessageMultiline(t *testing.T) {
	t.Parallel()
	// JSON \n sequences decode to real newlines via json.Unmarshal.
	multilineResult := `{"result":"Add auth endpoint\n\nImplements OAuth2 flow.\nUpdates token validation.","session_id":"abc","stop_reason":"end_turn","is_error":false}`
	cmd := fakeCmdScript(t, multilineResult, 0)
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	msg, err := runner.generateCommitMessage(context.Background(), uuid.New(), "Add auth", "auth.go | 80 ++++", "")
	if err != nil {
		t.Fatalf("generateCommitMessage error: %v", err)
	}

	if !strings.Contains(msg, "Add auth endpoint") {
		t.Fatalf("expected subject line in message, got: %q", msg)
	}
	if !strings.Contains(msg, "OAuth2") {
		t.Fatalf("expected body text in message, got: %q", msg)
	}
}

// TestGenerateCommitMessageNDJSON verifies that stream-json (NDJSON) output —
// where each turn is its own JSON line — is handled by finding the last valid
// JSON object in the stream, which contains the final result.
func TestGenerateCommitMessageNDJSON(t *testing.T) {
	t.Parallel()
	ndjson := `{"type":"system","subtype":"init"}
{"type":"assistant","content":"thinking..."}
{"result":"Fix null pointer dereference","session_id":"abc","stop_reason":"end_turn","is_error":false}`
	cmd := fakeCmdScript(t, ndjson, 0)
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	msg, err := runner.generateCommitMessage(context.Background(), uuid.New(), "Fix crash", "main.go | 2 +-", "")
	if err != nil {
		t.Fatalf("generateCommitMessage error: %v", err)
	}

	const want = "Fix null pointer dereference"
	if msg != want {
		t.Fatalf("expected %q from NDJSON output, got %q", want, msg)
	}
}

// TestGenerateCommitMessageStripsPreambleAndFence is a regression test for a
// task whose generated commit message was committed verbatim as a
// conversational preamble plus an unterminated markdown code fence wrapping the
// real message (commit ac04fc9d). The boundary must return only the clean
// subject and body.
func TestGenerateCommitMessageStripsPreambleAndFence(t *testing.T) {
	t.Parallel()
	const dirty = "The diff wasn't captured in git yet. Based on the task description (add a \"new chat\" button next to the popup, remove the clear button from top right), here is the commit message:\n\n```\n" +
		"feat(frontend): surface new-chat button in popup, drop clear button\n\n" +
		"Add a new-chat button directly in the SpecChatPopup header so users\n" +
		"can start a fresh thread without opening the thread title menu.\n"
	payload, err := json.Marshal(map[string]any{
		"result":      dirty,
		"session_id":  "abc",
		"stop_reason": "end_turn",
		"is_error":    false,
	}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	cmd := fakeCmdScript(t, string(payload), 0)
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	msg, err := runner.generateCommitMessage(context.Background(), uuid.New(), "add new-chat button", "frontend/x.vue | 10 ++--", "")
	if err != nil {
		t.Fatalf("generateCommitMessage error: %v", err)
	}

	const wantSubject = "feat(frontend): surface new-chat button in popup, drop clear button"
	if !strings.HasPrefix(msg, wantSubject) {
		t.Fatalf("expected message to start with clean subject; got:\n%q", msg)
	}
	if strings.Contains(msg, "```") {
		t.Fatalf("expected code fence to be stripped; got:\n%q", msg)
	}
	if strings.Contains(msg, "diff wasn't captured") {
		t.Fatalf("expected preamble to be stripped; got:\n%q", msg)
	}
}

// TestSanitizeCommitMessage exercises the fence/preamble extraction edge cases,
// most importantly that a legitimate message whose body contains a fenced
// snippet is left intact (the fence must not be unwrapped when a real subject
// line precedes it).
func TestSanitizeCommitMessage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain message untouched",
			in:   "internal/runner: fix commit message\n\nDetails here.",
			want: "internal/runner: fix commit message\n\nDetails here.",
		},
		{
			name: "surrounding backticks trimmed",
			in:   "`internal/runner: fix thing`",
			want: "internal/runner: fix thing",
		},
		{
			name: "preamble plus unterminated fence",
			in:   "Here is the commit message:\n\n```\ninternal/runner: fix thing\n\nBody line.\n",
			want: "internal/runner: fix thing\n\nBody line.",
		},
		{
			name: "fence as first line",
			in:   "```\ninternal/runner: fix thing\n```",
			want: "internal/runner: fix thing",
		},
		{
			name: "language-tagged fence",
			in:   "```text\ninternal/runner: fix thing\n```",
			want: "internal/runner: fix thing",
		},
		{
			name: "body with fenced snippet kept intact",
			in:   "internal/foo: add example\n\nUsage:\n\n```\nfoo --bar\n```",
			want: "internal/foo: add example\n\nUsage:\n\n```\nfoo --bar\n```",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeCommitMessage(tt.in); got != tt.want {
				t.Fatalf("sanitizeCommitMessage()\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// hostStageAndCommit integration tests
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Commit pipeline span event tests
// ---------------------------------------------------------------------------

// collectSpanKeys scans a slice of events and returns two maps — one for
// span_start events and one for span_end events — keyed by phase+label.
func collectSpanKeys(events []store.TaskEvent) (started, ended map[[2]string]bool) {
	started = map[[2]string]bool{}
	ended = map[[2]string]bool{}
	for _, ev := range events {
		if ev.EventType != store.EventTypeSpanStart && ev.EventType != store.EventTypeSpanEnd {
			continue
		}
		var d store.SpanData
		if err := json.Unmarshal(ev.Data, &d, jsonopt.Read); err != nil {
			continue
		}
		key := [2]string{d.Phase, d.Label}
		if ev.EventType == store.EventTypeSpanStart {
			started[key] = true
		} else {
			ended[key] = true
		}
	}
	return started, ended
}

// TestCommitPipelineEmitsStageRebaseMergeCleanupSpans verifies that the
// commit pipeline emits span_start/span_end pairs for all three phases:
// commit/stage, commit/rebase_merge, and commit/cleanup.
// It also verifies that cleanupWorktrees emits a worktree_cleanup span.
func TestCommitPipelineEmitsStageRebaseMergeCleanupSpans(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	cmd := fakeCmdScript(t, validStreamJSON, 0) // for commit message generation

	s, runner := setupRunnerWithCmd(t, []string{repo}, cmd)

	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test commit spans", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	// Set up worktrees and persist them so Commit can read them.
	worktreePaths, branchName, err := runner.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskWorktrees(ctx, task.ID, worktreePaths, branchName); err != nil {
		t.Fatal(err)
	}

	// Make a change in the worktree so there is something to commit.
	wt := worktreePaths[repo]
	if err := os.WriteFile(filepath.Join(wt, "feature.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := runner.Commit(task.ID, "sess1"); err != nil {
		t.Fatalf("Commit error: %v", err)
	}

	events, err := s.GetEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	started, ended := collectSpanKeys(events)

	// All three commit pipeline phases must have matching start/end pairs.
	for _, wantKey := range [][2]string{
		{"commit", "stage"},
		{"commit", "rebase_merge"},
		{"commit", "cleanup"},
	} {
		if !started[wantKey] {
			t.Errorf("missing span_start for phase=%q label=%q", wantKey[0], wantKey[1])
		}
		if !ended[wantKey] {
			t.Errorf("missing span_end for phase=%q label=%q", wantKey[0], wantKey[1])
		}
	}

	// cleanupWorktrees must emit its own worktree_cleanup span.
	cleanupKey := [2]string{"worktree_cleanup", "worktree_cleanup"}
	if !started[cleanupKey] {
		t.Error("missing span_start for worktree_cleanup")
	}
	if !ended[cleanupKey] {
		t.Error("missing span_end for worktree_cleanup")
	}
}

// ---------------------------------------------------------------------------
// generateCommitMessage cancellation tests
// ---------------------------------------------------------------------------

// TestGenerateCommitMessageRespectsCallerContext verifies that
// generateCommitMessage returns promptly when the caller-supplied context is
// cancelled.
func TestGenerateCommitMessageRespectsCallerContext(t *testing.T) {
	t.Parallel()
	cmd := fakeBlockingCmd(t)
	_, runner := setupRunnerWithCmd(t, nil, cmd)

	taskID := uuid.New()
	ctx, cancel := context.WithCancel(context.Background())

	type result struct {
		msg string
		err error
	}
	done := make(chan result, 1)
	go func() {
		msg, err := runner.generateCommitMessage(ctx, taskID, "Add feature", "feature.go | 10 ++++", "")
		done <- result{msg, err}
	}()

	WaitUntil(t, "the agent runs", func() bool {
		infos, err := runner.ListProcesses()
		return err == nil && len(infos) == 1
	})
	cancel()

	select {
	case res := <-done:
		if res.err == nil {
			t.Fatal("expected an error after context cancellation, got nil")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("generateCommitMessage did not return after context cancellation — caller ctx not respected")
	}
}

// ---------------------------------------------------------------------------
// MaybeAutoPushWorkspace unit tests (task-free auto-push for planning commits)
// ---------------------------------------------------------------------------

func newRunnerWithEnvFile(t *testing.T, envContent string) *Runner {
	t.Helper()
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte(envContent), 0644); err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	worktreesDir := filepath.Join(t.TempDir(), "worktrees")
	if err := os.MkdirAll(worktreesDir, 0755); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(s, RunnerConfig{EnvFile: envFile, WorktreesDir: worktreesDir})
	t.Cleanup(func() { r.Shutdown() })
	return r
}

// TestMaybeAutoPushWorkspace_NoEnvFile verifies no-op when envFile is empty.
func TestMaybeAutoPushWorkspace_NoEnvFile(t *testing.T) {
	t.Parallel()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	worktreesDir := filepath.Join(t.TempDir(), "worktrees")
	if err := os.MkdirAll(worktreesDir, 0755); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(s, RunnerConfig{EnvFile: "", WorktreesDir: worktreesDir})
	t.Cleanup(func() { r.Shutdown() })
	// Must not panic when envFile is not configured.
	r.MaybeAutoPushWorkspace(context.Background(), t.TempDir())
}

// TestMaybeAutoPushWorkspace_DisabledIsNoOp verifies no-op when WALLFACER_AUTO_PUSH=false.
func TestMaybeAutoPushWorkspace_DisabledIsNoOp(t *testing.T) {
	t.Parallel()
	r := newRunnerWithEnvFile(t, "WALLFACER_AUTO_PUSH=false\n")
	repo := NewRepo(t)
	// Even if the repo is a valid git repo, auto-push disabled → no action.
	r.MaybeAutoPushWorkspace(context.Background(), repo)
}

// TestMaybeAutoPushWorkspace_NonGitDirIsNoOp verifies no-op for non-git directories.
func TestMaybeAutoPushWorkspace_NonGitDirIsNoOp(t *testing.T) {
	t.Parallel()
	r := newRunnerWithEnvFile(t, "WALLFACER_AUTO_PUSH=true\nWALLFACER_AUTO_PUSH_THRESHOLD=1\n")
	r.MaybeAutoPushWorkspace(context.Background(), t.TempDir())
}

// TestMaybeAutoPushWorkspace_NoRemoteIsNoOp verifies no-op when the repo has no remote.
func TestMaybeAutoPushWorkspace_NoRemoteIsNoOp(t *testing.T) {
	t.Parallel()
	r := newRunnerWithEnvFile(t, "WALLFACER_AUTO_PUSH=true\nWALLFACER_AUTO_PUSH_THRESHOLD=1\n")
	repo := NewRepo(t) // no remote configured
	r.MaybeAutoPushWorkspace(context.Background(), repo)
}

// TestMaybeAutoPushWorkspace_PushesWhenAhead verifies that MaybeAutoPushWorkspace
// pushes when the workspace is ahead of its upstream by at least the threshold.
func TestMaybeAutoPushWorkspace_PushesWhenAhead(t *testing.T) {
	t.Parallel()
	r := newRunnerWithEnvFile(t, "WALLFACER_AUTO_PUSH=true\nWALLFACER_AUTO_PUSH_THRESHOLD=1\n")

	// Create a bare remote and a local repo that tracks it.
	origin := t.TempDir()
	gitRun(t, origin, "init", "--bare", "-b", "main")
	repo := NewRepo(t)
	gitRun(t, repo, "remote", "add", "origin", origin)
	gitRun(t, repo, "push", "-u", "origin", "main")

	// Make a local commit so the repo is 1 ahead of origin.
	if err := os.WriteFile(filepath.Join(repo, "spec.md"), []byte("# spec\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "add spec")

	r.MaybeAutoPushWorkspace(context.Background(), repo)

	// Verify the push reached the remote by checking origin's log.
	log := gitRun(t, origin, "log", "--oneline")
	if !strings.Contains(log, "add spec") {
		t.Errorf("expected 'add spec' commit in origin after auto-push; origin log:\n%s", log)
	}
}

// TestMaybeAutoPushWorkspace_BelowThresholdIsNoOp verifies that MaybeAutoPushWorkspace
// does not push when ahead count is below the configured threshold.
func TestMaybeAutoPushWorkspace_BelowThresholdIsNoOp(t *testing.T) {
	t.Parallel()
	// Threshold = 3; we're only 1 ahead → no push.
	r := newRunnerWithEnvFile(t, "WALLFACER_AUTO_PUSH=true\nWALLFACER_AUTO_PUSH_THRESHOLD=3\n")

	origin := t.TempDir()
	gitRun(t, origin, "init", "--bare", "-b", "main")
	repo := NewRepo(t)
	gitRun(t, repo, "remote", "add", "origin", origin)
	gitRun(t, repo, "push", "-u", "origin", "main")

	// 1 commit ahead — below threshold of 3.
	if err := os.WriteFile(filepath.Join(repo, "spec.md"), []byte("# spec\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "local only")

	r.MaybeAutoPushWorkspace(context.Background(), repo)

	// The commit must NOT be in origin.
	log, _ := gitRunMayFail(origin, "log", "--oneline")
	if strings.Contains(log, "local only") {
		t.Errorf("expected no push below threshold; origin log:\n%s", log)
	}
}

// doing is a backend whose agents do something before they answer.
type doing struct {
	executor.Backend
	do func()
}

func (p doing) Launch(ctx context.Context, spec executor.Spec) (executor.Handle, error) {
	p.do()
	return p.Backend.Launch(ctx, spec)
}

// TestSync_ResolvedConflict checks a sync whose conflict an agent resolves. The
// repository is locked meanwhile, because its stash belongs to all worktrees,
// and neither the test nor the review of the work before counts any more.
func TestSync_ResolvedConflict(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, r := setupRunnerWithCmd(t, []string{repo}, program("echo"))
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	paths, branch, err := r.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	wt := paths[repo]
	edit := func(dir, content string) {
		t.Helper()
		writeFakeFile(t, dir, "README.md", content)
		gitRun(t, dir, "commit", "-qam", "edit")
	}
	edit(wt, "task side\n")
	edit(repo, "main side\n")
	for _, err := range []error{
		s.UpdateTaskWorktrees(t.Context(), task.ID, paths, branch),
		s.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress),
		s.UpdateTaskTestRun(t.Context(), task.ID, false, "pass"),
		s.UpdateTaskReview(t.Context(), task.ID, 0, "", "/sessions/1"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	ran := false
	r.backend = doing{Backend: &MockSandboxBackend{responses: []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}}, do: func() {
		ran = true
		if mu := r.repoLock(repo); mu.TryLock() {
			mu.Unlock()
			t.Error("the repository is not locked during the sync")
		}
		gitRun(t, wt, "rebase", "-X", "theirs", "main")
	}}
	r.SyncWorktrees(task.ID, "s0", store.TaskStatusWaiting)
	got, err := s.GetTask(t.Context(), task.ID)
	if err != nil || got.Status != store.TaskStatusWaiting || !ran {
		t.Fatalf("status %s, %v, the resolver ran: %v", got.Status, err, ran)
	}
	if got.LastTestResult != "" || got.ReviewOutcome != "" {
		t.Errorf("test %q, review %q, want both gone", got.LastTestResult, got.ReviewOutcome)
	}
}
