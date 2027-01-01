// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// What a task has to be for this.
var (
	FailTaskNotWaiting = failure.New(failure.Conflict, "task_not_waiting",
		"This is only possible while the task is waiting.")
	FailTaskNotStopped = failure.New(failure.Conflict, "task_not_stopped",
		"This is only possible while the task is waiting or has failed.")
)

// applyCancel cancels a task and what belongs to it: the live tasks of a routine or
// the routine whose last live task this was.
func (b *Board) applyCancel(ctx context.Context, s *store.Store, id uuid.UUID) error {
	before, err := b.Work.Cancel(ctx, id)
	if err != nil {
		return err
	}
	task := *before

	// If this is a routine card, cascade Cancel to any still-live spawned
	// instances so orphaned backlog/in_progress/waiting children don't
	// keep running or clutter the board. Terminal children (done/failed/
	// cancelled) are left alone so the user can still review results.
	if task.IsRoutine() {
		b.cascadeCancelRoutineChildren(ctx, task.ID)
		// Cancelling a routine card means "stop this routine for good". Clear
		// RoutineEnabled and drop its engine timer so the enabled flag stays
		// consistent with the cancelled status. Otherwise the card lingers in
		// the routines list still flagged enabled, and would silently resume
		// spawning instances if its status were ever moved back to an active
		// lane (Done/Failed routines intentionally keep their flag so a move
		// back to Backlog re-arms them; an explicit Cancel does not).
		if err := s.UpdateRoutineEnabled(ctx, task.ID, false); err != nil {
			logger.Core.Warn("cancel routine: clear enabled", "routine", task.ID, "error", err)
		}
		b.unregisterRoutine(task.ID)
	}

	// If this is the last live instance spawned by a routine, disable the
	// routine so it stops spawning new instances. Users expect "I cancelled
	// the thing, now make it go away" — leaving the parent routine armed
	// keeps creating new instances on the next tick and is confusing.
	b.cascadeDisableRoutineIfLastLiveInstance(ctx, task)
	return nil
}

// cascadeDisableRoutineIfLastLiveInstance disables the parent routine card
// when the just-cancelled instance was its last live child. "Live" here
// means backlog, in_progress, or waiting — terminal siblings (done, failed,
// cancelled) do not count because they can't produce more work. If the
// routine is already disabled or itself in a stopped status, this is a
// no-op. The engine timer is explicitly unregistered in addition to
// flipping RoutineEnabled so the next scheduled fire is cancelled
// synchronously rather than waiting for the 250ms reconcile settle.
func (b *Board) cascadeDisableRoutineIfLastLiveInstance(ctx context.Context, canceled store.Task) {
	routineID := canceled.Routine()
	if routineID == uuid.Nil {
		return
	}
	s := b.Store
	routine, err := s.GetTask(ctx, routineID)
	if err != nil || routine == nil || !routine.IsRoutine() {
		return
	}
	if !routine.RoutineEnabled || IsRoutineStoppedStatus(routine.Status) {
		return
	}
	wantTag := store.RunTag(routineID)
	tasks := s.ListTasks(ctx, false)
	for _, t := range tasks {
		if t.ID == canceled.ID || t.ID == routineID {
			continue
		}
		if !slices.Contains(t.Tags, wantTag) {
			continue
		}
		switch t.Status {
		case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting:
			return // a live sibling exists — keep the routine armed
		}
	}
	if err := s.UpdateRoutineEnabled(ctx, routineID, false); err != nil {
		logger.Core.Warn("cascade disable routine: update", "routine", routineID, "error", err)
		return
	}
	b.unregisterRoutine(routineID)
	b.InsertEventOrLog(ctx, s, routineID, store.EventTypeSystem, map[string]any{
		"kind":     "routine:auto_disabled",
		"reason":   "last_live_instance_cancelled",
		"instance": canceled.ID.String(),
	})
	logger.Core.Info("routine auto-disabled after last live instance cancelled",
		"routine", routineID, "instance", canceled.ID)
}

// cascadeCancelRoutineChildren cancels any non-terminal instance tasks spawned
// by the given routine card (tagged `spawned-by:<routineID>`). Terminal
// children — done, failed, cancelled — are left alone so their results remain
// inspectable. Errors are logged but not returned; cascade is best-effort.
func (b *Board) cascadeCancelRoutineChildren(ctx context.Context, routineID uuid.UUID) {
	s := b.Store
	tasks := s.ListTasks(ctx, false)
	wantTag := store.RunTag(routineID)
	for _, t := range tasks {
		if t.ID == routineID {
			continue
		}
		if !slices.Contains(t.Tags, wantTag) {
			continue
		}
		switch t.Status {
		case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting:
			if _, err := b.Work.Cancel(ctx, t.ID); err != nil {
				logger.Core.Warn("cascade cancel: cancel child", "routine", routineID, "child", t.ID, "error", err)
			}
		}
	}
}

// applyArchive flips a task's archived flag and runs the matching thread
// cascade. Archiving (archived=true) also stops any leaked worker, halts
// routine children, and disarms the routine card. The caller verifies the
// task exists and (for archived=true) is in a done/cancelled status.
// Invoked from the PATCH archived path (UpdateTask).
func (b *Board) applyArchive(ctx context.Context, s *store.Store, task store.Task, archived bool) error {
	if err := s.SetTaskArchived(ctx, task.ID, archived); err != nil {
		return err
	}
	to := "unarchived"
	if archived {
		to = "archived"
	}
	b.InsertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange, map[string]string{
		"to":      to,
		"trigger": string(store.TriggerUser),
	})
	if archived {
		// Archiving a routine card should also stop any still-live spawned
		// instances that were enqueued before the unregister, and clear the
		// enabled flag so the put-away routine can never resume firing.
		if task.IsRoutine() {
			b.cascadeCancelRoutineChildren(ctx, task.ID)
			if err := s.UpdateRoutineEnabled(ctx, task.ID, false); err != nil {
				logger.Core.Warn("archive routine: clear enabled", "routine", task.ID, "error", err)
			}
			b.unregisterRoutine(task.ID)
		}
		b.cascadeArchiveThreadsForTask(task.ID.String())
	} else {
		b.cascadeUnarchiveThreadsForTask(task.ID.String())
	}
	return nil
}

// UpdateWorktrees brings what is new on the base branches into the worktrees of a task that has stopped.
func (b *Board) UpdateWorktrees(ctx context.Context, t *store.Task, by store.Trigger) error {
	return b.Work.Sync(ctx, t, by, func() { b.forgetChanges(t) })
}

// WaitsInGit reports whether git stopped in the middle in a working copy of a task, such as in a
// rebase. Bringing the copy up to date would abort it. What git says of a task that has changed since
// it was read is of no use, not even that it failed.
func (b *Board) WaitsInGit(ctx context.Context, read *store.Task) (bool, error) {
	unfinished, err := b.place.Work(read).Unfinished(ctx)
	if (unfinished || err != nil) && b.hasChanged(ctx, read) {
		return false, nil
	}
	return unfinished, err
}

// hasChanged reports whether a task is not as it was read.
func (b *Board) hasChanged(ctx context.Context, read *store.Task) bool {
	now, err := b.Store.GetTask(ctx, read.ID)
	return err != nil || work.HasChanged(read, now)
}
