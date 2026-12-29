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
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestEdge_CollectionKeepsUnsavedWork checks what the collection does with the
// worktrees of tasks that are over: they go together with their branch, unless
// they hold work that is nowhere else.
func TestEdge_CollectionKeepsUnsavedWork(t *testing.T) {
	t.Parallel()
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
	keep("a commit in the copy of a folder", store.TaskStatusDone, func(task *store.Task) {
		commit(t, task.WorktreePaths[folder], "work.txt", "work")
	})
	keep("an archived failure", store.TaskStatusFailed, func(task *store.Task) {
		commit(t, task.WorktreePaths[repo], "work.txt", "work")
		if err := b.store.SetTaskArchived(context.Background(), task.ID, true); err != nil {
			t.Fatal(err)
		}
	})
	merged, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, merged.WorktreePaths[repo], "merged.txt", "merged")
	git(t, repo, "pull", "-q", "--ff-only", merged.WorktreePaths[repo], "HEAD")
	if err := b.store.UpdateTaskCommitHashes(context.Background(), merged.ID, map[string]string{folder: testrepo.Tip(t, merged.WorktreePaths[folder], "HEAD")}); err != nil {
		t.Fatal(err)
	}
	if err := b.store.ForceUpdateTaskStatus(context.Background(), merged.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	dropped, _ := b.addWorktreeTask(store.TaskStatusCancelled)
	deleted, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	if err := b.store.DeleteTask(context.Background(), deleted.ID, "not needed"); err != nil {
		t.Fatal(err)
	}

	b.CollectWorktrees()
	for what, gone := range map[string]*store.Task{"merged": merged, "cancelled": dropped, "deleted": deleted} {
		if exists(filepath.Join(b.WorktreesDir(), gone.ID.String())) || git(t, repo, "branch", "--list", gone.BranchName) != "" {
			t.Errorf("%s: the worktree or its branch is still there", what)
		}
	}
	for _, k := range stays {
		for from, wt := range k.task.WorktreePaths {
			if !exists(wt) {
				t.Errorf("%s: the worktree of %s was removed", k.what, filepath.Base(from))
			}
		}
	}
}

// TestEdge_UpkeepReachesEveryOpenWorkspace checks that worktrees are repaired
// and collected for each workspace that is open.
func TestEdge_UpkeepReachesEveryOpenWorkspace(t *testing.T) {
	t.Setenv("WALLFACER_WORKTREE_GC_INTERVAL", "10ms")
	b, mgr, _ := newManagedBench(t, runner.NewRepo(t), nil)
	broken, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	_, over := b.addWorktreeTask(store.TaskStatusCancelled)
	link := filepath.Join(wt, ".git")
	remove(t, link)
	openFolder(t, mgr, runner.NewRepo(t))
	start(t, b.StartWorktreeHealthWatcher)
	start(t, b.StartWorktreeGC)
	runner.WaitUntil(t, "the worktree is back", func() bool {
		return strings.Contains(b.events(broken, store.EventTypeSystem), "has been restored") && exists(link)
	})
	runner.WaitUntil(t, "the cancelled task's worktree is gone", func() bool { return !exists(filepath.Dir(over)) })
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
		b.Land(task.ID)
		b.settle()
		if got := b.events(task, store.EventTypeStateChange); strings.Contains(got, string(to)) {
			t.Errorf("events = %s, though the store refused %s", got, to)
		}
	}
}

// TestEdge_OneLostCopyDoesNotStopTheOthers has two tasks whose copy is damaged. Nothing is
// left of the first one, which does not count as restored. The other one is.
func TestEdge_OneLostCopyDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	lost, wt := b.addWorktreeTask(store.TaskStatusInProgress) // which are looked at first
	lose(t, wt)
	broken, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	remove(t, filepath.Join(wt, ".git"))
	stop := start(t, b.StartWorktreeHealthWatcher)
	runner.WaitUntil(t, "the other copy is back", func() bool {
		return strings.Contains(b.events(broken, store.EventTypeSystem), "has been restored")
	})
	stop()
	if said := b.events(lost, store.EventTypeSystem); strings.Contains(said, "restored") {
		t.Errorf("the task whose copy is lost says:\n%s", said)
	}
}
