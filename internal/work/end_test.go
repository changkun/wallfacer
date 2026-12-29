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
