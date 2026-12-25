// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cache"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// patchTaskAction issues PATCH /api/tasks/{id} with the given JSON body
// and invokes UpdateTask, returning the recorder. Tests use it after the
// cancel/archive/unarchive/restore POSTs were folded into PATCH
// (status=cancelled, archived=true/false, deleted=false respectively).
func patchTaskAction(t *testing.T, h *Handler, id uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+id.String(), strings.NewReader(body))
	req.SetPathValue("id", id.String())
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, id)
	return w
}

// jsonObj builds a JSON object string with properly escaped values.
// Usage: jsonObj("workspace", repo, "branch", "main")
func jsonObj(kvs ...string) string {
	m := make(map[string]any, len(kvs)/2)
	for i := 0; i < len(kvs)-1; i += 2 {
		m[kvs[i]] = kvs[i+1]
	}
	b, _ := json.Marshal(m, jsonopt.Write)
	return string(b)
}

// gitRun runs a git command in dir and fails the test on error.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestIsValidBranchName covers branch-name validation, in particular rejecting
// leading-dash names that git would interpret as flags (the value is passed
// positionally to `git checkout`/`checkout -b` with no "--" separator).
func TestIsValidBranchName(t *testing.T) {
	t.Parallel()
	valid := []string{"main", "feature/x", "task/1234", "release-1.2", "a"}
	for _, b := range valid {
		if !isValidBranchName(b) {
			t.Errorf("expected %q to be valid", b)
		}
	}
	invalid := []string{"", "-f", "--orphan", "-", "a..b", "with space", "tab\tname", "new\nline"}
	for _, b := range invalid {
		if isValidBranchName(b) {
			t.Errorf("expected %q to be rejected", b)
		}
	}
}

// setupRepo creates a temporary git repo with an initial commit on "main".
func setupRepo(t *testing.T) string {
	t.Helper()
	return testrepo.New(t, "file.txt", "initial\n")
}

// newTestHandler creates a Handler backed by a temp-dir store and minimal runner.
func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{AgentNice: -1})
	// Cleanups run in LIFO order (last registered runs first).
	// Order: remove store dir → wait compaction → wait background → shutdown.
	t.Cleanup(s.WaitCompaction)
	t.Cleanup(r.Shutdown)

	return newHandler(t, s, r, t.TempDir(), nil, nil)
}

func newStaticWorkspaceHandler(t *testing.T, workspaces []string) *Handler {
	t.Helper()
	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		AgentNice:  -1,
		EnvFile:    envPath,
		Workspaces: workspaces,
	})
	t.Cleanup(s.WaitCompaction)
	t.Cleanup(r.Shutdown)

	return newHandler(t, s, r, t.TempDir(), workspaces, nil)
}

// diffResponse is the JSON shape returned by TaskDiff.
type diffResponse struct {
	Diff         string         `json:"diff"`
	BehindCounts map[string]int `json:"behind_counts"`
}

type gitWorkspaceConflictResponse struct {
	Error struct {
		Code    string `json:"code"`
		Details struct {
			BlockingTasks []gitBlockingTask `json:"blocking_tasks"`
		} `json:"details"`
	} `json:"error"`
}

func callTaskDiff(t *testing.T, h *Handler, taskID uuid.UUID) diffResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+taskID.String()+"/diff", nil)
	w := httptest.NewRecorder()
	h.TaskDiff(w, req, taskID)
	if w.Code != http.StatusOK {
		t.Fatalf("TaskDiff returned %d: %s", w.Code, w.Body.String())
	}
	var resp diffResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal diff response: %v", err)
	}
	return resp
}

func TestTaskDiffShowsOnlyTaskChanges(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	// Create worktree for task A.
	wtA := filepath.Join(t.TempDir(), "wt-a")
	gitRun(t, repo, "worktree", "add", "-b", "task-a", wtA, "HEAD")

	// Create worktree for task B.
	wtB := filepath.Join(t.TempDir(), "wt-b")
	gitRun(t, repo, "worktree", "add", "-b", "task-b", wtB, "HEAD")

	// Task A makes a change and commits.
	_ = os.WriteFile(filepath.Join(wtA, "a.txt"), []byte("from task A\n"), 0644)

	gitRun(t, wtA, "add", ".")
	gitRun(t, wtA, "commit", "-m", "task A commit")

	// Task B makes a different change and commits.
	_ = os.WriteFile(filepath.Join(wtB, "b.txt"), []byte("from task B\n"), 0644)

	gitRun(t, wtB, "add", ".")
	gitRun(t, wtB, "commit", "-m", "task B commit")

	// Merge task A into main (simulating task A completing).
	gitRun(t, repo, "merge", "--ff-only", "task-a")

	// Create store tasks with worktree paths.
	taskB, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task B", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, taskB.ID, map[string]string{repo: wtB}, "task-b")

	// Get diff for task B — should only show b.txt, NOT the inverse of a.txt.
	resp := callTaskDiff(t, h, taskB.ID)

	if !strings.Contains(resp.Diff, "b.txt") {
		t.Error("expected diff to contain b.txt (task B's change)")
	}
	if strings.Contains(resp.Diff, "a.txt") {
		t.Error("diff should NOT contain a.txt (task A's change merged to main)")
	}
}

func TestTaskDiffIncludesUncommittedChanges(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")

	// Make uncommitted change.
	_ = os.WriteFile(filepath.Join(wtDir, "file.txt"), []byte("modified\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

	resp := callTaskDiff(t, h, task.ID)

	if !strings.Contains(resp.Diff, "modified") {
		t.Error("expected diff to include uncommitted changes")
	}
}

func TestTaskDiffIncludesUntrackedFiles(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")

	// Add an untracked file.
	_ = os.WriteFile(filepath.Join(wtDir, "new-file.txt"), []byte("new content\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

	resp := callTaskDiff(t, h, task.ID)

	if !strings.Contains(resp.Diff, "new-file.txt") {
		t.Error("expected diff to include untracked file new-file.txt")
	}
}

// TestTaskDiffUntrackedFileSeparation verifies that each file in the diff
// starts on its own line, even when a tracked diff is followed by untracked
// file diffs. This is a regression test: cmdexec.Output() trims trailing
// newlines, so naive concatenation would glue "diff --git" headers together
// and break per-file splitting in the frontend.
func TestTaskDiffUntrackedFileSeparation(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-sep", wtDir, "HEAD")

	// Modify a tracked file.
	_ = os.WriteFile(filepath.Join(wtDir, "init.txt"), []byte("modified\n"), 0644)
	// Add two untracked files.
	_ = os.WriteFile(filepath.Join(wtDir, "untracked-a.txt"), []byte("aaa\n"), 0644)
	_ = os.WriteFile(filepath.Join(wtDir, "untracked-b.txt"), []byte("bbb\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task-sep")

	resp := callTaskDiff(t, h, task.ID)

	// Every "diff --git" header must appear at the start of a line.
	for i, line := range strings.Split(resp.Diff, "\n") {
		if idx := strings.Index(line, "diff --git"); idx > 0 {
			t.Errorf("line %d: 'diff --git' not at start of line (offset %d): %s", i, idx, line)
		}
	}

	// All three files must appear as separate diff sections.
	for _, name := range []string{"init.txt", "untracked-a.txt", "untracked-b.txt"} {
		if !strings.Contains(resp.Diff, name) {
			t.Errorf("expected diff to contain %s", name)
		}
	}
}

func TestTaskDiffEmptyWhenNoChanges(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

	resp := callTaskDiff(t, h, task.ID)

	if resp.Diff != "" {
		t.Errorf("expected empty diff, got: %s", resp.Diff)
	}
}

func TestTaskDiffFallbackToCommitHashes(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	// Record current HEAD as base.
	baseHash := gitRun(t, repo, "rev-parse", "HEAD")

	// Make a commit to simulate task work.
	_ = os.WriteFile(filepath.Join(repo, "task-work.txt"), []byte("task\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "task work")
	commitHash := gitRun(t, repo, "rev-parse", "HEAD")

	// Create task pointing to a non-existent worktree path, with commit hashes set.
	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	nonexistent := filepath.Join(t.TempDir(), "gone")
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: nonexistent}, "task")

	_ = h.currentStore().UpdateTaskCommitHashes(ctx, task.ID, map[string]string{repo: commitHash})

	_ = h.currentStore().UpdateTaskBaseCommitHashes(ctx, task.ID, map[string]string{repo: baseHash})

	resp := callTaskDiff(t, h, task.ID)

	if !strings.Contains(resp.Diff, "task-work.txt") {
		t.Error("expected fallback diff to show task-work.txt")
	}
}

func TestTaskDiffFallbackBranchUseMergeBase(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	// Create a task branch with commits, then advance main.
	gitRun(t, repo, "checkout", "-b", "task-x")
	_ = os.WriteFile(filepath.Join(repo, "task-x.txt"), []byte("task X\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "task X commit")
	gitRun(t, repo, "checkout", "main")

	// Advance main with a different change.
	_ = os.WriteFile(filepath.Join(repo, "main-advance.txt"), []byte("main\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "main advance")

	// Task with worktree gone, but branch exists with commits ahead.
	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	nonexistent := filepath.Join(t.TempDir(), "gone")
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: nonexistent}, "task-x")

	resp := callTaskDiff(t, h, task.ID)

	// Should show task-x.txt (the task's change).
	if !strings.Contains(resp.Diff, "task-x.txt") {
		t.Error("expected fallback branch diff to show task-x.txt")
	}
	// Should NOT show main-advance.txt (main's change that the task doesn't have).
	if strings.Contains(resp.Diff, "main-advance.txt") {
		t.Error("fallback branch diff should NOT contain main-advance.txt")
	}
}

// TestTaskDiffAfterCommitPipeline verifies that TaskDiff returns the correct
// diff using stored commit hashes after the commit pipeline has run and cleaned
// up worktrees. Specifically tests that the diff works when the original repo
// is NOT on the default branch.
func TestTaskDiffAfterCommitPipeline(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	// Record the initial main HEAD as base.
	baseHash := gitRun(t, repo, "rev-parse", "HEAD")

	// Create a feature branch and switch to it (simulates user not being on main).
	gitRun(t, repo, "checkout", "-b", "user-feature")
	_ = os.WriteFile(filepath.Join(repo, "user-work.txt"), []byte("user work\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "user feature commit")

	// Go back to main and simulate a task commit.
	gitRun(t, repo, "checkout", "main")
	_ = os.WriteFile(filepath.Join(repo, "task-work.txt"), []byte("task output\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "wallfacer: task work")
	commitHash := gitRun(t, repo, "rev-parse", "HEAD")

	// Switch back to the feature branch (repo HEAD is NOT on main).
	gitRun(t, repo, "checkout", "user-feature")

	// Create a task with worktree gone (cleaned up after commit pipeline),
	// but with correct commit hashes stored using the defBranch ref.
	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	nonexistent := filepath.Join(t.TempDir(), "cleaned-up")
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: nonexistent}, "task-branch")

	_ = h.currentStore().UpdateTaskCommitHashes(ctx, task.ID, map[string]string{repo: commitHash})

	_ = h.currentStore().UpdateTaskBaseCommitHashes(ctx, task.ID, map[string]string{repo: baseHash})

	resp := callTaskDiff(t, h, task.ID)

	// Should show the task's work.
	if !strings.Contains(resp.Diff, "task-work.txt") {
		t.Error("expected diff to show task-work.txt")
	}
	// Should NOT show the user's feature branch work.
	if strings.Contains(resp.Diff, "user-work.txt") {
		t.Error("diff should NOT contain user-work.txt (user's feature branch)")
	}
}

// TestTaskDiffNonGitWorkspaceStoredDiff verifies that TaskDiff returns stored
// snapshot diffs for non-git workspaces after the commit pipeline has run.
func TestTaskDiffNonGitWorkspaceStoredDiff(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	// Use a plain (non-git) directory as the workspace.
	ws := t.TempDir()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "non-git test", Timeout: 5})
	nonexistent := filepath.Join(t.TempDir(), "cleaned-up-snapshot")
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{ws: nonexistent}, "task-branch")

	// Simulate stored snapshot diff (as the commit pipeline would have captured).
	storedDiff := "diff --git a/file.txt b/file.txt\n--- a/file.txt\n+++ b/file.txt\n@@ -1 +1 @@\n-original\n+modified\n"
	_ = h.currentStore().UpdateTaskSnapshotDiffs(ctx, task.ID, map[string]string{ws: storedDiff})

	resp := callTaskDiff(t, h, task.ID)

	if resp.Diff != storedDiff {
		t.Errorf("expected stored snapshot diff, got: %q", resp.Diff)
	}
}

// TestTaskDiffNonGitWorkspaceLiveSnapshot verifies that TaskDiff computes a
// live diff from the snapshot git repo when it still exists (active task).
func TestTaskDiffNonGitWorkspaceLiveSnapshot(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	// Use a plain (non-git) directory as the workspace.
	ws := t.TempDir()

	// Create a snapshot with an initial commit (simulating setupNonGitSnapshot).
	snapshotPath := filepath.Join(t.TempDir(), "snapshot")
	_ = os.MkdirAll(snapshotPath, 0755)
	_ = os.WriteFile(filepath.Join(snapshotPath, "file.txt"), []byte("original\n"), 0644)
	gitRun(t, snapshotPath, "init")
	gitRun(t, snapshotPath, "config", "user.email", "test@example.com")
	gitRun(t, snapshotPath, "config", "user.name", "Test")
	gitRun(t, snapshotPath, "add", "-A")
	gitRun(t, snapshotPath, "commit", "-m", "wallfacer: initial snapshot")

	// Simulate agent changes in the snapshot.
	_ = os.WriteFile(filepath.Join(snapshotPath, "file.txt"), []byte("modified\n"), 0644)
	gitRun(t, snapshotPath, "add", "-A")
	gitRun(t, snapshotPath, "commit", "-m", "agent changes")

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "non-git live test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{ws: snapshotPath}, "task-branch")

	resp := callTaskDiff(t, h, task.ID)

	if !strings.Contains(resp.Diff, "file.txt") {
		t.Error("expected diff to contain file.txt")
	}
	if !strings.Contains(resp.Diff, "-original") {
		t.Error("expected diff to show removal of 'original'")
	}
	if !strings.Contains(resp.Diff, "+modified") {
		t.Error("expected diff to show addition of 'modified'")
	}
}

// TestGitPush_Success verifies that push succeeds when a bare remote is configured.
func TestGitPush_Success(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	// Create a bare repo to serve as the local remote.
	remoteDir := t.TempDir()
	gitRun(t, remoteDir, "init", "--bare", "-b", "main")
	gitRun(t, repo, "remote", "add", "origin", remoteDir)
	// Configure tracking so `git push` knows where to push without --set-upstream.
	gitRun(t, repo, "config", "branch.main.remote", "origin")
	gitRun(t, repo, "config", "branch.main.merge", "refs/heads/main")

	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/push", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitPush(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for successful push, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if _, ok := resp["output"]; !ok {
		t.Error("expected 'output' field in push response")
	}
}

// TestGitPush_FailsWithoutRemote verifies that push returns 500 when no remote is configured.
func TestGitPush_FailsWithoutRemote(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/push", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitPush(w, req)

	// git push with no remote configured exits non-zero → 500.
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 for push without remote, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGitRebaseOnMain_RejectsWhenTasksInProgress verifies that rebase-on-main
// is refused while any task is in_progress.
func TestGitRebaseOnMain_RejectsWhenTasksInProgress(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})
	_ = h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: filepath.Join(t.TempDir(), "wt")}, "task-branch")

	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 when tasks are in progress, got %d", w.Code)
	}
	var resp gitWorkspaceConflictResponse
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode conflict response: %v", err)
	}
	if len(resp.Error.Details.BlockingTasks) != 1 || resp.Error.Details.BlockingTasks[0].ID != task.ID.String() {
		t.Fatalf("unexpected blocking tasks: %+v", resp.Error.Details.BlockingTasks)
	}
}

func TestGitSyncWorkspace_DoesNotBlockForUnrelatedWorkspaceTask(t *testing.T) {
	t.Parallel()
	repoA := setupRepo(t)
	repoB := setupRepo(t)
	h := newStaticWorkspaceHandler(t, []string{repoA, repoB})
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "other workspace task", Timeout: 15})
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}
	if err := h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repoB: filepath.Join(t.TempDir(), "wt-b")}, "task-b"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	body := jsonObj("workspace", repoA)
	req := httptest.NewRequest(http.MethodPost, "/api/git/sync", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitSyncWorkspace(w, req)

	if w.Code == http.StatusConflict {
		t.Fatalf("expected unrelated workspace task not to block, got 409: %s", w.Body.String())
	}
}

func TestGitCheckout_BlocksWaitingTaskWithWorkspaceWorktree(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "waiting task", Timeout: 15})
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: filepath.Join(t.TempDir(), "wt")}, "task-waiting"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("UpdateTaskStatus waiting: %v", err)
	}

	body := jsonObj("workspace", repo, "branch", "main")
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCheckout(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	var resp gitWorkspaceConflictResponse
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode conflict response: %v", err)
	}
	if len(resp.Error.Details.BlockingTasks) != 1 {
		t.Fatalf("expected 1 blocking task, got %+v", resp.Error.Details.BlockingTasks)
	}
	if resp.Error.Details.BlockingTasks[0].Status != string(store.TaskStatusWaiting) {
		t.Fatalf("expected waiting blocker, got %+v", resp.Error.Details.BlockingTasks[0])
	}
}

func TestGitCreateBranch_DoesNotBlockFailedTaskWithoutWorktree(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "failed task", Timeout: 15})
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusFailed); err != nil {
		t.Fatalf("UpdateTaskStatus failed: %v", err)
	}

	body := jsonObj("workspace", repo, "branch", "new-feature")
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code == http.StatusConflict {
		t.Fatalf("expected failed task without worktree not to block, got 409: %s", w.Body.String())
	}
}

func TestGitCreateBranch_DoesNotBlockFailedTaskWithMissingWorktreeDir(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "failed task", Timeout: 15})
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	missingWorktree := filepath.Join(t.TempDir(), "missing-worktree")
	if err := h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: missingWorktree}, "task-failed"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusFailed); err != nil {
		t.Fatalf("UpdateTaskStatus failed: %v", err)
	}

	body := jsonObj("workspace", repo, "branch", "new-feature")
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code == http.StatusConflict {
		t.Fatalf("expected failed task with missing worktree dir not to block, got 409: %s", w.Body.String())
	}
}

func TestGitRebaseOnMain_BlocksOnlyTargetedWorkspace(t *testing.T) {
	t.Parallel()
	repoA := setupRepo(t)
	repoB := setupRepo(t)
	h := newStaticWorkspaceHandler(t, []string{repoA, repoB})
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "repo B task", Timeout: 15})
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repoB: filepath.Join(t.TempDir(), "wt-b")}, "task-b"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}

	bodyA := jsonObj("workspace", repoA)
	reqA := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(bodyA))
	wA := httptest.NewRecorder()
	h.GitRebaseOnMain(wA, reqA)
	if wA.Code == http.StatusConflict {
		t.Fatalf("expected repo A rebase not to be blocked by repo B task, got 409: %s", wA.Body.String())
	}

	bodyB := jsonObj("workspace", repoB)
	reqB := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(bodyB))
	wB := httptest.NewRecorder()
	h.GitRebaseOnMain(wB, reqB)
	if wB.Code != http.StatusConflict {
		t.Fatalf("expected repo B rebase to be blocked, got %d: %s", wB.Code, wB.Body.String())
	}
}

// TestGitBranches_IncludesMainBranch verifies that the main branch appears in
// the branch list and is identified as current.
func TestGitBranches_IncludesMainBranch(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	req := httptest.NewRequest(http.MethodGet, "/api/git/branches?workspace="+repo, nil)
	w := httptest.NewRecorder()
	h.GitBranches(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	branches, ok := resp["branches"].([]any)
	if !ok {
		t.Fatalf("expected branches array, got %T", resp["branches"])
	}
	found := false
	for _, b := range branches {
		if b.(string) == "main" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'main' in branches list: %v", branches)
	}
	if current, ok := resp["current"].(string); !ok || current != "main" {
		t.Errorf("expected current='main', got %v", resp["current"])
	}
}

// TestGitBranches_IncludesMultipleBranches verifies that extra branches are all returned.
func TestGitBranches_IncludesMultipleBranches(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	gitRun(t, repo, "branch", "feature-a")
	gitRun(t, repo, "branch", "feature-b")

	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	req := httptest.NewRequest(http.MethodGet, "/api/git/branches?workspace="+repo, nil)
	w := httptest.NewRecorder()
	h.GitBranches(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	branches, _ := resp["branches"].([]any)
	if len(branches) < 3 {
		t.Errorf("expected at least 3 branches (main + feature-a + feature-b), got %d: %v", len(branches), branches)
	}
	names := make(map[string]bool)
	for _, b := range branches {
		names[b.(string)] = true
	}
	for _, want := range []string{"main", "feature-a", "feature-b"} {
		if !names[want] {
			t.Errorf("expected branch %q in list", want)
		}
	}
}

// TestGitCheckout_Success verifies that checking out an existing branch succeeds.
func TestGitCheckout_Success(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	// Create an extra branch to switch to.
	gitRun(t, repo, "branch", "other-branch")

	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	body := jsonObj("workspace", repo, "branch", "other-branch")
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCheckout(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]string
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp["branch"] != "other-branch" {
		t.Errorf("expected branch='other-branch', got %q", resp["branch"])
	}
	// Confirm the working tree actually switched.
	current := gitRun(t, repo, "branch", "--show-current")
	if current != "other-branch" {
		t.Errorf("git HEAD should be 'other-branch', got %q", current)
	}
}

// TestGitCreateBranch_Success verifies that a new branch is created and checked out.
func TestGitCreateBranch_Success(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	body := jsonObj("workspace", repo, "branch", "new-feature")
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]string
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp["branch"] != "new-feature" {
		t.Errorf("expected branch='new-feature', got %q", resp["branch"])
	}
	// Confirm the working tree is on the new branch.
	current := gitRun(t, repo, "branch", "--show-current")
	if current != "new-feature" {
		t.Errorf("expected to be on 'new-feature', got %q", current)
	}
}

// TestGitSyncWorkspace_FailsWithNoUpstream verifies sync returns 500 when the
// workspace has no configured remote.
func TestGitSyncWorkspace_FailsWithNoUpstream(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/sync", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitSyncWorkspace(w, req)

	// git fetch with no remote configured exits non-zero → 500.
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 when no upstream configured, got %d: %s", w.Code, w.Body.String())
	}
}

// TestDiffCacheHit verifies that a second identical request with a matching
// If-None-Match header receives HTTP 304 (served from cache, no git subprocess).
func TestDiffCacheHit(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
	_ = os.WriteFile(filepath.Join(wtDir, "change.txt"), []byte("hello\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

	// First request — cache miss, expect 200 with ETag.
	req1 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	w1 := httptest.NewRecorder()
	h.TaskDiff(w1, req1, task.ID)
	if w1.Code != http.StatusOK {
		t.Fatalf("first call: expected 200, got %d", w1.Code)
	}
	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header in first response")
	}

	// Second request with matching If-None-Match — cache hit, expect 304.
	req2 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	req2.Header.Set("If-None-Match", etag)
	w2 := httptest.NewRecorder()
	h.TaskDiff(w2, req2, task.ID)
	if w2.Code != http.StatusNotModified {
		t.Errorf("second call: expected 304, got %d", w2.Code)
	}
	if w2.Body.Len() != 0 {
		t.Errorf("304 response should have empty body, got %q", w2.Body.String())
	}

	// Request without If-None-Match still returns 200 with cached payload.
	req3 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	w3 := httptest.NewRecorder()
	h.TaskDiff(w3, req3, task.ID)
	if w3.Code != http.StatusOK {
		t.Errorf("third call (no If-None-Match): expected 200, got %d", w3.Code)
	}
	if w3.Header().Get("ETag") != etag {
		t.Errorf("expected same ETag on cache hit, got %q", w3.Header().Get("ETag"))
	}
}

// TestDiffCacheImmutable verifies that done/cancelled tasks receive
// Cache-Control: immutable and a populated ETag header.
func TestDiffCacheImmutable(t *testing.T) {
	t.Parallel()
	for _, status := range []store.TaskStatus{store.TaskStatusDone, store.TaskStatusCancelled} {
		t.Run(string(status), func(t *testing.T) {
			repo := setupRepo(t)
			h := newTestHandler(t)
			ctx := context.Background()

			wtDir := filepath.Join(t.TempDir(), "wt")
			gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
			_ = os.WriteFile(filepath.Join(wtDir, "change.txt"), []byte("done\n"), 0644)

			task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
			_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

			_ = h.currentStore().ForceUpdateTaskStatus(ctx, task.ID, status)

			req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
			w := httptest.NewRecorder()
			h.TaskDiff(w, req, task.ID)

			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			if etag := w.Header().Get("ETag"); etag == "" {
				t.Error("expected ETag header for terminal task")
			}
			cc := w.Header().Get("Cache-Control")
			if !strings.Contains(cc, "immutable") {
				t.Errorf("expected Cache-Control to contain 'immutable' for %s task, got %q", status, cc)
			}
		})
	}

	// Archived tasks are also immutable.
	t.Run("archived", func(t *testing.T) {
		repo := setupRepo(t)
		h := newTestHandler(t)
		ctx := context.Background()

		wtDir := filepath.Join(t.TempDir(), "wt")
		gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
		_ = os.WriteFile(filepath.Join(wtDir, "change.txt"), []byte("archived\n"), 0644)

		task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
		_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

		_ = h.currentStore().ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

		_ = h.currentStore().SetTaskArchived(ctx, task.ID, true)

		req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
		w := httptest.NewRecorder()
		h.TaskDiff(w, req, task.ID)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		cc := w.Header().Get("Cache-Control")
		if !strings.Contains(cc, "immutable") {
			t.Errorf("expected Cache-Control: immutable for archived task, got %q", cc)
		}
	})
}

// TestDiffCacheSkipsInProgress verifies that diff results for in_progress tasks
// are not cached, preventing stale behind_counts from being served after sync.
func TestDiffCacheSkipsInProgress(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
	_ = os.WriteFile(filepath.Join(wtDir, "change.txt"), []byte("hello\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")
	_ = h.currentStore().ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	// Fetch diff while task is in_progress — should return 200 but NOT cache.
	req1 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	w1 := httptest.NewRecorder()
	h.TaskDiff(w1, req1, task.ID)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w1.Code)
	}
	etag1 := w1.Header().Get("ETag")

	// The diff cache should NOT have an entry for this task.
	if _, ok := h.diffCache.c.Get(task.ID); ok {
		t.Error("diff result for in_progress task should not be cached")
	}

	// A second request with If-None-Match should get 200 (not 304) since
	// there is no cached entry.
	req2 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	req2.Header.Set("If-None-Match", etag1)
	w2 := httptest.NewRecorder()
	h.TaskDiff(w2, req2, task.ID)
	if w2.Code != http.StatusOK {
		t.Errorf("second call: expected 200 (no cache), got %d", w2.Code)
	}
}

// TestDiffCacheInvalidation verifies that a PATCH status change causes the next
// diff request to be a cache miss (fresh git output) rather than stale data.
func TestDiffCacheInvalidation(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
	_ = os.WriteFile(filepath.Join(wtDir, "file1.txt"), []byte("first\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

	// First diff — populate cache.
	req1 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	w1 := httptest.NewRecorder()
	h.TaskDiff(w1, req1, task.ID)
	if w1.Code != http.StatusOK {
		t.Fatalf("first call: expected 200, got %d", w1.Code)
	}
	etag1 := w1.Header().Get("ETag")

	// Add a new untracked file (diff content changes).
	_ = os.WriteFile(filepath.Join(wtDir, "file2.txt"), []byte("second\n"), 0644)

	// Without a status change, the cache is still valid — second request with
	// If-None-Match should return 304.
	req2 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	req2.Header.Set("If-None-Match", etag1)
	w2 := httptest.NewRecorder()
	h.TaskDiff(w2, req2, task.ID)
	if w2.Code != http.StatusNotModified {
		t.Errorf("before invalidation: expected 304, got %d", w2.Code)
	}

	// PATCH a status change (backlog → in_progress) — this must invalidate the cache.
	patchBody := `{"status": "in_progress"}`
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+task.ID.String(), strings.NewReader(patchBody))
	patchW := httptest.NewRecorder()
	h.UpdateTask(patchW, patchReq, task.ID)
	if patchW.Code != http.StatusOK {
		t.Fatalf("PATCH: expected 200, got %d: %s", patchW.Code, patchW.Body.String())
	}

	// After invalidation the same ETag should no longer produce 304 — git must re-run.
	req3 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	req3.Header.Set("If-None-Match", etag1)
	w3 := httptest.NewRecorder()
	h.TaskDiff(w3, req3, task.ID)
	if w3.Code != http.StatusOK {
		t.Errorf("after invalidation: expected 200 (cache miss), got %d", w3.Code)
	}
	// Fresh diff should include file2.txt (added after the initial cache population).
	var resp diffResponse
	if err := json.Unmarshal(w3.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !strings.Contains(resp.Diff, "file2.txt") {
		t.Error("expected invalidated diff to include file2.txt")
	}
}

// TestDiffCacheTTLExpiry verifies that advancing time past the 10-second TTL
// causes the next diff request for an active task to be a cache miss.
func TestDiffCacheTTLExpiry(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	// Inject a controllable clock.
	fakeNow := time.Now()
	h.diffCache = newDiffCacheWithOpts(cache.WithClock[uuid.UUID, diffCacheEntry](func() time.Time { return fakeNow }))

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
	_ = os.WriteFile(filepath.Join(wtDir, "file1.txt"), []byte("first\n"), 0644)

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wtDir}, "task")

	// Leave task in backlog (non-terminal) so the cache entry has a TTL.

	// First diff — populate cache.
	req1 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	w1 := httptest.NewRecorder()
	h.TaskDiff(w1, req1, task.ID)
	if w1.Code != http.StatusOK {
		t.Fatalf("first call: expected 200, got %d", w1.Code)
	}
	etag1 := w1.Header().Get("ETag")

	// Add a new untracked file while still within the TTL.
	_ = os.WriteFile(filepath.Join(wtDir, "file2.txt"), []byte("second\n"), 0644)

	// Within TTL — same ETag should still produce 304.
	req2 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	req2.Header.Set("If-None-Match", etag1)
	w2 := httptest.NewRecorder()
	h.TaskDiff(w2, req2, task.ID)
	if w2.Code != http.StatusNotModified {
		t.Errorf("within TTL: expected 304, got %d", w2.Code)
	}

	// Advance time past the TTL.
	fakeNow = fakeNow.Add(constants.DiffCacheTTL + time.Second)

	// After TTL expiry the cache entry is stale — expect a cache miss (200 with fresh data).
	req3 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/diff", nil)
	req3.Header.Set("If-None-Match", etag1)
	w3 := httptest.NewRecorder()
	h.TaskDiff(w3, req3, task.ID)
	if w3.Code != http.StatusOK {
		t.Errorf("after TTL expiry: expected 200 (cache miss), got %d", w3.Code)
	}
	var resp diffResponse
	if err := json.Unmarshal(w3.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !strings.Contains(resp.Diff, "file2.txt") {
		t.Error("expected TTL-expired diff to include newly added file2.txt")
	}
}

// An agent that goes on with a task and is done within the life of the entry has
// changed the task, and the next answer shows what it did.
func TestDiffCacheOfAnEarlierTurn(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()
	worktree := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", worktree, "HEAD")
	task, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: worktree}, "task"); err != nil {
		t.Fatal(err)
	}
	turn := func(file string, statuses ...store.TaskStatus) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(worktree, file), []byte("text\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, status := range statuses {
			if err := h.currentStore().ForceUpdateTaskStatus(ctx, task.ID, status); err != nil {
				t.Fatal(err)
			}
		}
		w := httptest.NewRecorder()
		h.TaskDiff(w, httptest.NewRequest(http.MethodGet, "/", nil), task.ID)
		return w.Body.String()
	}
	if got := turn("first.txt", store.TaskStatusInProgress, store.TaskStatusWaiting); !strings.Contains(got, "first.txt") {
		t.Fatalf("the first turn is missing: %s", got)
	}
	if got := turn("second.txt", store.TaskStatusInProgress, store.TaskStatusWaiting); !strings.Contains(got, "second.txt") {
		t.Errorf("the second turn is missing: %s", got)
	}
}

func TestTaskDiffIsolationConcurrent(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	ctx := context.Background()

	// Create two worktrees from the same base.
	wtA := filepath.Join(t.TempDir(), "wt-a")
	wtB := filepath.Join(t.TempDir(), "wt-b")
	gitRun(t, repo, "worktree", "add", "-b", "task-a", wtA, "HEAD")
	gitRun(t, repo, "worktree", "add", "-b", "task-b", wtB, "HEAD")

	// Each task makes different changes.
	_ = os.WriteFile(filepath.Join(wtA, "only-a.txt"), []byte("A\n"), 0644)

	gitRun(t, wtA, "add", ".")
	gitRun(t, wtA, "commit", "-m", "A")

	_ = os.WriteFile(filepath.Join(wtB, "only-b.txt"), []byte("B\n"), 0644)

	gitRun(t, wtB, "add", ".")
	gitRun(t, wtB, "commit", "-m", "B")

	taskA, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "A", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, taskA.ID, map[string]string{repo: wtA}, "task-a")

	taskB, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "B", Timeout: 5})
	_ = h.currentStore().UpdateTaskWorktrees(ctx, taskB.ID, map[string]string{repo: wtB}, "task-b")

	// Query diffs concurrently.
	var wg sync.WaitGroup
	var respA, respB diffResponse
	wg.Add(2)
	go func() {
		defer wg.Done()
		respA = callTaskDiff(t, h, taskA.ID)
	}()
	go func() {
		defer wg.Done()
		respB = callTaskDiff(t, h, taskB.ID)
	}()
	wg.Wait()

	// Task A's diff should only contain only-a.txt.
	if !strings.Contains(respA.Diff, "only-a.txt") {
		t.Error("task A diff missing only-a.txt")
	}
	if strings.Contains(respA.Diff, "only-b.txt") {
		t.Error("task A diff should not contain only-b.txt")
	}

	// Task B's diff should only contain only-b.txt.
	if !strings.Contains(respB.Diff, "only-b.txt") {
		t.Error("task B diff missing only-b.txt")
	}
	if strings.Contains(respB.Diff, "only-a.txt") {
		t.Error("task B diff should not contain only-a.txt")
	}
}

// --- strict JSON decoding ---

// TestGitPush_RejectsUnknownFields verifies that unknown JSON keys return 400.
func TestGitPush_RejectsUnknownFields(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"workspace": "/some/path", "unknown_field": true}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/push", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitPush(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown fields, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGitCheckout_RejectsUnknownFields verifies that unknown JSON keys return 400.
func TestGitCheckout_RejectsUnknownFields(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"workspace": "/some/path", "branch": "main", "unknown_field": true}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCheckout(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown fields, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGitSyncWorkspace_RejectsUnknownFields verifies that unknown JSON keys return 400.
func TestGitSyncWorkspace_RejectsUnknownFields(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"workspace": "/some/path", "unknown_field": true}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/sync", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitSyncWorkspace(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown fields, got %d: %s", w.Code, w.Body.String())
	}
}

// TestCollectWorkspaceStatuses_EmptySlice verifies that an empty input returns
// an empty slice without panicking.
func TestCollectWorkspaceStatuses_EmptySlice(t *testing.T) {
	t.Parallel()
	results := collectWorkspaceStatuses([]string{})
	if len(results) != 0 {
		t.Errorf("expected empty slice, got len=%d", len(results))
	}
}

// TestCollectWorkspaceStatuses_NonGitDir verifies that a plain directory (not a
// git repo) results in IsGitRepo=false and the slice length equals the input.
func TestCollectWorkspaceStatuses_NonGitDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir() // plain directory, no git init
	results := collectWorkspaceStatuses([]string{dir})
	if len(results) != 1 {
		t.Fatalf("expected slice of length 1, got %d", len(results))
	}
	if results[0].IsGitRepo {
		t.Error("expected IsGitRepo=false for a non-git directory")
	}
}

// TestCollectWorkspaceStatuses_PreservesInputOrder pins the index/value pairing
// of the concurrent collector: every result must sit at the slot of the
// workspace it describes. The goroutines run out of order and write into a
// shared slice, so a mis-captured loop variable would land every status in one
// slot (or in the wrong one) without failing to compile.
func TestCollectWorkspaceStatuses_PreservesInputOrder(t *testing.T) {
	t.Parallel()
	const n = 8 // exceeds the collector's concurrency cap of 4
	dirs := make([]string, n)
	for i := range dirs {
		dirs[i] = t.TempDir()
	}
	results := collectWorkspaceStatuses(dirs)
	if len(results) != n {
		t.Fatalf("len(results) = %d, want %d", len(results), n)
	}
	for i, got := range results {
		if got.Path != dirs[i] {
			t.Errorf("results[%d].Path = %q, want %q", i, got.Path, dirs[i])
		}
	}
}

// BenchmarkCollectWorkspaceStatuses measures parallel git status collection
// across 5 bare git repos to quantify the parallel speedup.
func BenchmarkCollectWorkspaceStatuses(b *testing.B) {
	const n = 5
	dirs := make([]string, n)
	for i := range dirs {
		dir := b.TempDir()
		cmd := exec.Command("git", "init", dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("git init: %v\n%s", err, out)
		}
		dirs[i] = dir
	}

	b.ResetTimer()
	for range b.N {
		collectWorkspaceStatuses(dirs)
	}
}

// minimalWriter implements http.ResponseWriter but NOT http.Flusher,
// used to test SSE endpoints that require a flusher.
type minimalWriter struct {
	code    int
	headers http.Header
	body    strings.Builder
}

func (m *minimalWriter) Header() http.Header         { return m.headers }
func (m *minimalWriter) Write(b []byte) (int, error) { return m.body.Write(b) }
func (m *minimalWriter) WriteHeader(code int)        { m.code = code }

// TestGitStatusStream_NoFlusher verifies that GitStatusStream returns 500 when
// the ResponseWriter does not implement http.Flusher.
func TestGitStatusStream_NoFlusher(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	w := &minimalWriter{headers: make(http.Header)}
	req := httptest.NewRequest(http.MethodGet, "/api/git/stream", nil)
	h.GitStatusStream(w, req)
	if w.code != http.StatusInternalServerError {
		t.Errorf("expected 500 for non-flusher writer, got %d", w.code)
	}
}

// TestGitStatusStream_CancelledContext verifies that GitStatusStream exits
// cleanly and sets SSE headers when the request context is already cancelled.
func TestGitStatusStream_CancelledContext(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately so the stream loop exits after first send
	req := httptest.NewRequest(http.MethodGet, "/api/git/stream", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	h.GitStatusStream(w, req)
	if ct := w.Header().Get("Content-Type"); ct == "" {
		t.Error("expected Content-Type header to be set for SSE stream")
	}
}

// TestOpenFolder_InvalidJSON verifies that OpenFolder returns a non-200 status
// when the request body is malformed JSON.
func TestOpenFolder_InvalidJSON(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/api/open-folder", strings.NewReader("{bad json"))
	w := httptest.NewRecorder()
	h.OpenFolder(w, req)
	if w.Code == http.StatusOK {
		t.Errorf("expected non-200 for malformed JSON, got %d", w.Code)
	}
}

// TestOpenFolder_NotAllowedWorkspace verifies that OpenFolder returns 400 when
// the requested path is not a configured workspace.
func TestOpenFolder_NotAllowedWorkspace(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"path":"/tmp/not-a-registered-workspace"}`
	req := httptest.NewRequest(http.MethodPost, "/api/open-folder", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.OpenFolder(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unregistered workspace, got %d", w.Code)
	}
}

// fileManagerLauncher returns the command OpenFolder runs on this platform. It
// skips the test on Windows, where the command is explorer.exe and a shell
// script on PATH cannot stand in for it.
func fileManagerLauncher(t *testing.T) string {
	t.Helper()
	switch runtime.GOOS {
	case "darwin":
		return "open"
	case "windows":
		t.Skip("OpenFolder runs explorer.exe on Windows, which a script on PATH cannot stand in for")
		return ""
	default:
		return "xdg-open"
	}
}

// TestOpenFolder_AllowedWorkspace verifies that OpenFolder hands a configured
// workspace to the platform's file manager launcher. PATH holds a stand-in
// launcher and nothing else, so the real one cannot run.
func TestOpenFolder_AllowedWorkspace(t *testing.T) {
	launcher := fileManagerLauncher(t)
	for _, field := range []string{"workspace", "path"} {
		t.Run(field, func(t *testing.T) {
			dir := t.TempDir()
			h := newStaticWorkspaceHandler(t, []string{dir})
			bin := t.TempDir()
			marker := filepath.Join(bin, "called")
			script := "#!/bin/sh\necho \"$1\" > \"" + marker + "\"\n"
			if err := os.WriteFile(filepath.Join(bin, launcher), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)

			w := httptest.NewRecorder()
			h.OpenFolder(w, httptest.NewRequest(http.MethodPost, "/api/git/open-folder", strings.NewReader(jsonObj(field, dir))))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 for a configured workspace: %s", w.Code, w.Body.String())
			}
			got, err := os.ReadFile(marker)
			if err != nil {
				t.Fatalf("the launcher did not run: %v", err)
			}
			if strings.TrimSpace(string(got)) != dir {
				t.Errorf("the launcher got %q, want the workspace %q", strings.TrimSpace(string(got)), dir)
			}
		})
	}
}

// --- GitRebaseOnMain additional coverage ---

// TestGitRebaseOnMain_FetchFails verifies that when `git fetch origin` fails
// (no remote configured), the handler returns 500.
func TestGitRebaseOnMain_FetchFails(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	// The repo has no remote, so fetch will fail → 500.
	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 when fetch fails (no remote), got %d: %s", w.Code, w.Body.String())
	}
}

// --- taskBlocksWorkspaceMutation additional coverage ---

// TestTaskBlocksWorkspaceMutation_FailedTaskWithExistingWorktree verifies that
// a failed task whose worktree directory exists on disk does block a workspace
// mutation. This exercises the os.Stat success path in taskBlocksWorkspaceMutation.
func TestTaskBlocksWorkspaceMutation_FailedTaskWithExistingWorktree(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	task, _ := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "failed task with worktree", Timeout: 15})
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}

	// Create an existing worktree directory so os.Stat succeeds.
	existingWorktreeDir := t.TempDir()
	if err := h.currentStore().UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: existingWorktreeDir}, "task-failed-existing"); err != nil {
		t.Fatalf("UpdateTaskWorktrees: %v", err)
	}
	if err := h.currentStore().UpdateTaskStatus(ctx, task.ID, store.TaskStatusFailed); err != nil {
		t.Fatalf("UpdateTaskStatus failed: %v", err)
	}

	// A failed task with an existing worktree should block the rebase.
	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)
	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 when failed task has existing worktree, got %d: %s", w.Code, w.Body.String())
	}
}

// setupRepoWithOrigin creates a bare origin plus a clone tracking "main", and
// advances origin/main by one commit that adds pathOnMain. The returned clone
// is one commit behind origin/main, so a rebase-on-main has work to do.
func setupRepoWithOrigin(t *testing.T, pathOnMain string) string {
	t.Helper()
	root := t.TempDir()
	originDir := filepath.Join(root, "origin.git")
	gitRun(t, root, "init", "--bare", "-b", "main", originDir)

	initClone := func(dir string) {
		gitRun(t, dir, "config", "user.email", "test@example.com")
		gitRun(t, dir, "config", "user.name", "Test")
		gitRun(t, dir, "config", "core.autocrlf", "false")
	}

	repo := filepath.Join(root, "repo")
	gitRun(t, root, "clone", originDir, repo)
	initClone(repo)
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("initial\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "file.txt")
	gitRun(t, repo, "commit", "-m", "initial commit")
	gitRun(t, repo, "push", "-u", "origin", "main")

	other := filepath.Join(root, "other")
	gitRun(t, root, "clone", originDir, other)
	initClone(other)
	target := filepath.Join(other, pathOnMain)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("upstream\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, other, "add", pathOnMain)
	gitRun(t, other, "commit", "-m", "add helper")
	gitRun(t, other, "push", "origin", "main")

	return repo
}

// TestGitRebaseOnMain_DirtyWorktreeFailureIsNotConflict verifies that a rebase
// blocked by an untracked file whose path merely contains the word "conflict"
// is reported as a server error, not as a merge conflict. Git's failure text
// here is "would be overwritten by checkout ... Aborting" with no unmerged
// entries in the index, so 409 would misdirect the client to conflict
// resolution for a state that has no conflict to resolve.
func TestGitRebaseOnMain_DirtyWorktreeFailureIsNotConflict(t *testing.T) {
	t.Parallel()
	const helperPath = "internal/gitutil/conflict.go"
	repo := setupRepoWithOrigin(t, helperPath)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	// An untracked file at the same path git must materialize during rebase.
	local := filepath.Join(repo, helperPath)
	if err := os.MkdirAll(filepath.Dir(local), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("local\n"), 0644); err != nil {
		t.Fatal(err)
	}

	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for non-conflict rebase failure, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGitSyncWorkspace_DirtyWorktreeFailureIsNotConflict is the sync-endpoint
// peer of TestGitRebaseOnMain_DirtyWorktreeFailureIsNotConflict.
func TestGitSyncWorkspace_DirtyWorktreeFailureIsNotConflict(t *testing.T) {
	t.Parallel()
	const helperPath = "internal/gitutil/conflict.go"
	repo := setupRepoWithOrigin(t, helperPath)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	local := filepath.Join(repo, helperPath)
	if err := os.MkdirAll(filepath.Dir(local), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("local\n"), 0644); err != nil {
		t.Fatal(err)
	}

	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/sync", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitSyncWorkspace(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for non-conflict sync failure, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGitRebaseOnMain_RealConflictReturns409 guards the opposite direction: an
// actual content conflict must still be surfaced as 409.
func TestGitRebaseOnMain_RealConflictReturns409(t *testing.T) {
	t.Parallel()
	repo := setupRepoWithOrigin(t, "shared.txt")
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	// Commit a divergent version of the same file locally.
	if err := os.WriteFile(filepath.Join(repo, "shared.txt"), []byte("local\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "shared.txt")
	gitRun(t, repo, "commit", "-m", "local version")

	body := jsonObj("workspace", repo)
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase-on-main", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a real rebase conflict, got %d: %s", w.Code, w.Body.String())
	}
}

// The instruction files belong to the repository like any other file, so what an
// agent changes in them is part of its work.
func TestTaskDiffIncludesInstructionFiles(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h := newTestHandler(t)
	wtDir := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task", wtDir, "HEAD")
	for name, content := range map[string]string{"AGENTS.md": "agents\n", "CLAUDE.md": "claude\n"} {
		if err := os.WriteFile(filepath.Join(wtDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, wtDir, "add", "AGENTS.md")
	gitRun(t, wtDir, "commit", "-m", "instructions")
	task, err := h.currentStore().CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{repo: wtDir}, "task"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"+agents", "+claude"} {
		if diff := callTaskDiff(t, h, task.ID).Diff; !strings.Contains(diff, want) {
			t.Errorf("the diff lacks %q:\n%s", want, diff)
		}
	}
}
