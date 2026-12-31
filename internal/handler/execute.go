// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// What a task has to be for this.
var (
	failTaskWithoutSession = failure.New(failure.Conflict, "task_without_session",
		"This task has no agent session to resume. Send a message or retry the task.")
	failTaskWithoutWorktrees = failure.New(failure.Conflict, "task_without_worktrees",
		"This task has no working copy yet.")
)

// ResumeTask has the agent of a task that stopped go on in the conversation that
// it had.
func (b *Board) ResumeTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.Store.GetTask(r.Context(), id)
	switch {
	case err != nil:
		fail(w, r, core.FailTaskNotFound, nil)
	case !hasStopped(task):
		fail(w, r, core.FailTaskNotStopped, nil)
	case optional.Value(task.SessionID) == "":
		fail(w, r, failTaskWithoutSession, nil)
	default:
		goesOn, refused := b.TellTask(r.Context(), id, work.Word{
			Text: "Continue where you stopped.",
			When: func(t *store.Task) bool { return hasStopped(t) && optional.Value(t.SessionID) != "" },
		})
		answerTold(w, r, goesOn, refused)
	}
}

// hasStopped reports whether a task stands still and its work is not over.
func hasStopped(t *store.Task) bool {
	return t.Status == store.TaskStatusFailed || t.Status == store.TaskStatusWaiting
}

var failTaskGitUnfinished = failure.New(failure.Conflict, "task_git_operation_in_progress",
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
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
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
		answerSync(w, r, b.Work.Accept(r.Context(), task, store.Acceptance{By: store.TriggerUser}))
		return
	}
	unfinished, err := unfinishedInWorktrees(r.Context(), task)
	// What git says of a task that has changed since is of no use, not even that it failed.
	if err != nil && !b.HasChanged(r.Context(), task) {
		fail(w, r, failure.Internal, err)
		return
	}
	if unfinished && !b.HasChanged(r.Context(), task) {
		fail(w, r, failTaskGitUnfinished, nil)
		return
	}
	answerSync(w, r, b.UpdateWorktrees(r.Context(), task, store.TriggerUser))
}

// answerSync tells the person whether their task is synced now.
func answerSync(w http.ResponseWriter, r *http.Request, err error) {
	if at, ok := errors.AsType[*work.StatusError](err); ok && at.Status == store.TaskStatusInProgress {
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "already_syncing"})
		return
	}
	if refused := core.WorkRefusal(err, core.FailTaskNotStopped); refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "syncing"})
}
