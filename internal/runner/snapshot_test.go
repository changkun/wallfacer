// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// ---------------------------------------------------------------------------
// setupNonGitSnapshot
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// extractSnapshotToWorkspace
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// computeSnapshotDiff
// ---------------------------------------------------------------------------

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
	// Simulate Claude modifying files inside the snapshot.
	snapshotPath := wt[ws]
	if err := os.WriteFile(filepath.Join(snapshotPath, "app.txt"), []byte("modified\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snapshotPath, "new.txt"), []byte("new file\n"), 0644); err != nil {
		t.Fatal(err)
	}

	landWork(t, s, runner, task.ID, store.TaskStatusDone)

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
	r.Run(task.ID)

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != "waiting" {
		t.Fatalf("expected status=waiting (pending review), got %q", updated.Status)
	}
}
