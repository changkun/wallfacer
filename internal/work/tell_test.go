// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

func says(text string, on ...comments.Placed) work.Word {
	return work.Word{From: store.Sender{Kind: store.FromPerson}, Text: text, On: on}
}

// letter is a message that nobody has written, so that no task goes on for it.
func (b *bench) letter(id uuid.UUID) {
	b.t.Helper()
	goesOn, err := b.Tell(b.t.Context(), id, work.Word{From: store.Sender{Kind: store.FromWallfacer}, Text: "The checks fail."})
	must(b.t, err)
	if goesOn {
		b.t.Error("the task goes on by itself")
	}
	b.heard()
}

func always(*store.Task) bool { return true }
func never(*store.Task) bool  { return false }

// A task that stands still goes to work on a message, also when there is no room for others,
// and in any other status its agent reads it later.
func TestTell_HasATaskGoOn(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.most = 0
	for status, goesOn := range map[store.TaskStatus]bool{
		store.TaskStatusWaiting: true, store.TaskStatusFailed: true, store.TaskStatusDone: true,
		store.TaskStatusBacklog: false, store.TaskStatusInProgress: false, store.TaskStatusCommitting: false,
	} {
		id := b.task(status)
		got, err := b.Tell(t.Context(), id, says("Use a map."))
		must(t, err)
		if task := b.now(id); got != goesOn || len(task.Inbox) != 1 || (task.Status == status) == goesOn {
			t.Errorf("a task that was %s goes on: %t, and is %s with %+v", status, got, task.Status, task.Inbox)
		}
		if goesOn {
			b.heard(string(status)+" to in_progress by feedback", "runs")
		} else {
			b.heard()
		}
	}
}

func TestTell_IsRefused(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	_, err := b.Tell(t.Context(), uuid.New(), says("Use a map."))
	b.refused(err, store.ErrTaskNotFound)

	id := b.task(store.TaskStatusWaiting)
	word := says("Use a map.")
	word.When = never
	_, err = b.Tell(t.Context(), id, word)
	b.refused(err, work.ErrChanged)
	if task := b.now(id); len(task.Inbox) != 0 || task.Status != store.TaskStatusWaiting {
		t.Errorf("the task is %s with %+v", task.Status, task.Inbox)
	}
	word.When = always
	_, err = b.Tell(t.Context(), id, word)
	must(t, err)
}

// Comments go with a message. Their numbers go on from those that the task had, and they are open
// again when the message does not get to the task.
func TestTell_GivesCommentsWithIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id, over := b.task(store.TaskStatusWaiting), b.task(store.TaskStatusCancelled)
	comment := func(task uuid.UUID) comments.Placed {
		t.Helper()
		thread, err := b.tasks.CommentsOn(task).Begin(comments.Thread{Folder: "repo", Path: "store.go"}, "Wrap it.")
		must(t, err)
		return comments.Placed{Thread: thread, At: comments.Lines{From: 4, To: 4}}
	}
	state := func(task uuid.UUID) comments.State {
		t.Helper()
		threads, err := b.tasks.CommentsOn(task).Threads()
		must(t, err)
		return threads[len(threads)-1].State()
	}
	for _, no := range []int{1, 2} {
		_, err := b.Tell(t.Context(), id, says("", comment(id)))
		must(t, err)
		inbox := b.now(id).Inbox
		if got := inbox[len(inbox)-1].Comments; len(got) != 1 || got[0].No != no || state(id) != comments.Given {
			t.Errorf("the comments of message %d are %+v, and the last is %s", no, got, state(id))
		}
	}
	b.heard("waiting to in_progress by feedback", "runs")
	_, err := b.Tell(t.Context(), over, says("", comment(over)))
	b.refused(err, store.ErrTaskClosed)
	if got := state(over); got != comments.Open {
		t.Errorf("a comment that nobody was given is %s", got)
	}
}

func TestGoOn_WithWhatWaits(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.most = 0
	id := b.task(store.TaskStatusWaiting)
	b.refused(b.GoOn(t.Context(), id, "It goes on.", always), work.ErrChanged) // nothing waits
	b.letter(id)
	b.refused(b.GoOn(t.Context(), id, "It goes on.", never), work.ErrChanged)
	must(t, b.GoOn(t.Context(), id, "It goes on.", always))
	b.heard("waiting to in_progress by feedback", "runs")
	b.wantHistory(id, "span_end feedback_waiting", "waiting to in_progress by feedback", "It goes on.")
	b.refused(b.GoOn(t.Context(), uuid.New(), "", always), store.ErrTaskNotFound)
	id = b.task(store.TaskStatusWaiting)
	b.letter(id)
	b.disk.fullAfter(0)
	b.refused(b.GoOn(t.Context(), id, "", always), errFull)
}

func TestGoOnWithRoom_WaitsForIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	b.letter(id)
	b.most = 0
	b.refused(b.GoOnWithRoom(t.Context(), id, always), &work.NoRoomError{Limit: 0})
	b.most = 1
	b.agents.broken = true
	b.refused(b.GoOnWithRoom(t.Context(), id, always), work.ErrNoAgents)
	b.agents.broken = false
	must(t, b.GoOnWithRoom(t.Context(), id, always))
	b.heard("waiting to in_progress by feedback", "runs")
}
