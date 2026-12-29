// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// missingTaskWorktrees returns the repo paths whose worktree directories are
// absent, empty, or not valid git repositories.
func missingTaskWorktrees(task *store.Task) []string {
	if task == nil {
		return nil
	}

	var missing []string
	for repo, worktree := range task.WorktreePaths {
		if worktreeMissing(worktree) {
			missing = append(missing, repo)
		}
	}
	return missing
}

func worktreeMissing(path string) bool {
	if path == "" {
		return true // git would look at the folder the server runs in
	}
	at := workcopy.At(path) // the files can be away, and are written when they are needed
	_, err := os.Stat(at)
	return err != nil || !gitfolder.IsIn(at)
}

var (
	failTaskNotWaiting = newFailure(http.StatusConflict, "task_not_waiting",
		"This is only possible while the task is waiting.")
	failTaskNotStopped = newFailure(http.StatusConflict, "task_not_stopped",
		"This is only possible while the task is waiting or has failed.")
	failTaskWithoutSession = newFailure(http.StatusConflict, "task_without_session",
		"This task has no agent session to resume. Send a message or retry the task.")
	failTaskWithoutWorktrees = newFailure(http.StatusConflict, "task_without_worktrees",
		"This task has no working copy yet.")
)

// applyCancel cancels a task and what belongs to it: the live tasks of a routine or
// the routine whose last live task this was.
func (b *Board) applyCancel(ctx context.Context, s *store.Store, id uuid.UUID) error {
	before, err := b.work.Cancel(ctx, id)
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
			logger.Handler.Warn("cancel routine: clear enabled", "routine", task.ID, "error", err)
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

// spawnedByRoutineID extracts the parent routine id from a task's tags,
// returning uuid.Nil if the task is not a routine-spawned instance.
func spawnedByRoutineID(t store.Task) uuid.UUID {
	const prefix = "spawned-by:"
	for _, tag := range t.Tags {
		if after, ok := strings.CutPrefix(tag, prefix); ok {
			if id, err := uuid.Parse(after); err == nil {
				return id
			}
		}
	}
	return uuid.Nil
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
	routineID := spawnedByRoutineID(canceled)
	if routineID == uuid.Nil {
		return
	}
	s := b.store
	routine, err := s.GetTask(ctx, routineID)
	if err != nil || routine == nil || !routine.IsRoutine() {
		return
	}
	if !routine.RoutineEnabled || isRoutineStoppedStatus(routine.Status) {
		return
	}
	wantTag := "spawned-by:" + routineID.String()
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
		logger.Handler.Warn("cascade disable routine: update", "routine", routineID, "error", err)
		return
	}
	b.unregisterRoutine(routineID)
	b.insertEventOrLog(ctx, s, routineID, store.EventTypeSystem, map[string]any{
		"kind":     "routine:auto_disabled",
		"reason":   "last_live_instance_cancelled",
		"instance": canceled.ID.String(),
	})
	logger.Handler.Info("routine auto-disabled after last live instance cancelled",
		"routine", routineID, "instance", canceled.ID)
}

// cascadeCancelRoutineChildren cancels any non-terminal instance tasks spawned
// by the given routine card (tagged `spawned-by:<routineID>`). Terminal
// children — done, failed, cancelled — are left alone so their results remain
// inspectable. Errors are logged but not returned; cascade is best-effort.
func (b *Board) cascadeCancelRoutineChildren(ctx context.Context, routineID uuid.UUID) {
	s := b.store
	tasks := s.ListTasks(ctx, false)
	wantTag := "spawned-by:" + routineID.String()
	for _, t := range tasks {
		if t.ID == routineID {
			continue
		}
		if !slices.Contains(t.Tags, wantTag) {
			continue
		}
		switch t.Status {
		case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting:
			if _, err := b.work.Cancel(ctx, t.ID); err != nil {
				logger.Handler.Warn("cascade cancel: cancel child", "routine", routineID, "child", t.ID, "error", err)
			}
		}
	}
}

// ResumeTask has the agent of a task that stopped go on in the conversation that
// it had.
func (b *Board) ResumeTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.store.GetTask(r.Context(), id)
	switch {
	case err != nil:
		fail(w, r, failTaskNotFound, nil)
	case !hasStopped(task):
		fail(w, r, failTaskNotStopped, nil)
	case value(task.SessionID) == "":
		fail(w, r, failTaskWithoutSession, nil)
	default:
		b.say(w, r, id, work.Word{
			From: store.Sender{Kind: store.FromPerson}, Text: "Continue where you stopped.",
			When: func(t *store.Task) bool { return hasStopped(t) && value(t.SessionID) != "" },
		})
	}
}

// hasStopped reports whether a task stands still and its work is not over.
func hasStopped(t *store.Task) bool {
	return t.Status == store.TaskStatusFailed || t.Status == store.TaskStatusWaiting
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
	b.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange, map[string]string{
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
				logger.Handler.Warn("archive routine: clear enabled", "routine", task.ID, "error", err)
			}
			b.unregisterRoutine(task.ID)
		}
		b.cascadeArchiveThreadsForTask(task.ID.String())
	} else {
		b.cascadeUnarchiveThreadsForTask(task.ID.String())
	}
	return nil
}

var failTaskGitUnfinished = newFailure(http.StatusConflict, "task_git_operation_in_progress",
	"A rebase, merge, cherry-pick or revert is unfinished in the working copy of this task. Finish or abort it first.")

// unfinishedInWorktrees reports whether a git operation waits in one of the
// task's worktrees to be continued. A sync would abort it.
func unfinishedInWorktrees(ctx context.Context, task *store.Task) (bool, error) {
	for _, worktree := range task.WorktreePaths {
		if !gitfolder.IsIn(worktree) {
			continue
		}
		if unfinished, err := gitbranch.Unfinished(ctx, worktree); err != nil || unfinished != "" {
			return true, err
		}
	}
	return false, nil
}

// SyncTask rebases the worktrees of a task onto its base branches.
func (b *Board) SyncTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	switch {
	case !hasStopped(task):
		answerSync(w, r, &work.StatusError{Status: task.Status})
		return
	case len(task.WorktreePaths) == 0:
		fail(w, r, failTaskWithoutWorktrees, nil)
		return
	case task.WaitsForHost():
		// The landing brings what is new on the target into the pull request.
		answerSync(w, r, b.work.Accept(r.Context(), task, store.Acceptance{By: store.TriggerUser}))
		return
	}
	unfinished, err := unfinishedInWorktrees(r.Context(), task)
	// What git says of a task that has changed since is of no use, not even that it failed.
	if err != nil && !b.hasChanged(r.Context(), task) {
		fail(w, r, failInternal, err)
		return
	}
	if unfinished && !b.hasChanged(r.Context(), task) {
		fail(w, r, failTaskGitUnfinished, nil)
		return
	}
	answerSync(w, r, b.sync(r.Context(), task, store.TriggerUser))
}

// answerSync tells the person whether their task is synced now.
func answerSync(w http.ResponseWriter, r *http.Request, err error) {
	if at, ok := errors.AsType[*work.StatusError](err); ok && at.Status == store.TaskStatusInProgress {
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "already_syncing"})
		return
	}
	if refused := workRefusal(err, failTaskNotStopped); refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "syncing"})
}

// sync brings what is new on the base branches into the worktrees of a task that has stopped.
func (b *Board) sync(ctx context.Context, t *store.Task, by store.Trigger) error {
	return b.work.Sync(ctx, t, by, func() { b.forgetChanges(t) })
}

// hasChanged reports whether a task is not as it was read.
func (b *Board) hasChanged(ctx context.Context, read *store.Task) bool {
	now, err := b.store.GetTask(ctx, read.ID)
	return err != nil || work.HasChanged(read, now)
}
