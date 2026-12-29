// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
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

func TestBeginAgain_IsRefused(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for _, fresh := range []bool{false, true} {
		b.refused(b.BeginAgain(t.Context(), uuid.New(), "", fresh), store.ErrTaskNotFound)
	}
	id := b.task(store.TaskStatusWaiting)
	b.disk.fullAfter(0)
	b.refused(b.BeginAgain(t.Context(), id, "", false), errFull)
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
