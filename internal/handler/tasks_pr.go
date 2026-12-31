// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskNotOnGitHub = failure.New(failure.Conflict, "task_not_on_github",
	"This task has no branch on GitHub, so it cannot have a pull request.")

// taskPullRequests answers for the branches of a task.
//
//ts:export TaskPullRequests
type taskPullRequests struct {
	// Repositories are those on GitHub that the task has changed. There are none when there
	// can be no pull request.
	Repositories []core.TaskPullRequest `json:"repositories"`
	// Offered is whether the work can go into a pull request that it would not go into by
	// itself.
	Offered bool `json:"offered"`
}

// TaskPRStatus answers GET …/tasks/{id}/pr with the open pull request of the task's branch in
// each repository on GitHub that it has changed. That there is none, or can be none, is an
// answer like any other.
func (b *Board) TaskPRStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	ctx := r.Context()
	task, err := b.Store.GetTask(ctx, id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	folders, err := b.ChangedOnGitHub(ctx, task)
	if err != nil {
		fail(w, r, core.FailTaskDiff, err)
		return
	}
	answer := taskPullRequests{Repositories: make([]core.TaskPullRequest, len(folders))}
	waits := task.Status == store.TaskStatusWaiting && !task.WaitsForHost()
	var unanswered []error
	for i, folder := range folders {
		of, err := b.PullOf(ctx, task, folder)
		if err != nil {
			unanswered = append(unanswered, err)
		}
		answer.Repositories[i] = of
		answer.Offered = answer.Offered || waits && of.PullRequest == nil && !of.Unknown && !b.LandingOf(ctx, task, folder).ByPull()
	}
	if len(folders) > 0 && len(unanswered) == len(folders) {
		failGitHub(w, r, unanswered[0])
		return
	}
	for _, err := range unanswered {
		logger.Handler.Warn("look up a pull request", "task", id, "error", err)
	}
	reply.JSON(w, http.StatusOK, answer)
}
