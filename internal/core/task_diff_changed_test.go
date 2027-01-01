// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// A task that is merged while its changes are read is read again: the worktree
// that git was reading is gone, and what was merged is recorded by then.
func TestReadPatches_TaskMergedMeanwhile(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "file.txt", "initial\n")
	base := testrepo.Tip(t, repo, "HEAD")
	wt := filepath.Join(t.TempDir(), "wt")
	spectest.Git(t, repo, "worktree", "add", "-b", "task/x", wt)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(wt, "merged.txt"), []byte("merged line\n"), 0o600))
	spectest.Git(t, wt, "add", ".")
	spectest.Git(t, wt, "commit", "-m", "merged")
	spectest.Git(t, repo, "merge", "--ff-only", "task/x")

	b := newTestBoard(t)
	s := b.Store
	ctx := t.Context()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "add a line"})
	must(err)
	must(s.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task/x"))
	must(s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusCommitting))
	before, err := s.GetTask(ctx, task.ID)
	must(err)

	must(os.Remove(filepath.Join(wt, ".git")))
	if _, _, err := b.readPatches(ctx, before); err == nil {
		t.Fatal("no error for a worktree that git cannot read")
	}

	time.Sleep(time.Millisecond) // the clock of the store may be a coarse one
	must(s.UpdateTaskBaseCommitHashes(ctx, task.ID, map[string]string{repo: base}))
	must(s.UpdateTaskCommitHashes(ctx, task.ID, map[string]string{repo: testrepo.Tip(t, repo, "HEAD")}))
	now, patches, err := b.readPatches(ctx, before)
	must(err)
	if len(patches) != 1 || !strings.Contains(patches[0].Diff, "+merged line") {
		t.Errorf("patches = %v, want the merged line", patches)
	}
	if !now.UpdatedAt.After(before.UpdatedAt) {
		t.Error("the task is the one from before the merge")
	}
}
