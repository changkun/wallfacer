// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// addPart gives a task a part of this name.
func (b *bench) addPart(lead *store.Task, name string) *store.Task {
	b.t.Helper()
	return b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{
		Prompt: "do " + name, Title: name, Kind: store.TaskKindPart, Part: &store.Part{Lead: lead.ID, Name: name, Reads: true},
	})
}

// The working copy of a part is looked after as that of a task: it stays while the part is
// open, comes back when it is lost, and goes with the part or with its task.
func TestParts_TheirCopiesAreLookedAfter(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	lead, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	_, open := b.withWorktrees(b.addPart(lead, "open"), store.TaskStatusWaiting)
	_, over := b.withWorktrees(b.addPart(lead, "over"), store.TaskStatusCancelled)
	thrown, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	_, with := b.withWorktrees(b.addPart(thrown, "with-its-task"), store.TaskStatusWaiting)
	if err := b.store.DeleteTask(context.Background(), thrown.ID, ""); err != nil {
		t.Fatal(err)
	}
	b.CollectWorktrees()
	if !exists(open) || exists(filepath.Dir(over)) || exists(filepath.Dir(with)) {
		t.Errorf("the copy of the open part is there: %v, of the cancelled one: %v, of that of the deleted task: %v, want only the first",
			exists(open), exists(over), exists(with))
	}

	link := filepath.Join(open, ".git")
	remove(t, link)
	stop := start(t, b.StartWorktreeHealthWatcher)
	runner.WaitUntil(t, "the copy is linked again", func() bool { return exists(link) })
	stop()
}

// A server that stopped while a part worked finds it, as it finds a task. The part goes on by
// itself, and so does a task whose parts are open. Any other task waits for its person.
func TestParts_FoundAfterARestart(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	lead, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	alone, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	worked, _ := b.withWorktrees(b.addPart(lead, "worked"), store.TaskStatusInProgress)
	lost, copied := b.withWorktrees(b.addPart(lead, "lost"), store.TaskStatusInProgress)
	lose(t, copied)
	b.RecoverOrphanedTasks(context.Background(), b.store)
	if got := b.task(worked).Status; got != store.TaskStatusWaiting {
		t.Errorf("the part that worked is %s, want it waiting", got)
	}
	if got := b.task(lost).Status; got != store.TaskStatusFailed {
		t.Errorf("the part without its files is %s, want it failed", got)
	}
	b.follow(taskRules(says("I went on"), says("I went on")))
	b.carry()
	for _, task := range []*store.Task{lead, worked, alone} {
		goesOn := task != alone
		if got := b.task(task); goesOn != (got.Result != nil && *got.Result == "I went on") {
			t.Errorf("%s has the result %v, want that it goes on: %v", got.Label(), got.Result, goesOn)
		}
	}
	if told := b.launchedWith("Wallfacer was restarted in the middle of your turn."); len(told) != 2 {
		t.Errorf("%d agents were told of the restart", len(told))
	}
}
