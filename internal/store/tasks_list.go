// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
)

// cmpTaskPositionCreatedAt orders tasks by Position ascending, then CreatedAt ascending. Two
// that a coarse clock gives the same time are told apart by their ID, so that a list has the
// same order each time it is read.
func cmpTaskPositionCreatedAt(a, b Task) int {
	if c := cmp.Compare(a.Position, b.Position); c != 0 {
		return c
	}
	if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
		return c
	}
	return bytes.Compare(a.ID[:], b.ID[:])
}

// list returns the tasks and parts that are wanted, in the order of the board.
func (s *Store) list(wanted func(*Task) bool) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listLocked(wanted)
}

// listLocked is list for a caller that holds s.mu.
func (s *Store) listLocked(wanted func(*Task) bool) []Task {
	tasks := []Task{}
	for _, t := range s.tasks {
		if wanted(t) {
			tasks = append(tasks, cloneTask(t))
		}
	}
	slices.SortFunc(tasks, cmpTaskPositionCreatedAt)
	return tasks
}

// ListTasksByStatus returns all tasks with the given status, sorted by position then creation time.
// Their parts are not among them, see [Part].
func (s *Store) ListTasksByStatus(_ context.Context, status TaskStatus) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := s.tasksByStatus[status]
	tasks := make([]Task, 0, len(ids))
	for id := range ids {
		if t := s.tasks[id]; t != nil && !t.IsPart() {
			tasks = append(tasks, cloneTask(t))
		}
	}
	slices.SortFunc(tasks, cmpTaskPositionCreatedAt)
	return tasks
}

// CountByStatus returns the number of tasks and parts with the given status in O(1).
func (s *Store) CountByStatus(status TaskStatus) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.tasksByStatus[status])
}

// ListSummaries returns the summaries of the tasks by finding those that have a
// summary.json blob, then reading each one. Tasks without one have no entry in
// the returned slice.
func (s *Store) ListSummaries(context.Context) ([]TaskSummary, error) {
	owners, err := s.backend.ListBlobOwners("summary.json")
	if err != nil {
		return nil, fmt.Errorf("list summary owners: %w", err)
	}

	var summaries []TaskSummary
	for _, id := range owners {
		summary, err := s.LoadSummary(id)
		if err != nil {
			logger.Store.Warn("failed to load summary", "id", id, "error", err)
			continue
		}
		if summary != nil {
			summaries = append(summaries, *summary)
		}
	}
	return summaries, nil
}

// ListTasks returns all tasks, optionally including archived ones, without their parts, see
// [Part].
func (s *Store) ListTasks(_ context.Context, includeArchived bool) []Task {
	return s.list(func(t *Task) bool { return (includeArchived || !t.Archived) && !t.IsPart() })
}

// OpenCount is how many tasks are at work, and how many wait for their person.
type OpenCount struct{ AtWork, Waiting int }

// CountOpen counts the open tasks without the archived ones. A task whose parts go on is at
// work. It looks at no task that has ended or has not begun, so it costs little in a store with
// a long history.
func (s *Store) CountOpen() (count OpenCount) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, status := range []TaskStatus{TaskStatusInProgress, TaskStatusCommitting, TaskStatusWaiting, TaskStatusFailed} {
		for id := range s.tasksByStatus[status] {
			t := s.tasks[id]
			switch {
			case t == nil || t.Archived || t.IsPart():
			case t.Status == TaskStatusInProgress || t.Status == TaskStatusCommitting || t.WaitsForParts():
				count.AtWork++
			default:
				count.Waiting++
			}
		}
	}
	return count
}

// ListTasksAndSeq returns the tasks and their parts, together with the number of the last
// change they contain, read under one lock.
func (s *Store) ListTasksAndSeq(_ context.Context, includeArchived bool) ([]Task, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listLocked(func(t *Task) bool {
		return includeArchived || !cmp.Or(s.leadOf(t), t).Archived
	}), s.hub.LatestSeq(), nil
}

// TasksDependingOn returns all non-terminal tasks whose DependsOn contains
// taskID. Non-terminal statuses are backlog, in_progress, waiting, and failed.
// A part is not among them: what becomes of it without the one that it comes after is up to
// its lead.
// The returned slice contains deep copies safe for use outside the lock.
func (s *Store) TasksDependingOn(_ context.Context, taskID uuid.UUID) ([]*Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	taskIDStr := taskID.String()
	var result []*Task
	for _, t := range s.tasks {
		switch t.Status {
		case TaskStatusBacklog, TaskStatusInProgress, TaskStatusWaiting, TaskStatusFailed:
		default:
			continue
		}
		if !t.IsPart() && slices.Contains(t.DependsOn, taskIDStr) {
			cp := deepCloneTask(t)
			result = append(result, &cp)
		}
	}
	return result, nil
}

// cloneTask returns a deep copy of t so that callers cannot accidentally
// mutate store-owned state through shared slice/map/pointer fields.
// It is the canonical outward-facing wrapper for deepCloneTask; all read
// paths that expose Task values to callers must go through cloneTask or
// deepCloneTask directly.
func cloneTask(t *Task) Task {
	return deepCloneTask(t)
}

// Knows reports whether the store holds this task, deleted ones included.
func (s *Store) Knows(id uuid.UUID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tasks[id] != nil || s.deleted[id] != nil
}

// GetTask returns a deep copy of the task with the given ID.  Every
// mutable field (slices, maps, pointer-backed structs, and pointer-to-string
// fields) is duplicated so that callers cannot mutate store-owned state
// after the lock is released.
func (s *Store) GetTask(_ context.Context, id uuid.UUID) (*Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	t, ok := s.tasks[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	cp := deepCloneTask(t)
	return &cp, nil
}
