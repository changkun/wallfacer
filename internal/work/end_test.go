// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/work"
)

func TestCancel_EndsWhatIsNotOver(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for _, status := range []store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusFailed} {
		id := b.task(status)
		before, err := b.Cancel(t.Context(), id)
		must(t, err)
		if before.Status != status || b.now(id).Status != store.TaskStatusCancelled {
			t.Errorf("a task that was %s was %s and is %s", status, before.Status, b.now(id).Status)
		}
		want := []string{"stops", string(status) + " to cancelled by user", "cleans up"}
		if status == store.TaskStatusBacklog {
			want = want[:2] // it has no working copy
		}
		b.heard(want...)
		b.wantHistory(id, map[bool][]string{
			true:  {"span_end feedback_waiting", "waiting to cancelled by user"},
			false: {string(status) + " to cancelled by user"},
		}[status == store.TaskStatusWaiting]...)
	}
	for _, status := range []store.TaskStatus{store.TaskStatusCommitting, store.TaskStatusDone, store.TaskStatusCancelled} {
		_, err := b.Cancel(t.Context(), b.task(status))
		b.refused(err, &work.StatusError{Status: status})
	}
	_, err := b.Cancel(t.Context(), uuid.New())
	b.refused(err, store.ErrTaskNotFound)
	id := b.task(store.TaskStatusWaiting)
	b.disk.fullAfter(0)
	_, err = b.Cancel(t.Context(), id)
	b.refused(err, errFull)
}

// An agent that does not leave its working copy holds up the one who has cancelled its task, and
// nobody else.
func TestCancel_WaitsForNoAgentWhileOthersWait(t *testing.T) {
	t.Parallel()
	both := newServer(t, 2)
	leaves, waits := make(chan struct{}), make(chan struct{})
	both[0].agents.cleanUp = func() { close(waits); <-leaves }
	id := both[0].task(store.TaskStatusInProgress)
	cancelled := make(chan error, 1)
	go func() { _, err := both[0].Cancel(t.Context(), id); cancelled <- err }()
	testwait.Closed(t, waits)
	must(t, both[1].Start(t.Context(), both[1].task(store.TaskStatusBacklog), store.TriggerUser, nil))
	close(leaves)
	must(t, <-cancelled)
}

// A task that was cancelled or deleted can begin again. It does not before its working copies are
// gone, or its agent would lose them.
func TestCancel_AndDiscardAreNotUndoneHalfway(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for name, end := range map[string]func(uuid.UUID) error{
		"cancel":  func(id uuid.UUID) error { _, err := b.Cancel(t.Context(), id); return err },
		"discard": func(id uuid.UUID) error { return b.Discard(t.Context(), id, "") },
	} {
		id := b.task(store.TaskStatusWaiting)
		b.agents.cleanUp = func() {
			b.agents.heard()
			if name == "discard" {
				must(t, b.tasks.RestoreTask(t.Context(), id))
			}
			b.refused(b.BeginAgain(t.Context(), id, "", false), work.ErrChanged)
		}
		must(t, end(id))
		b.heard("cleans up")
		must(t, b.BeginAgain(t.Context(), id, "", false))
		b.agents.heard()
	}
}

func TestDiscard_PutsATaskIntoTheTrash(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for status, want := range map[store.TaskStatus][]string{
		store.TaskStatusBacklog: {"backlog to the trash by user"},
		store.TaskStatusDone:    {"done to the trash by user", "cleans up"},
		// Nothing works on it when it comes back.
		store.TaskStatusInProgress: {"in_progress to cancelled by user", "in_progress to the trash by user", "stops", "cleans up"},
	} {
		id := b.task(status)
		must(t, b.Discard(t.Context(), id, "not needed"))
		b.heard(want...)
		b.refused(b.Discard(t.Context(), id, ""), store.ErrTaskNotFound)
	}
	b.refused(b.Discard(t.Context(), b.task(store.TaskStatusCommitting), ""), &work.StatusError{Status: store.TaskStatusCommitting})
}

// The agent of a task that is cancelled is stopped, also when that is all that could be saved.
func TestDiscard_OnAFullDisk(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusInProgress)
	b.disk.fullAfter(0)
	b.refused(b.Discard(t.Context(), id, ""), errFull)
	b.disk.fullAfter(1)
	b.disk.noBlobs = true
	err := b.Discard(t.Context(), id, "")
	b.heard("in_progress to cancelled by user", "stops")
	b.refused(err, errFull)
}
