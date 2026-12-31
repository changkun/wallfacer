// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// MayAccept reports whether a person can accept the work of a task: agents have not failed to
// look at it when a rule asks for that and there is no excuse, and the person has looked at all
// changes that need it. It returns the task as they accept it, or what is missing when they
// cannot. The landing asks the same of what it puts on the branch, so what changes from here
// on is not missed.
func (b *Board) MayAccept(ctx context.Context, id uuid.UUID, seen []look.File, anyway []rules.Excuse) (*store.Task, *Refusal) {
	task, refused := b.excused(ctx, id, anyway)
	if refused != nil {
		return nil, refused
	}
	// Work that nobody has reviewed is reviewed before it lands. When that was not possible, it
	// waits for a new review or an excuse.
	if last, ran := task.Reviewed(); ran && last.Outcome == hooks.Impossible && b.lacksReview(task, true) {
		return nil, b.AgainstRule(failRuleReview, rules.RuleReview, b.ruleFor(task).Allows(rules.RuleReview), task.Folders(b.Folders())...)
	}
	files, err := b.Runner.ToLookAt(ctx, task)
	if err != nil {
		return nil, &Refusal{Failure: FailTaskDiff, Cause: err}
	}
	if missing := look.Missing(files, seen); len(missing) > 0 {
		return nil, &Refusal{Failure: failLookFirst, Details: map[string]any{"files": missing}}
	}
	return task, nil
}

// excused returns a waiting task with an exception from each rule that a person has an
// excuse for.
func (b *Board) excused(ctx context.Context, id uuid.UUID, anyway []rules.Excuse) (*store.Task, *Refusal) {
	task, err := b.Store.GetTask(ctx, id)
	if err != nil {
		return nil, &Refusal{Failure: FailTaskNotFound}
	}
	if task.Status != store.TaskStatusWaiting {
		return nil, &Refusal{Failure: FailTaskNotWaiting}
	}
	return b.except(ctx, task, anyway)
}
