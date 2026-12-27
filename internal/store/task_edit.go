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

// TaskEdit is a change to what a task asks for and how it runs. A nil field
// stays as it is.
type TaskEdit struct {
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
	Limits             TaskLimits
}

// Schedule is when a task may start by itself; nil At stands for any time.
type Schedule struct{ At *time.Time }

// TaskLimits is a change to how much a task may use. A nil field stays as it is.
type TaskLimits struct {
	Timeout        *int     // minutes
	MaxCostUSD     *float64 // 0 for no limit
	MaxInputTokens *int     // 0 for no limit
}

// EditTask makes all the changes of e or none. A task in the backlog can be
// changed in every way, and one that waits or has failed only in its limits, so
// that it can go on. Anything else is an ErrEditTask.
func (s *Store) EditTask(ctx context.Context, id uuid.UUID, e TaskEdit) error {
	return s.edit(ctx, id, e, func(t *Task) error {
		stopped := t.Status == TaskStatusWaiting || t.Status == TaskStatusFailed
		if t.Status != TaskStatusBacklog && (!stopped || !e.onlyLimits()) {
			return ErrEditTask
		}
		return nil
	})
}

// edit makes the changes of e if the task is allowed to have them.
func (s *Store) edit(ctx context.Context, id uuid.UUID, e TaskEdit, allowed func(*Task) error) error {
	if e.Files != nil {
		return s.editWithFiles(ctx, id, e, allowed)
	}
	return s.mutateTask(id, func(t *Task) error {
		if err := allowed(t); err != nil {
			return err
		}
		e.apply(t)
		return nil
	})
}

func (e TaskEdit) onlyLimits() bool {
	return e.Title == nil && e.Prompt == nil && e.Files == nil && e.Criteria == nil && e.Model == nil &&
		e.Sandbox == nil && e.SandboxByActivity == nil &&
		e.CustomPassPatterns == nil && e.CustomFailPatterns == nil &&
		e.FreshStart == nil && e.MountWorktrees == nil && e.Schedule == nil && e.About == nil
}

// Empty reports whether e changes nothing.
func (e TaskEdit) Empty() bool { return e.onlyLimits() && e.Limits == TaskLimits{} }

// apply makes all changes but that of the files, which are on the disk too.
func (e TaskEdit) apply(t *Task) {
	set(&t.Title, e.Title)
	set(&t.Prompt, e.Prompt)
	set(&t.Criteria, e.Criteria)
	set(&t.FreshStart, e.FreshStart)
	set(&t.MountWorktrees, e.MountWorktrees)
	set(&t.About, e.About)
	set(&t.MaxCostUSD, e.Limits.MaxCostUSD)
	set(&t.MaxInputTokens, e.Limits.MaxInputTokens)
	if e.Limits.Timeout != nil {
		t.Timeout = clampTimeout(*e.Limits.Timeout)
	}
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

// CostSpent reports whether the task has reached the limit on its cost. It stops
// at the end of the turn that does.
func (t *Task) CostSpent() bool { return t.MaxCostUSD > 0 && t.Usage.CostUSD >= t.MaxCostUSD }

// TokensSpent is CostSpent for the limit on input tokens.
func (t *Task) TokensSpent() bool {
	return t.MaxInputTokens > 0 && t.Usage.AllInputTokens() >= t.MaxInputTokens
}

// Spent reports whether a limit keeps the task from going on by itself: one of its own, or
// one of its organization.
func (t *Task) Spent() bool { return t.CostSpent() || t.TokensSpent() || t.Held != nil }
