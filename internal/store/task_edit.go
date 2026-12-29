// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/harness"
)

// ErrEditTask refuses a change to what an agent has already been told.
var ErrEditTask = errors.New("the task is not in the backlog")

// TaskText is what a task asks for in words. A part that is nil is not told.
type TaskText struct {
	Prompt   *string `json:"prompt,omitzero"`
	Criteria *string `json:"criteria,omitzero"`
}

// TextChangedError refuses a text that was written for another one than the task has by now.
type TextChangedError struct{ Prompt, Criteria string } // as they are

func (*TextChangedError) Error() string { return "the text of the task was changed meanwhile" }

// TaskEdit is a change to what a task asks for and how it runs. A nil field
// stays as it is.
type TaskEdit struct {
	// Was is the text that the change was written for. With another one in its place, there is no change.
	Was                TaskText
	Title              *string
	Prompt             *string
	Files              *[]attachment.Source // all that the task is to have
	Criteria           *string
	Model              *string
	Sandbox            *harness.ID
	SandboxByActivity  *map[SandboxActivity]harness.ID
	CustomPassPatterns []string
	CustomFailPatterns []string
	FreshStart         *bool
	MountWorktrees     *bool
	Schedule           *Schedule
	About              **About // to nil for a task that is for nothing outside
	Budget             *Budget // the whole of it
	FlowID             *string
}

// Schedule is when a task may start by itself; nil At stands for any time.
type Schedule struct{ At *time.Time }

// EditTask makes all the changes of e or none. A task in the backlog can be
// changed in every way, and one that waits or has failed only in its budget.
// Anything else is an ErrEditTask. See [TextChangedError] for a change that comes too late.
func (s *Store) EditTask(ctx context.Context, id uuid.UUID, e TaskEdit) error {
	return s.edit(ctx, id, e, func(t *Task) error {
		stopped := t.Status == TaskStatusWaiting || t.Status == TaskStatusFailed
		if t.Status != TaskStatusBacklog && (!stopped || !e.onlyBudget()) {
			return ErrEditTask
		}
		other := func(was *string, is string) bool { return was != nil && *was != is }
		if other(e.Was.Prompt, t.Prompt) || other(e.Was.Criteria, t.Criteria) {
			return &TextChangedError{Prompt: t.Prompt, Criteria: t.Criteria}
		}
		return nil
	})
}

// edit makes the changes of e if the task is allowed to have them.
func (s *Store) edit(ctx context.Context, id uuid.UUID, e TaskEdit, allowed func(*Task) error) error {
	change := func(t *Task) error {
		if err := allowed(t); err != nil {
			return err
		}
		e.apply(t)
		return nil
	}
	if e.Files != nil {
		return s.mutateWithFiles(ctx, id, *e.Files, change)
	}
	return s.mutateTask(id, change)
}

func (e TaskEdit) onlyBudget() bool {
	return e.Title == nil && e.Prompt == nil && e.Files == nil && e.Criteria == nil && e.Model == nil &&
		e.Sandbox == nil && e.SandboxByActivity == nil &&
		e.CustomPassPatterns == nil && e.CustomFailPatterns == nil &&
		e.FreshStart == nil && e.MountWorktrees == nil && e.Schedule == nil && e.About == nil && e.FlowID == nil
}

// Empty reports whether e changes nothing.
func (e TaskEdit) Empty() bool { return e.onlyBudget() && e.Budget == nil }

// apply makes all changes but that of the files, which are on the disk too.
func (e TaskEdit) apply(t *Task) {
	set(&t.Title, e.Title)
	set(&t.Prompt, e.Prompt)
	set(&t.Criteria, e.Criteria)
	set(&t.FreshStart, e.FreshStart)
	set(&t.MountWorktrees, e.MountWorktrees)
	set(&t.About, e.About)
	set(&t.Budget, e.Budget)
	set(&t.FlowID, e.FlowID)
	if e.Model != nil {
		t.ModelOverride = modelOverride(*e.Model)
	}
	if e.Sandbox != nil {
		t.Sandbox = harness.NormalizeID(string(*e.Sandbox))
	}
	if e.SandboxByActivity != nil {
		t.SandboxByActivity = normalizeSandboxByActivity(*e.SandboxByActivity)
	}
	if e.CustomPassPatterns != nil {
		t.CustomPassPatterns = slices.Clone(e.CustomPassPatterns)
	}
	if e.CustomFailPatterns != nil {
		t.CustomFailPatterns = slices.Clone(e.CustomFailPatterns)
	}
	if e.Schedule != nil {
		t.ScheduledAt = nil
		if at := e.Schedule.At; at != nil {
			t.ScheduledAt = new(*at)
		}
	}
}

func set[T any](field, to *T) {
	if to != nil {
		*field = *to
	}
}

// modelOverride is the stored form of a model that was asked for; nil means
// the default.
func modelOverride(model string) *string {
	if model = strings.TrimSpace(model); model == "" {
		return nil
	}
	return &model
}
