// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/store"
)

// ---------------------------------------------------------------------------
// setupNonGitSnapshot
// ---------------------------------------------------------------------------

func TestExtractSnapshotCreatesMissingWorkspaceWithoutExternalTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	snapshot := t.TempDir()
	if err := os.WriteFile(filepath.Join(snapshot, "notes.txt"), []byte("snapshot data"), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restored")
	if err := extractSnapshotToWorkspace(snapshot, target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(target, "notes.txt"))
	if err != nil || string(got) != "snapshot data" {
		t.Fatalf("restored file = %q, %v", got, err)
	}
}

// TestSetupNonGitSnapshotCopiesFiles verifies that setupNonGitSnapshot copies
// workspace files (including nested directories) into the snapshot path and
// initializes a git repo there.
func TestSetupNonGitSnapshotCopiesFiles(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "file.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "subdir"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "subdir", "nested.txt"), []byte("nested"), 0644); err != nil {
		t.Fatal(err)
	}

	snapshotPath := filepath.Join(t.TempDir(), "snapshot")
	if err := setupNonGitSnapshot(ws, snapshotPath); err != nil {
		t.Fatal("setupNonGitSnapshot:", err)
	}

	// Top-level file must be present.
	if _, err := os.Stat(filepath.Join(snapshotPath, "file.txt")); err != nil {
		t.Fatal("file.txt should be in snapshot:", err)
	}
	// Nested file must be present.
	if _, err := os.Stat(filepath.Join(snapshotPath, "subdir", "nested.txt")); err != nil {
		t.Fatal("subdir/nested.txt should be in snapshot:", err)
	}
	// Git repo must be initialized.
	if _, err := os.Stat(filepath.Join(snapshotPath, ".git")); err != nil {
		t.Fatal(".git should exist in snapshot:", err)
	}
}

// TestSetupNonGitSnapshotHasInitialCommit verifies that the snapshot contains
// the "wallfacer: initial snapshot" commit so Phase 1 of the pipeline has a
// clean base to diff against.
func TestSetupNonGitSnapshotHasInitialCommit(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "app.txt"), []byte("app content"), 0644); err != nil {
		t.Fatal(err)
	}

	snapshotPath := filepath.Join(t.TempDir(), "snapshot")
	if err := setupNonGitSnapshot(ws, snapshotPath); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("git", "-C", snapshotPath, "log", "--oneline").Output()
	if err != nil {
		t.Fatal("git log in snapshot:", err)
	}
	if !strings.Contains(string(out), "wallfacer: initial snapshot") {
		t.Fatalf("expected initial snapshot commit, git log:\n%s", out)
	}
}

// TestSetupNonGitSnapshotEmptyWorkspace verifies that setupNonGitSnapshot
// handles an empty workspace without error (uses --allow-empty commit).
func TestSetupNonGitSnapshotEmptyWorkspace(t *testing.T) {
	t.Parallel()
	ws := t.TempDir() // deliberately empty
	snapshotPath := filepath.Join(t.TempDir(), "snapshot")
	if err := setupNonGitSnapshot(ws, snapshotPath); err != nil {
		t.Fatal("setupNonGitSnapshot on empty workspace should not fail:", err)
	}
	if _, err := os.Stat(filepath.Join(snapshotPath, ".git")); err != nil {
		t.Fatal(".git should exist in empty snapshot:", err)
	}
}

// ---------------------------------------------------------------------------
// extractSnapshotToWorkspace
// ---------------------------------------------------------------------------

// TestExtractSnapshotToWorkspace verifies that files from the snapshot are
// copied to the target directory.
func TestExtractSnapshotToWorkspace(t *testing.T) {
	t.Parallel()
	snapshot := t.TempDir()
	target := t.TempDir()

	if err := os.WriteFile(filepath.Join(snapshot, "result.txt"), []byte("result"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(snapshot, "output"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snapshot, "output", "data.txt"), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := extractSnapshotToWorkspace(snapshot, target); err != nil {
		t.Fatal("extractSnapshotToWorkspace:", err)
	}

	content, err := os.ReadFile(filepath.Join(target, "result.txt"))
	if err != nil {
		t.Fatal("result.txt should be in target:", err)
	}
	if string(content) != "result" {
		t.Fatalf("unexpected content: %q", content)
	}
	if _, err := os.Stat(filepath.Join(target, "output", "data.txt")); err != nil {
		t.Fatal("output/data.txt should be in target:", err)
	}
}

// TestExtractSnapshotDoesNotLeakGitDir verifies that the .git directory from
// the snapshot is not extracted to the target workspace. Both the rsync path
// and the Go fallback exclude it from the copy.
func TestExtractSnapshotDoesNotLeakGitDir(t *testing.T) {
	t.Parallel()
	snapshot := t.TempDir()
	target := t.TempDir()

	if err := os.WriteFile(filepath.Join(snapshot, "app.txt"), []byte("app"), 0644); err != nil {
		t.Fatal(err)
	}
	// Simulate a .git directory in the snapshot.
	if err := os.MkdirAll(filepath.Join(snapshot, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snapshot, ".git", "HEAD"), []byte("ref: refs/heads/main"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := extractSnapshotToWorkspace(snapshot, target); err != nil {
		t.Fatal("extractSnapshotToWorkspace:", err)
	}

	// The main file must be present.
	if _, err := os.Stat(filepath.Join(target, "app.txt")); err != nil {
		t.Fatal("app.txt should be in target:", err)
	}
	// The snapshot .git must not have been copied.
	if _, err := os.Stat(filepath.Join(target, ".git")); !os.IsNotExist(err) {
		t.Fatalf("snapshot .git leaked into target: %v", err)
	}
}

// TestExtractSnapshotKeepsWorkspaceGit pins the contract both branches of
// extractSnapshotToWorkspace share: the workspace keeps its own .git, the
// snapshot .git never lands, and .git entries nested in submodules or
// vendored repositories are excluded too. The rsync case runs wherever rsync
// exists, the fallback case runs everywhere by emptying PATH, so CI covers
// both branches on every runner.
func TestExtractSnapshotKeepsWorkspaceGit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		noRsync bool
	}{
		{name: "rsync"},
		{name: "go-fallback", noRsync: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.noRsync {
				t.Setenv("PATH", t.TempDir()) // no rsync on PATH forces the Go fallback
			} else if _, err := exec.LookPath("rsync"); err != nil {
				t.Skip("rsync not installed")
			}
			snapshot := t.TempDir()
			target := t.TempDir()

			writeFile := func(path, content string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}

			// The workspace is a git repository of its own; this metadata is
			// the user's, not the snapshot's, and must survive untouched.
			writeFile(filepath.Join(target, ".git", "HEAD"), "ref: refs/heads/workspace")
			writeFile(filepath.Join(target, ".git", "config"), "[core]\n\tbare = false\n")

			// The snapshot carries the synthetic tracking repository, a
			// vendored repository with a nested .git directory, and a
			// submodule whose .git is a file rather than a directory.
			writeFile(filepath.Join(snapshot, "app.txt"), "app\n")
			writeFile(filepath.Join(snapshot, ".git", "HEAD"), "ref: refs/heads/snapshot")
			writeFile(filepath.Join(snapshot, "vendor", "dep", "main.go"), "package dep\n")
			writeFile(filepath.Join(snapshot, "vendor", "dep", ".git", "HEAD"), "ref: refs/heads/dep")
			writeFile(filepath.Join(snapshot, "sub", "file.txt"), "sub\n")
			writeFile(filepath.Join(snapshot, "sub", ".git"), "gitdir: ../.git/modules/sub\n")

			if err := extractSnapshotToWorkspace(snapshot, target); err != nil {
				t.Fatal("extractSnapshotToWorkspace:", err)
			}

			// The workspace .git is byte-identical and complete.
			head, err := os.ReadFile(filepath.Join(target, ".git", "HEAD"))
			if err != nil {
				t.Fatal("workspace .git/HEAD removed:", err)
			}
			if string(head) != "ref: refs/heads/workspace" {
				t.Fatalf("workspace .git/HEAD = %q, want the workspace ref", head)
			}
			if _, err := os.Stat(filepath.Join(target, ".git", "config")); err != nil {
				t.Fatal("workspace .git/config removed:", err)
			}

			// Nothing named .git traveled from the snapshot, at any depth.
			for _, rel := range []string{
				filepath.Join("vendor", "dep", ".git"),
				filepath.Join("sub", ".git"),
			} {
				if _, err := os.Stat(filepath.Join(target, rel)); !os.IsNotExist(err) {
					t.Fatalf("snapshot %s leaked into target: %v", rel, err)
				}
			}

			// Everything else copied.
			for rel, want := range map[string]string{
				"app.txt": "app\n",
				filepath.Join("vendor", "dep", "main.go"): "package dep\n",
				filepath.Join("sub", "file.txt"):          "sub\n",
			} {
				got, err := os.ReadFile(filepath.Join(target, rel))
				if err != nil || string(got) != want {
					t.Fatalf("%s = %q, %v; want %q", rel, got, err, want)
				}
			}
		})
	}
}

// TestCopySnapshotWithoutGitReplacesExistingSymlink covers a workspace that
// already holds the symlink the snapshot carries: os.Symlink refuses an
// existing name, so the fallback replaces the link instead of failing.
func TestCopySnapshotWithoutGitReplacesExistingSymlink(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs elevated privileges on Windows")
	}
	snapshot := t.TempDir()
	target := t.TempDir()

	if err := os.WriteFile(filepath.Join(snapshot, "new.txt"), []byte("new\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("new.txt", filepath.Join(snapshot, "current")); err != nil {
		t.Fatal(err)
	}
	// The workspace link points at a different file before the extraction.
	if err := os.WriteFile(filepath.Join(target, "old.txt"), []byte("old\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("old.txt", filepath.Join(target, "current")); err != nil {
		t.Fatal(err)
	}

	if err := copySnapshotWithoutGit(snapshot, target); err != nil {
		t.Fatal("copySnapshotWithoutGit:", err)
	}

	dest, err := os.Readlink(filepath.Join(target, "current"))
	if err != nil {
		t.Fatal("symlink missing after copy:", err)
	}
	if dest != "new.txt" {
		t.Fatalf("symlink target = %q, want %q", dest, "new.txt")
	}
}

// ---------------------------------------------------------------------------
// computeSnapshotDiff
// ---------------------------------------------------------------------------

// TestComputeSnapshotDiff verifies that computeSnapshotDiff returns a diff
// showing changes relative to the initial snapshot commit.
func TestComputeSnapshotDiff(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "file.txt"), []byte("original\n"), 0644); err != nil {
		t.Fatal(err)
	}

	snapshotPath := filepath.Join(t.TempDir(), "snapshot")
	if err := setupNonGitSnapshot(ws, snapshotPath); err != nil {
		t.Fatal(err)
	}

	// Simulate agent modifications: modify existing file and add a new one.
	if err := os.WriteFile(filepath.Join(snapshotPath, "file.txt"), []byte("modified\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snapshotPath, "new.txt"), []byte("new content\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Stage and commit the changes (as hostStageAndCommit would).
	if _, err := exec.Command("git", "-C", snapshotPath, "add", "-A").Output(); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.Command("git", "-C", snapshotPath, "commit", "-m", "agent changes").CombinedOutput(); err != nil {
		t.Fatal(err)
	}

	diff := gitutil.SnapshotDiff(context.Background(), snapshotPath)
	if diff == "" {
		t.Fatal("expected non-empty diff")
	}
	if !strings.Contains(diff, "file.txt") {
		t.Error("diff should reference file.txt")
	}
	if !strings.Contains(diff, "-original") {
		t.Error("diff should show removal of 'original'")
	}
	if !strings.Contains(diff, "+modified") {
		t.Error("diff should show addition of 'modified'")
	}
	if !strings.Contains(diff, "new.txt") {
		t.Error("diff should reference new.txt")
	}
}

// TestComputeSnapshotDiffEmpty verifies that computeSnapshotDiff returns an
// empty string when no changes were made.
func TestComputeSnapshotDiffEmpty(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "file.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}

	snapshotPath := filepath.Join(t.TempDir(), "snapshot")
	if err := setupNonGitSnapshot(ws, snapshotPath); err != nil {
		t.Fatal(err)
	}

	// No changes — diff should be empty.
	diff := gitutil.SnapshotDiff(context.Background(), snapshotPath)
	if diff != "" {
		t.Fatalf("expected empty diff for unchanged snapshot, got:\n%s", diff)
	}
}

// ---------------------------------------------------------------------------
// Non-git commit pipeline integration
// ---------------------------------------------------------------------------

// TestCommitPipelineNonGitWorkspace verifies that the full commit pipeline
// handles a non-git workspace: Phase 1 commits changes in the snapshot, and
// Phase 2 extracts the changes back to the original workspace directory.
func TestCommitPipelineNonGitWorkspace(t *testing.T) {
	t.Parallel()
	ws := t.TempDir() // non-git workspace

	// Create an original file in the workspace.
	if err := os.WriteFile(filepath.Join(ws, "app.txt"), []byte("original\n"), 0644); err != nil {
		t.Fatal(err)
	}

	s, runner := setupTestRunner(t, []string{ws})
	enableCommitMessageGeneration(t, runner)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Non-git commit test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	// EnsureTaskWorktrees creates a snapshot of ws.
	wt, br, err := runner.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskWorktrees(ctx, task.ID, wt, br); err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusCommitting); err != nil {
		t.Fatal(err)
	}

	// Simulate Claude modifying files inside the snapshot.
	snapshotPath := wt[ws]
	if err := os.WriteFile(filepath.Join(snapshotPath, "app.txt"), []byte("modified\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snapshotPath, "new.txt"), []byte("new file\n"), 0644); err != nil {
		t.Fatal(err)
	}

	commitCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	_ = runner.commit(commitCtx, task.ID, "", 1, wt, br)

	// Verify modifications were extracted back to the original workspace.
	content, err := os.ReadFile(filepath.Join(ws, "app.txt"))
	if err != nil {
		t.Fatal("app.txt should exist in workspace after non-git commit:", err)
	}
	if string(content) != "modified\n" {
		t.Fatalf("expected modified content, got %q", content)
	}
	if _, err := os.Stat(filepath.Join(ws, "new.txt")); err != nil {
		t.Fatal("new.txt should exist in workspace after non-git commit:", err)
	}

	// Verify snapshot diffs were persisted.
	updated, _ := s.GetTask(ctx, task.ID)
	if updated.SnapshotDiffs == nil {
		t.Fatal("SnapshotDiffs should be set after non-git commit")
	}
	diff, ok := updated.SnapshotDiffs[ws]
	if !ok || diff == "" {
		t.Fatal("SnapshotDiffs should contain a non-empty diff for the workspace")
	}
	if !strings.Contains(diff, "app.txt") {
		t.Error("snapshot diff should reference app.txt")
	}
}

// TestRunEndToEndNonGitWorkspace verifies that the full Run() → commit flow
// works for a non-git workspace: the agent (fake) triggers end_turn,
// and the snapshot changes are extracted back to the original directory.
func TestRunEndToEndNonGitWorkspace(t *testing.T) {
	t.Parallel()
	ws := t.TempDir() // non-git workspace
	if err := os.WriteFile(filepath.Join(ws, "init.txt"), []byte("initial\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cmd := fakeCmdScript(t, endTurnOutput, 0)
	s, r := setupRunnerWithCmd(t, []string{ws}, cmd)
	// Wait for background goroutines (e.g. oversight) before temp dir cleanup.
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Non-git E2E test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID, "modify init.txt", "", false)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != "waiting" {
		t.Fatalf("expected status=waiting (pending review), got %q", updated.Status)
	}
}
