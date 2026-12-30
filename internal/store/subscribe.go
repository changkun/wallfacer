// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"sync"

	"latere.ai/x/pkg/pubsub"
)

// TaskDelta carries the payload for a single task change notification.
// Deleted is true when the task was removed; Task then holds its ID and its owner.
// For non-delete events, Task is a standalone clone of the mutated task.
type TaskDelta struct {
	Task    *Task
	Deleted bool
}

// Subscribe returns a channel with every change of a task from now on, until stop is called. It is
// closed when whoever reads it is too slow for the changes. A task in it is shared with everybody
// who hears of the change, so nobody writes to it.
func (s *Store) Subscribe() (changes <-chan pubsub.Sequenced[TaskDelta], stop func()) {
	id, changes := s.hub.Subscribe()
	s.subscribers.Add(1)
	return changes, sync.OnceFunc(func() {
		s.hub.Unsubscribe(id)
		s.subscribers.Add(-1)
	})
}

// Subscribers returns how many there are.
func (s *Store) Subscribers() int { return int(s.subscribers.Load()) }

// Watch returns a channel that says when a task has changed. The caller calls stop when done.
func (s *Store) Watch() (changed <-chan struct{}, stop func()) { return s.changed.Watch() }

// WatchComments returns a channel that says when a thread on a file of the workspace has
// changed. The caller calls stop when done.
func (s *Store) WatchComments() (changed <-chan struct{}, stop func()) { return s.comments.Watch() }

// notify stamps a TaskDelta with a sequence number and fans out to all
// subscribers. Must be called with s.mu held (at least read-locked) so
// that the task pointer is stable while we copy it.
func (s *Store) notify(task *Task, deleted bool) {
	var td TaskDelta
	if deleted {
		td = TaskDelta{Task: &Task{ID: task.ID, CreatedBy: task.CreatedBy, OrgID: task.OrgID}, Deleted: true}
	} else {
		td = TaskDelta{Task: copyTask(task), Deleted: false}
	}
	s.hub.Publish(td)
	s.changed.Ring()
}

// DeltasSince returns all buffered SequencedDeltas with Seq > seq.
// The second return value is true when the requested seq predates the oldest
// entry in the replay buffer (gap-too-old). Nobody writes to the tasks, as with [Store.Subscribe].
func (s *Store) DeltasSince(seq int64) ([]pubsub.Sequenced[TaskDelta], bool) {
	return s.hub.Since(seq)
}

// OpenID identifies this opening of the store. The numbers of its changes start
// again with each, so a number means something only together with this id.
func (s *Store) OpenID() string { return s.openID }

// copyTask returns a standalone clone of t.
func copyTask(t *Task) *Task {
	cp := deepCloneTask(t)
	return &cp
}
