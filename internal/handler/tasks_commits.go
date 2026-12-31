// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
)

var failTaskCommits = failure.New(failure.Fault, "task_commits_unreadable",
	"The commits of the task could not be loaded. See the server log.")

// TaskCommits serves the selected workspace's task history, including live
// commits that have not reached an execution checkpoint yet.
func (b *Board) TaskCommits(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.Store
	if _, err := s.GetTask(r.Context(), id); err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	commits, err := runner.TaskCommits(r.Context(), s, id)
	if err != nil {
		fail(w, r, failTaskCommits, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply.JSON(w, http.StatusOK, commits)
}
