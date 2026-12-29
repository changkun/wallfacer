// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

func TestBeginAgain_PutsATaskIntoTheBacklog(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	must(t, b.BeginAgain(t.Context(), id, "", false))
	b.heard("waiting to backlog by user")
	b.wantHistory(id, "span_end feedback_waiting", "waiting to backlog by user")
	if task := b.now(id); task.Status != store.TaskStatusBacklog || task.Prompt != "Write a parser" || task.SessionID == nil {
		t.Errorf("the task is %s with %q and the conversation %v", task.Status, task.Prompt, task.SessionID)
	}

	id = b.task(store.TaskStatusDone)
	must(t, b.BeginAgain(t.Context(), id, "Write a lexer", true))
	b.heard("cleans up", "done to backlog by user")
	if task := b.now(id); task.Prompt != "Write a lexer" || !task.FreshStart || len(task.WorktreePaths) != 0 {
		t.Errorf("the task has %q, begins afresh: %t, with %v", task.Prompt, task.FreshStart, task.WorktreePaths)
	}
}

// A task that is run once more keeps its conversation. It stays in the backlog when it cannot
// begin, and is as it was when it cannot run again.
func TestRunAgain(t *testing.T) {
	t.Parallel()
	for _, status := range []store.TaskStatus{store.TaskStatusFailed, store.TaskStatusDone, store.TaskStatusCancelled} {
		b := newBench(t)
		id := b.task(status)
		must(t, b.RunAgain(t.Context(), id))
		b.heard(string(status)+" to backlog by user", "backlog to in_progress by user", "runs")
		if task := b.now(id); task.Status != store.TaskStatusInProgress || task.SessionID == nil {
			t.Errorf("from %s, the task is %s with the conversation %v", status, task.Status, task.SessionID)
		}
	}
	b := newBench(t)
	b.most = 1
	at := b.task(store.TaskStatusInProgress)
	id := b.task(store.TaskStatusFailed)
	b.refused(b.RunAgain(t.Context(), at), &work.StatusError{Status: store.TaskStatusInProgress})
	if err := b.RunAgain(t.Context(), id); !errors.As(err, new(*work.NoRoomError)) {
		t.Errorf("without room for it, RunAgain returns %v", err)
	}
	b.heard("failed to backlog by user")
	if got := b.now(id).Status; got != store.TaskStatusBacklog {
		t.Errorf("without room for it, the task is %s", got)
	}
}

func TestBeginAgain_IsRefused(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for _, fresh := range []bool{false, true} {
		b.refused(b.BeginAgain(t.Context(), uuid.New(), "", fresh), store.ErrTaskNotFound)
	}
	for _, status := range []store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusCommitting} {
		b.refused(b.BeginAgain(t.Context(), b.task(status), "", true), &work.StatusError{Status: status})
	}
	id := b.task(store.TaskStatusWaiting)
	b.disk.fullAfter(0)
	b.refused(b.BeginAgain(t.Context(), id, "", false), errFull)
}

// A task that loses its working copies is told nothing meanwhile, and its agent does not go on
// in them. Other tasks are changed as ever.
func TestBeginAgain_AfreshIsNotDisturbed(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id, other := b.task(store.TaskStatusWaiting), b.task(store.TaskStatusBacklog)
	b.agents.cleanUp = func() {
		b.agents.cleanUp = nil // the first time only
		_, err := b.Tell(t.Context(), id, says("Use a map."))
		b.refused(err, work.ErrChanged)
		b.refused(b.accept(b.now(id)), work.ErrChanged)
		b.refused(b.BeginAgain(t.Context(), id, "", true), work.ErrChanged)
		must(t, b.Start(t.Context(), other, store.TriggerUser, nil))
		b.agents.heard()
	}
	must(t, b.BeginAgain(t.Context(), id, "", true))
	b.heard("cleans up", "waiting to backlog by user")
	must(t, b.Start(t.Context(), id, store.TriggerUser, nil))
}

// What the task has become while its working copies went away stays.
func TestBeginAgain_AfreshOfATaskThatIsGone(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	b.agents.cleanUp = func() { must(t, b.tasks.DeleteTask(t.Context(), id, "")) }
	err := b.BeginAgain(t.Context(), id, "", true)
	b.heard("cleans up")
	b.refused(err, store.ErrTaskNotFound)
}

func TestBeginAgainByItself_AsOftenAsItMay(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusFailed)
	b.refused(b.BeginAgainByItself(t.Context(), id), store.ErrNoAutoRetryLeft) // no kind of failure that can pass
	must(t, b.tasks.SetTaskFailureCategory(t.Context(), id, store.FailureCategoryWorktree))
	must(t, b.BeginAgainByItself(t.Context(), id))
	b.heard("failed to backlog by auto_retry")
	b.wantHistory(id, "failed to backlog by auto_retry")
	b.refused(b.BeginAgainByItself(t.Context(), id), store.ErrNoAutoRetryLeft)
	b.refused(b.BeginAgainByItself(t.Context(), uuid.New()), store.ErrTaskNotFound)
}
