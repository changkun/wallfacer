// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// taskPulls holds the open pull requests of the tasks, by task id. Tasks without
// one are left out.
//
//ts:export TaskPulls
type taskPulls struct {
	Pulls map[uuid.UUID]taskPull `json:"pulls"`
}

// ListTaskPulls answers GET /api/tasks/pulls for the live tasks that have a
// branch. A repository that the connected account cannot see has no pull
// requests to show.
func (b *Board) ListTaskPulls(w http.ResponseWriter, r *http.Request) {
	s := b.store
	answer := taskPulls{Pulls: map[uuid.UUID]taskPull{}}
	if b.github == nil {
		httpjson.Write(w, http.StatusOK, answer)
		return
	}
	for repo, tasks := range b.tasksByBranch(s.TasksForPrincipal(r.Context(), principalFromRequest(r), false)) {
		found, err := b.github.PullsOf(r.Context(), repo, slices.Collect(maps.Keys(tasks)))
		if errors.Is(err, github.ErrNotConnected) || errors.Is(err, github.ErrNoApp) {
			break
		}
		if errors.Is(err, github.ErrForbidden) || errors.Is(err, github.ErrNotFound) {
			logger.Handler.Info("no access to the pull requests of a repository", "repo", repo, "error", err)
			continue
		}
		if err != nil {
			failGitHub(w, r, err)
			return
		}
		for branch, pull := range found {
			for _, id := range tasks[branch] {
				answer.Pulls[id] = newTaskPull(pull)
			}
		}
	}
	httpjson.Write(w, http.StatusOK, answer)
}

// tasksByBranch groups the ids of the tasks by the GitHub repository and the
// branch in it. A task on several repositories counts for the first by path, as
// in branchOnGitHub.
func (h *Handler) tasksByBranch(tasks []store.Task) map[github.Repo]map[string][]uuid.UUID {
	known := map[string]*github.Repo{} // by folder; nil for one that is not on GitHub
	lookUp := func(folder string) *github.Repo {
		repo, seen := known[folder]
		if !seen {
			if found, ok := h.repoOnGitHub(folder); ok {
				repo = &found
			}
			known[folder] = repo
		}
		return repo
	}
	branches := map[github.Repo]map[string][]uuid.UUID{}
	for _, task := range tasks {
		if task.BranchName == "" {
			continue
		}
		for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
			repo := lookUp(folder)
			if repo == nil {
				continue
			}
			if branches[*repo] == nil {
				branches[*repo] = map[string][]uuid.UUID{}
			}
			branches[*repo][task.BranchName] = append(branches[*repo][task.BranchName], task.ID)
			break
		}
	}
	return branches
}
