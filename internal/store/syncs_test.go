// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// TestASyncTask is the one of its folder until it is over, over a restart too, and also when it
// begins again without a working copy.
func TestASyncTask(t *testing.T) {
	b := newMailbox(t, store.TaskStatusBacklog)
	syncs := store.Syncs{Folder: "/repo", Branch: "main", Commit: "abc", Onto: "refs/remotes/origin/main", Push: true}
	id := uuid.New()
	_, err := b.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
		ID: id, Prompt: "sync", Syncs: &syncs, Work: store.Work{Branch: "task/x", Worktrees: map[string]string{"/repo": "/copy"}},
	})
	must(t, err, b.AcceptUnstarted(t.Context(), id, store.TriggerUser))
	b.restart()
	of := func(folder string) *store.Task { return store.SyncOf(b.ListWork(t.Context()), folder) }
	task := of("/repo")
	if task == nil || task.ID != id || *task.Syncs != syncs || task.Syncs.Remote() != "origin/main" {
		t.Fatalf("the task is %+v", task)
	}
	if other := of("/other"); other != nil {
		t.Errorf("another folder has the task %s", other.ID)
	}
	must(t, b.UpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress), b.UpdateTaskStatus(t.Context(), id, store.TaskStatusFailed), b.ResetTaskForRetry(t.Context(), id, "sync", true))
	if of("/repo") == nil {
		t.Error("a task that begins again does not sync the folder any more")
	}
	must(t, b.CancelTask(t.Context(), id))
	if of("/repo") != nil {
		t.Error("a task that is cancelled still syncs the folder")
	}
}

// TestReturnToAgent_AboutAConflict keeps what the agent has to resolve, to judge what it
// makes of it.
func TestReturnToAgent_AboutAConflict(t *testing.T) {
	b := accepted(t)
	about := store.LandingConflict{Folder: "/repo", Work: "abc", With: "def", Files: []string{"a.txt"}}
	must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), &about, true))
	b.restart()
	if got := b.task().Landing; got == nil || got.Conflict == nil || got.Conflict.With != "def" || got.Conflict.Files[0] != "a.txt" {
		t.Errorf("the conflict on record is %+v", got)
	}
}
