// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// TestEdge_CollectionKeepsUnsavedWork checks what the collection does with the
// worktrees of tasks that are over: they go together with their branch, unless
// they hold work that is nowhere else.
func TestEdge_CollectionKeepsUnsavedWork(t *testing.T) {
	t.Setenv("WALLFACER_WORKTREE_GC_INTERVAL", "10ms")
	repo, folder := runner.NewRepo(t), t.TempDir()
	b := newBench(t, []string{repo, folder}, nil)

	type kept struct {
		what string
		task *store.Task
	}
	var stays []kept
	keep := func(what string, status store.TaskStatus, work func(*store.Task)) {
		task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
		work(task)
		if err := b.store.ForceUpdateTaskStatus(context.Background(), task.ID, status); err != nil {
			t.Fatal(err)
		}
		stays = append(stays, kept{what, task})
	}
	keep("a commit no other branch has", store.TaskStatusDone, func(task *store.Task) {
		commit(t, task.WorktreePaths[repo], "work.txt", "work")
	})
	keep("an uncommitted file", store.TaskStatusDone, func(task *store.Task) {
		writeFile(t, filepath.Join(task.WorktreePaths[repo], "work.txt"), "work")
	})
	keep("a file that is not in the folder", store.TaskStatusDone, func(task *store.Task) {
		writeFile(t, filepath.Join(task.WorktreePaths[folder], "work.txt"), "work")
	})
	keep("an archived failure", store.TaskStatusFailed, func(task *store.Task) {
		commit(t, task.WorktreePaths[repo], "work.txt", "work")
		if err := b.store.SetTaskArchived(context.Background(), task.ID, true); err != nil {
			t.Fatal(err)
		}
	})
	merged, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, merged.WorktreePaths[repo], "merged.txt", "merged")
	git(t, repo, "merge", "--ff-only", merged.BranchName)
	if err := b.store.UpdateTaskCommitHashes(context.Background(), merged.ID, map[string]string{folder: git(t, merged.WorktreePaths[folder], "rev-parse", "HEAD")}); err != nil {
		t.Fatal(err)
	}
	if err := b.store.ForceUpdateTaskStatus(context.Background(), merged.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	// Collected last, so its absence says that the others were looked at.
	dropped, _ := b.addWorktreeTask(store.TaskStatusCancelled)

	stop := start(t, b.StartWorktreeGC)
	for _, gone := range []*store.Task{merged, dropped} {
		runner.WaitUntil(t, "worktree and branch are gone", func() bool {
			return !exists(filepath.Join(b.WorktreesDir(), gone.ID.String())) && git(t, repo, "branch", "--list", gone.BranchName) == ""
		})
	}
	stop()
	for _, k := range stays {
		for from, wt := range k.task.WorktreePaths {
			if !exists(wt) {
				t.Errorf("%s: the worktree of %s was removed", k.what, filepath.Base(from))
			}
		}
	}
}

// TestEdge_UpkeepReachesEveryOpenWorkspace checks that worktrees are repaired
// and collected for a workspace that is open but not on screen.
func TestEdge_UpkeepReachesEveryOpenWorkspace(t *testing.T) {
	t.Setenv("WALLFACER_WORKTREE_GC_INTERVAL", "10ms")
	b, mgr := newSwitchBench(t, runner.NewRepo(t), nil)
	broken, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	_, over := b.addWorktreeTask(store.TaskStatusCancelled)
	remove(t, wt)
	if _, err := mgr.Switch([]string{runner.NewRepo(t)}); err != nil {
		t.Fatal(err)
	}
	start(t, b.StartWorktreeHealthWatcher)
	start(t, b.StartWorktreeGC)
	runner.WaitUntil(t, "the worktree is back", func() bool {
		return strings.Contains(b.events(broken, store.EventTypeSystem), "worktree restored") && exists(wt)
	})
	runner.WaitUntil(t, "the cancelled task's worktree is gone", func() bool { return !exists(filepath.Dir(over)) })
}

// TestEdge_RecoveryOfACommit checks a restart in the middle of a commit to two
// repositories: the task is done only when both hold the work, and otherwise
// it fails and keeps its worktrees.
func TestEdge_RecoveryOfACommit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		merge  int // how many of the repositories got the work
		remove bool
		want   store.TaskStatus
	}{
		{name: "none", merge: 0, want: store.TaskStatusFailed},
		{name: "one of two", merge: 1, want: store.TaskStatusFailed},
		{name: "both", merge: 2, want: store.TaskStatusDone},
		{name: "both and the worktrees removed", merge: 2, remove: true, want: store.TaskStatusDone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			repos := []string{runner.NewRepo(t), runner.NewRepo(t)}
			b := newBench(t, repos, nil)
			task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
			hashes := map[string]string{}
			for i, repo := range repos {
				commit(t, task.WorktreePaths[repo], "work.txt", "work")
				// A commit that is newer than the stored task says nothing about the merge.
				git(t, task.WorktreePaths[repo], "commit", "-q", "--amend", "--no-edit", "--date=2040-01-01T00:00:00Z")
				if i < tc.merge {
					git(t, repo, "merge", "--ff-only", task.BranchName)
					hashes[repo] = git(t, repo, "rev-parse", "HEAD")
				}
			}
			if tc.remove {
				if err := b.store.UpdateTaskCommitHashes(ctx, task.ID, hashes); err != nil {
					t.Fatal(err)
				}
				b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
			}
			if err := b.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusCommitting); err != nil {
				t.Fatal(err)
			}
			b.RecoverOrphanedTasks(ctx, b.store)
			if got := b.task(task).Status; got != tc.want {
				t.Fatalf("status = %s, want %s", got, tc.want)
			}
			for _, wt := range task.WorktreePaths {
				if exists(wt) == (tc.want == store.TaskStatusDone) {
					t.Errorf("worktree there: %v after the task is %s", exists(wt), tc.want)
				}
			}
		})
	}
}

// refusingBackend stores no task that has the given status.
type refusingBackend struct {
	store.StorageBackend
	status store.TaskStatus
}

func (b refusingBackend) SaveTask(t *store.Task) error {
	if t.Status == b.status {
		return errors.New("refused")
	}
	return b.StorageBackend.SaveTask(t)
}

// TestEdge_NoChangeOnRecordWithoutTheChange checks that a status the store
// refuses is not on record as reached.
func TestEdge_NoChangeOnRecordWithoutTheChange(t *testing.T) {
	t.Parallel()
	for from, to := range map[store.TaskStatus]store.TaskStatus{
		store.TaskStatusInProgress: store.TaskStatusWaiting,
		store.TaskStatusCommitting: store.TaskStatusDone,
	} {
		files, err := store.NewFilesystemBackend(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		b := newBench(t, nil, nil)
		if b.store, err = storetest.NewStore(t, refusingBackend{files, to}); err != nil {
			t.Fatal(err)
		}
		task := b.addTask(from, store.TaskCreateOptions{})
		b.RecoverOrphanedTasks(context.Background(), b.store)
		if got := b.events(task, store.EventTypeStateChange); strings.Contains(got, string(to)) {
			t.Errorf("events = %s, though the store refused %s", got, to)
		}
	}
}
