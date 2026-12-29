// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/parts"
)

// A Part is what a task of the kind TaskKindPart has besides. The agent of another task, the
// lead, has given it a piece of the work of that one. What it has to do is its prompt, what it
// has to show its criteria, and the parts that it comes after are its dependencies.
//
// Lists of tasks have no parts, because a person works with the task. [Store.PartsOf] and
// [Store.ListWork] have them, and by its ID a part is found like any task.
//
//ts:export
type Part struct {
	Lead uuid.UUID `json:"lead"`
	Name string    `json:"name"` // no other part of the lead has it
	// Reads is set when the part changes no files. Its answer is the result then.
	Reads bool `json:"reads,omitzero"`
	// Small has the model for titles and summaries do the part.
	Small bool `json:"small,omitzero"`
	// Review is how its work is reviewed. It is empty for a part that reads.
	Review hooks.Method `json:"review,omitempty"`
	// Returns is how many times in a row its work did not fit that of the lead.
	Returns int `json:"returns,omitzero"`
	// Dropped is set when the lead has begun again without what was done before. Only what the
	// part has used counts then.
	Dropped bool `json:"dropped,omitzero"`
}

// PlanChange is one time that the agent of a task has split its work or changed how it is split.
//
//ts:export
type PlanChange struct {
	Turn      int       `json:"turn"`
	At        time.Time `json:"at"`
	Why       string    `json:"why,omitempty"`
	Added     []string  `json:"added,omitempty"` // the names of parts, as in the two below
	Changed   []string  `json:"changed,omitempty"`
	Cancelled []string  `json:"cancelled,omitempty"`
}

// PartsCount is how far the parts of a task are, and what all of them have used. The store counts
// them anew with each change of one, and when it is opened.
//
//ts:export
type PartsCount struct {
	All  int `json:"all,omitzero"` // without the cancelled ones
	Done int `json:"done,omitzero"`
	// Going are those that go on without a word from the lead: they are at work, are merged,
	// or begin as soon as there is room.
	Going    int       `json:"going,omitzero"`
	Usage    TaskUsage `json:"usage,omitzero"`
	WorkedMS int64     `json:"worked_ms,omitzero"`
}

// Open is how many parts are not over.
func (c PartsCount) Open() int { return c.All - c.Done }

// WaitsForParts reports whether the task stands still while its parts go on. Its work is not
// finished then, and its person has nothing to do.
func (t *Task) WaitsForParts() bool {
	return t.Status == TaskStatusWaiting && !t.IsStopped() && t.Parts.Going > 0
}

// IsPart reports whether the task is a piece of the work of another one.
func (t *Task) IsPart() bool { return t.Kind == TaskKindPart && t.Part != nil }

// isOf reports whether a task is a part of this lead that counts.
func (t *Task) isOf(lead uuid.UUID) bool {
	return t.IsPart() && t.Part.Lead == lead && !t.Part.Dropped
}

// asSenderTo returns the task as the sender of a message to another one.
func (t *Task) asSenderTo(other *Task) Sender {
	s := Sender{Kind: FromTask, Task: t.ID, Name: t.Label()}
	switch {
	case t.isOf(other.ID):
		s.Part = t.Part.Name
	case other.isOf(t.ID):
		s.Part = parts.NameOfLead
	}
	return s
}

// PartsOf returns the parts of a task in the order in which they were added.
func (s *Store) PartsOf(_ context.Context, lead uuid.UUID) []Task {
	return s.list(func(t *Task) bool { return t.isOf(lead) })
}

// ListWork returns the tasks and their parts with one of these statuses, or all without one.
func (s *Store) ListWork(_ context.Context, statuses ...TaskStatus) []Task {
	return s.list(func(t *Task) bool { return len(statuses) == 0 || slices.Contains(statuses, t.Status) })
}

// ReadyParts returns the parts that wait for nothing but room, those of the oldest first.
func (s *Store) ReadyParts(_ context.Context) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ready := s.listLocked(func(t *Task) bool { return s.canBegin(t) })
	slices.SortStableFunc(ready, func(a, b Task) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return ready
}

// CanBegin reports whether a task is one of the [Store.ReadyParts].
func (s *Store) CanBegin(part *Task) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.canBegin(part)
}

// canBegin is CanBegin for a caller that holds s.mu.
func (s *Store) canBegin(t *Task) bool {
	return t.IsPart() && t.Status == TaskStatusBacklog && !t.IsStopped() && s.isFree(t)
}

// partsIn returns all parts of a task that are in a map, also those that do not count any more,
// in the order in which they were added.
func partsIn(tasks map[uuid.UUID]*Task, lead uuid.UUID) []*Task {
	var parts []*Task
	for _, t := range tasks {
		if t.IsPart() && t.Part.Lead == lead {
			parts = append(parts, t)
		}
	}
	slices.SortFunc(parts, func(a, b *Task) int { return a.Position - b.Position })
	return parts
}

// stopParts has the parts of a task stand still that go on, until its agent goes on with them.
func (s *Store) stopParts(ctx context.Context, lead uuid.UUID) error {
	for _, part := range s.PartsOf(ctx, lead) {
		err := s.mutateTask(part.ID, func(t *Task) error {
			if !s.goes(t) || t.Status == TaskStatusCommitting {
				return errAsleep
			}
			t.FailureCategory = FailureCategoryStopped
			return nil
		})
		if err != nil && !errors.Is(err, errAsleep) {
			return fmt.Errorf("stop the part %q: %w", part.Part.Name, err)
		}
	}
	return nil
}

// DropParts leaves the parts of a task behind that begins again without what was done before. The
// caller ends their agents.
func (s *Store) DropParts(ctx context.Context, lead uuid.UUID) error {
	for _, part := range s.PartsOf(ctx, lead) {
		if err := s.setStatus(part.ID, func(t *Task) error {
			if !t.Status.IsFinished() {
				t.enter(TaskStatusCancelled)
			}
			t.Part.Dropped = true
			return nil
		}); err != nil {
			return fmt.Errorf("leave the part %q behind: %w", part.Part.Name, err)
		}
	}
	return nil
}

// goes reports whether a part goes on without a word from its lead. One that waits for its person
// to allow the hooks of a repository does so once they have answered. The caller holds s.mu.
func (s *Store) goes(t *Task) bool {
	switch t.Status {
	case TaskStatusInProgress, TaskStatusCommitting:
		return true
	case TaskStatusBacklog:
		return s.canBegin(t)
	case TaskStatusFailed:
		return t.IsAsked(0) || !t.IsStopped() && IsAutoRetryEligible(*t, t.FailureCategory)
	default:
		return t.IsAsked(0) || t.HasNews() || t.HeldHooks != nil && !t.IsStopped()
	}
}

// Goes reports whether a part goes on without a word from its lead.
func (s *Store) Goes(part *Task) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.goes(part)
}

// isFree reports whether everything that a part comes after is done. The caller holds s.mu.
func (s *Store) isFree(t *Task) bool { return len(s.unfinishedBefore(t)) == 0 }

// unfinishedBefore returns the parts that one comes after and that are not done, with nil for one
// that is not there. The caller holds s.mu.
func (s *Store) unfinishedBefore(t *Task) (before []*Task) {
	for _, id := range t.DependsOn {
		is, err := uuid.Parse(id)
		if part := s.tasks[is]; err != nil || part == nil || part.Status != TaskStatusDone {
			before = append(before, part)
		}
	}
	return before
}

// countParts counts the parts of a task. The caller holds s.mu.
func (s *Store) countParts(lead uuid.UUID) PartsCount {
	var c PartsCount
	for _, t := range partsIn(s.tasks, lead) {
		c.Usage.Add(t.Usage)
		c.WorkedMS += t.WorkedMS
		if t.Part.Dropped || t.Status == TaskStatusCancelled {
			continue
		}
		c.All++
		if t.Status == TaskStatusDone {
			c.Done++
		}
		if s.goes(t) {
			c.Going++
		}
	}
	return c
}

// leadOf returns the task that a part belongs to, or nil for one that is no part. The caller
// holds s.mu.
func (s *Store) leadOf(part *Task) *Task {
	if !part.IsPart() {
		return nil
	}
	return s.tasks[part.Part.Lead]
}

// recount puts the count of the parts on their lead after one of them has changed, with what the
// lead hears of them, and tells the subscribers when either is another one. It is not saved,
// because it is found anew when the store is opened. The caller holds s.mu for writing.
func (s *Store) recount(part *Task) {
	lead := s.leadOf(part)
	if lead == nil {
		return
	}
	next := deepCloneTask(lead)
	next.Parts = s.countParts(lead.ID)
	if called := s.call(&next); !called && next.Parts == lead.Parts {
		return
	}
	s.tasks[lead.ID] = &next
	s.notify(&next, false)
}
