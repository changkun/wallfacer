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

// ListTasksByStatus returns all tasks with the given status, sorted by position then creation time.
func (s *Store) ListTasksByStatus(_ context.Context, status TaskStatus) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := s.tasksByStatus[status]
	tasks := make([]Task, 0, len(ids))
	for id := range ids {
		t := s.tasks[id]
		if t == nil {
			continue // defensive: index and task map should always be in sync
		}
		tasks = append(tasks, cloneTask(t))
	}
	slices.SortFunc(tasks, cmpTaskPositionCreatedAt)
	return tasks
}

// CountByStatus returns the number of active tasks with the given status in O(1).
func (s *Store) CountByStatus(status TaskStatus) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.tasksByStatus[status])
}

// CountRegularInProgress returns how many tasks are in progress, without those
// that are being tested. They have a limit of their own.
func (s *Store) CountRegularInProgress() int { return s.countInProgress(false) }

// CountTestsInProgress returns how many tasks are being tested.
func (s *Store) CountTestsInProgress() int { return s.countInProgress(true) }

func (s *Store) countInProgress(tests bool) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for id := range s.tasksByStatus[TaskStatusInProgress] {
		if t := s.tasks[id]; t != nil && t.IsTestRun == tests {
			count++
		}
	}
	return count
}

// ListSummaries returns the summaries of the tasks that p may see by finding
// tasks that have a summary.json blob, then reading each one. Tasks without
// one have no entry in the returned slice.
func (s *Store) ListSummaries(ctx context.Context, p *Principal) ([]TaskSummary, error) {
	owners, err := s.backend.ListBlobOwners("summary.json")
	if err != nil {
		return nil, fmt.Errorf("list summary owners: %w", err)
	}

	var summaries []TaskSummary
	for _, id := range owners {
		if _, ok := s.FindTask(ctx, p, id); p != nil && !ok {
			continue
		}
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

// ListTasks returns all tasks, optionally including archived ones.
func (s *Store) ListTasks(_ context.Context, includeArchived bool) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tasks := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		if !includeArchived && t.Archived {
			continue
		}
		tasks = append(tasks, cloneTask(t))
	}
	slices.SortFunc(tasks, cmpTaskPositionCreatedAt)
	return tasks
}

// ListTasksAndSeq returns the tasks that p may see together with the number of
// the last change they contain, read under one lock.
func (s *Store) ListTasksAndSeq(_ context.Context, p *Principal, includeArchived bool) ([]Task, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tasksForPrincipal(p, includeArchived), s.hub.LatestSeq(), nil
}

// ListWaitingTasksWithSession returns all waiting tasks that have a non-nil
// SessionID and no outcome of a review.
// Used by tryAutoReview to find tasks eligible for adversarial verification.
func (s *Store) ListWaitingTasksWithSession(_ context.Context) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []Task
	for id := range s.tasksByStatus[TaskStatusWaiting] {
		t := s.tasks[id]
		if t == nil || t.SessionID == nil || *t.SessionID == "" {
			continue
		}
		if t.ReviewOutcome != "" {
			continue
		}
		result = append(result, cloneTask(t))
	}
	slices.SortFunc(result, cmpTaskPositionCreatedAt)
	return result
}

// TasksDependingOn returns all non-terminal tasks whose DependsOn contains
// taskID. Non-terminal statuses are backlog, in_progress, waiting, and failed.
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
		if slices.Contains(t.DependsOn, taskIDStr) {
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
