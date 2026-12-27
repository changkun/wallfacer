// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import "latere.ai/x/pkg/pubsub"

// TaskDelta carries the payload for a single task change notification.
// Deleted is true when the task was removed; Task then holds its ID and its owner.
// For non-delete events, Task is a standalone clone of the mutated task.
type TaskDelta struct {
	Task    *Task
	Deleted bool
}

// Subscribe registers a channel that receives a SequencedDelta whenever task
// state changes. The caller must call Unsubscribe with the returned ID when done.
func (s *Store) Subscribe() (int, <-chan pubsub.Sequenced[TaskDelta]) {
	return s.hub.Subscribe()
}

// SubscriberCount returns the number of currently active SSE subscribers.
func (s *Store) SubscriberCount() int {
	return s.hub.SubscriberCount()
}

// Unsubscribe removes the subscriber and drains any buffered deltas.
func (s *Store) Unsubscribe(id int) {
	s.hub.Unsubscribe(id)
}

// SubscribeWake registers a lightweight wake channel that receives a struct{}
// signal whenever task state changes. The channel has capacity 1 so that rapid
// bursts of notifications coalesce.
func (s *Store) SubscribeWake() (int, <-chan struct{}) {
	return s.hub.SubscribeWake()
}

// UnsubscribeWake removes the wake subscriber.
func (s *Store) UnsubscribeWake(id int) {
	s.hub.UnsubscribeWake(id)
}

// WatchComments returns a channel that says when a thread on a file of the workspace has
// changed. The caller calls stop when done.
func (s *Store) WatchComments() (changed <-chan struct{}, stop func()) {
	id, changed := s.comments.SubscribeWake()
	return changed, func() { s.comments.UnsubscribeWake(id) }
}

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
}

// DeltasSince returns all buffered SequencedDeltas with Seq > seq.
// The second return value is true when the requested seq predates the oldest
// entry in the replay buffer (gap-too-old).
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

// cloneTaskDelta deep-copies a TaskDelta for the pub/sub hub's replay buffer
// and subscriber fan-out. Without this, a subscriber mutating the received
// Task pointer would corrupt the replay buffer and other subscribers' views.
func cloneTaskDelta(td TaskDelta) TaskDelta {
	clone := td
	if td.Task != nil {
		clone.Task = copyTask(td.Task)
	}
	return clone
}
