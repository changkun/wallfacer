// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

func TestStart_BeginsWithATaskOfTheBacklog(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusBacklog)
	must(t, b.Start(t.Context(), id, store.TriggerUser, nil))
	if got := b.now(id).Status; got != store.TaskStatusInProgress {
		t.Errorf("the task is %s", got)
	}
	b.heard("backlog to in_progress by user", "runs")
	b.wantHistory(id, "backlog to in_progress by user")
}

func TestStart_IsRefused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		by   store.Trigger
		when func(*store.Task) bool
		set  func(*bench)
		want error // nil when the task starts
	}{
		"a workspace that is full, for automation": {by: store.TriggerAutoPromote, set: func(b *bench) { b.most = 1 }, want: &work.NoRoomError{Limit: 1}},
		"a server that is full, for automation":    {by: store.TriggerAutoPromote, set: func(b *bench) { b.agents.most = 1 }, want: &work.NoRoomError{Limit: 1}},
		"a server that is full, for a person":      {by: store.TriggerUser, set: func(b *bench) { b.agents.most = 1 }},
		"agents that cannot start, for automation": {by: store.TriggerAutoPromote, set: func(b *bench) { b.agents.broken = true }, want: work.ErrNoAgents},
		"agents that cannot start, for a person":   {by: store.TriggerUser, set: func(b *bench) { b.agents.broken = true }},
		"a condition that does not hold any more":  {by: store.TriggerAutoPromote, when: func(*store.Task) bool { return false }, want: work.ErrChanged},
		"a condition that holds":                   {by: store.TriggerAutoPromote, when: func(t *store.Task) bool { return t.Status == store.TaskStatusBacklog }},
		"a disk that is full":                      {by: store.TriggerUser, set: func(b *bench) { b.disk.fullAfter(0) }, want: errFull},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.task(store.TaskStatusInProgress)
			id := b.task(store.TaskStatusBacklog)
			if tc.set != nil {
				tc.set(b)
			}
			err := b.Start(t.Context(), id, tc.by, tc.when)
			if tc.want == nil {
				must(t, err)
				return
			}
			b.refused(err, tc.want)
			if got := b.now(id).Status; got != store.TaskStatusBacklog {
				t.Errorf("the task is %s", got)
			}
			if want := !errors.Is(err, errFull); work.IsRefusal(err) != want {
				t.Errorf("that %v is a refusal: %t, want %t", err, !want, want)
			}
		})
	}
}

func TestStart_OnlyFromTheBacklog(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for _, status := range []store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusDone} {
		b.refused(b.Start(t.Context(), b.task(status), store.TriggerUser, nil), &work.StatusError{Status: status})
	}
	b.refused(b.Start(t.Context(), uuid.New(), store.TriggerUser, nil), store.ErrTaskNotFound)
}

// A person who starts more tasks than may run has them start later. They can take that back.
func TestStart_QueuesWhatHasNoRoom(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.most = 1
	b.task(store.TaskStatusInProgress)
	id := b.task(store.TaskStatusBacklog)
	must(t, b.Unqueue(t.Context(), id)) // it is not queued yet
	must(t, b.Start(t.Context(), id, store.TriggerUser, nil))
	first := b.now(id)
	if first.Status != store.TaskStatusBacklog || first.QueuedAt == nil {
		t.Fatalf("the task is %s, queued at %v", first.Status, first.QueuedAt)
	}
	must(t, b.Start(t.Context(), id, store.TriggerUser, nil))
	if again := b.now(id).QueuedAt; !again.Equal(*first.QueuedAt) {
		t.Error("a second start took the place of the task away")
	}
	must(t, b.Unqueue(t.Context(), id))
	if at := b.now(id).QueuedAt; at != nil {
		t.Errorf("the task is still queued, at %v", at)
	}
	must(t, b.Start(t.Context(), id, store.TriggerUser, nil))
	b.heard() // no agent has begun
	b.most = 2
	must(t, b.Start(t.Context(), id, store.TriggerAutoPromote, nil))
	if now := b.now(id); now.Status != store.TaskStatusInProgress || now.QueuedAt != nil {
		t.Errorf("the task is %s, queued at %v", now.Status, now.QueuedAt)
	}
	b.heard("backlog to in_progress by user", "runs")
	b.wantHistory(id, "Queued. Starts when another task ends.", "Removed from the queue.", "Queued. Starts when another task ends.", "backlog to in_progress by user")
	b.refused(b.Unqueue(t.Context(), id), &work.StatusError{Status: store.TaskStatusInProgress})
}

// One place is left on the server, and many starts come at once in two workspaces.
func TestStart_AtOnceTakesOnePlaceOnce(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		by   store.Trigger
		most int // on the server
		want int
	}{
		"by the automation, on the server": {store.TriggerAutoPromote, 3, 1},
		"by people, in each workspace":     {store.TriggerUser, 0, 4},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			both := newServer(t, 2)
			for _, b := range both {
				b.agents.most = tc.most
				b.most = 3
				b.task(store.TaskStatusInProgress)
			}
			var starts sync.WaitGroup
			for i := range 20 {
				b := both[i%2]
				id := b.task(store.TaskStatusBacklog)
				starts.Go(func() {
					err := b.Start(t.Context(), id, tc.by, nil)
					if _, full := errors.AsType[*work.NoRoomError](err); err != nil && !full {
						t.Error(err)
					}
				})
			}
			starts.Wait()
			begun := -2 // were at work before
			for _, b := range both {
				begun += b.tasks.CountByStatus(store.TaskStatusInProgress)
			}
			if begun != tc.want {
				t.Errorf("%d tasks have started, want %d", begun, tc.want)
			}
		})
	}
}

// Who starts a task that others can change has read it. The automation has not.
func TestStart_ByAPersonMeansThatTheyHaveReadTheText(t *testing.T) {
	t.Parallel()
	for by, seen := range map[store.Trigger]bool{store.TriggerUser: true, store.TriggerAutoPromote: false} {
		b := newBench(t)
		id := b.task(store.TaskStatusBacklog)
		must(t, b.tasks.SetShared(t.Context(), id, &store.Shared{ID: "K1", ChangedBy: "ada"}))
		must(t, b.Start(t.Context(), id, by, nil))
		if got := b.now(id).Shared.ChangedBy == ""; got != seen {
			t.Errorf("started by %s, the change of the text is seen: %t, want %t", by, got, seen)
		}
	}
}
