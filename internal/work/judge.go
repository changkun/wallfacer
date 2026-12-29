// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// The methods in this file take a task as its caller has seen it. The caller has asked git
// about its work then, or a person has looked at it, and what they found out holds for no
// other work. A task that is another one by now is refused with [ErrChanged].

// HasChanged reports whether a task is not as somebody has seen it.
func HasChanged(seen, now *store.Task) bool {
	return now.Status != seen.Status || !now.UpdatedAt.Equal(seen.UpdatedAt)
}

func (h held) unchanged(ctx context.Context, seen *store.Task) error {
	now, err := h.task(ctx, seen.ID)
	if err == nil && HasChanged(seen, now) {
		err = ErrChanged
	}
	return err
}

// Test has another agent judge the work of a task that waits. says is written into its history,
// with the prompt. A person can always have a test. Those that begin by themselves have a
// limit of their own in the workspace, and also leave the server the room that it needs.
func (w *Work) Test(ctx context.Context, seen *store.Task, by store.Trigger, prompt, says string) error {
	return w.alone(func(h held) error {
		if by != store.TriggerUser {
			if err := h.roomForTest(); err != nil {
				return err
			}
		}
		if err := h.unchanged(ctx, seen); err != nil {
			return err
		}
		if seen.Status != store.TaskStatusWaiting {
			return &StatusError{seen.Status}
		}
		if err := h.beginTest(ctx, seen.ID); err != nil {
			return err
		}
		h.left(ctx, seen, store.TaskStatusInProgress, by)
		h.w.ws.Record(ctx, seen.ID, store.EventTypeSystem, map[string]string{"result": says, "test_prompt": prompt})
		h.w.server.agents.TestBackground(seen.ID, prompt)
		return nil
	})
}

// RunHook has the work of a waiting task checked again by what was a run of its hooks: a hook
// that ran when its agents were done, or a review.
func (w *Work) RunHook(ctx context.Context, id uuid.UUID, run string) error {
	return w.checkAgain(ctx, id, func(seen *store.Task) (start func(Agents), err error) {
		at := slices.IndexFunc(seen.Hooks, func(r store.HookRun) bool { return r.ID == run && (r.Moment == hooks.Done || r.Kind == hooks.Review) })
		if at < 0 {
			return nil, ErrNotRepeatable
		}
		if last := seen.Hooks[at]; last.Kind == hooks.Review {
			return func(a Agents) { a.ReviewBackground(id, last.Method) }, nil
		}
		return func(a Agents) { a.HooksBackground(id, seen.Hooks[at].Of) }, nil
	})
}

// Review has other agents review the work of a waiting task by a method.
func (w *Work) Review(ctx context.Context, id uuid.UUID, method hooks.Method) error {
	return w.checkAgain(ctx, id, func(*store.Task) (func(Agents), error) {
		return func(a Agents) { a.ReviewBackground(id, method) }, nil
	})
}

// checkAgain has the work of a waiting task checked, by what find returns for it. What follows is
// the same as after a turn, and how often the checks have failed counts from here.
func (w *Work) checkAgain(ctx context.Context, id uuid.UUID, find func(*store.Task) (start func(Agents), err error)) error {
	return w.alone(func(h held) error {
		seen, err := h.task(ctx, id)
		if err != nil {
			return err
		}
		if seen.Status != store.TaskStatusWaiting {
			return &StatusError{seen.Status}
		}
		start, err := find(seen)
		if err != nil {
			return err
		}
		if err := h.w.ws.Tasks.CheckAgain(ctx, id); err != nil {
			return err
		}
		h.left(ctx, seen, store.TaskStatusInProgress, store.TriggerUser)
		start(h.w.server.agents)
		return nil
	})
}

func (h held) beginTest(ctx context.Context, id uuid.UUID) error {
	if err := h.w.ws.Tasks.UpdateTaskTestRun(ctx, id, true, ""); err != nil {
		return err
	}
	err := h.w.ws.Tasks.UpdateTaskStatus(ctx, id, store.TaskStatusInProgress)
	if err == nil {
		return nil
	}
	// A task that waits and is marked as being tested would never be tested.
	if undoErr := h.w.ws.Tasks.UpdateTaskTestRun(ctx, id, false, ""); undoErr != nil {
		logger.Handler.ErrorContext(ctx, "take back the mark of a test that did not start", "task", id, "error", undoErr)
	}
	return err
}

// Sync has the work of a task that has stopped put on what is new on its base branches. No
// agent works for it as a rule, so it needs no room. ended is called when that is done, or
// when the agent goes on with what git could not do.
//
// A task that has not stopped is refused with its status before anything else: that it is at
// work can be because somebody else syncs it.
func (w *Work) Sync(ctx context.Context, seen *store.Task, by store.Trigger, ended func()) error {
	return w.alone(func(h held) error {
		now, err := h.task(ctx, seen.ID)
		switch {
		case err != nil:
			return err
		case now.Status != store.TaskStatusWaiting && now.Status != store.TaskStatusFailed:
			return &StatusError{now.Status}
		case HasChanged(seen, now):
			return ErrChanged
		}
		// The state machine knows no way from failed to in progress.
		if err := h.w.ws.Tasks.ForceUpdateTaskStatus(ctx, seen.ID, store.TaskStatusInProgress); err != nil {
			return err
		}
		h.moved(ctx, seen, store.TaskStatusInProgress, by) // its person has as much to decide as before
		h.w.server.agents.SyncWorktreesBackground(seen.ID, seen.Status, ended)
		return nil
	})
}

// Accept puts the work of a task that waits into the line, which lands it. says is written into
// its history before that, unless it is empty.
func (w *Work) Accept(ctx context.Context, seen *store.Task, a store.Acceptance, says string) error {
	return w.alone(func(h held) error {
		if err := h.unchanged(ctx, seen); err != nil {
			return err
		}
		if seen.Status != store.TaskStatusWaiting {
			return &StatusError{seen.Status}
		}
		h.says(ctx, seen.ID, says)
		return h.lands(seen, a.By, h.w.ws.Tasks.Accept(ctx, seen.ID, a))
	})
}

// HostHasDecided puts the work of a task back into the line after its pull request has ended,
// see [store.Store.HostHasDecided].
func (w *Work) HostHasDecided(ctx context.Context, id uuid.UUID, news string) error {
	return w.alone(func(h held) error {
		task, err := h.task(ctx, id)
		if err != nil {
			return err
		}
		return h.lands(task, store.TriggerSystem, h.w.ws.Tasks.HostHasDecided(ctx, id, news))
	})
}

// lands has the line begin with work that the store has put into it, unless it could not. The
// store has written that into the history.
func (h held) lands(before *store.Task, by store.Trigger, err error) error {
	if err != nil {
		return err
	}
	h.w.ws.Moved(before, store.TaskStatusCommitting, by)
	h.w.server.agents.Land(before.ID)
	return nil
}
