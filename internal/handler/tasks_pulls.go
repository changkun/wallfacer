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

var (
	failGitHubPulls = newFailure(http.StatusBadGateway, "github_unavailable",
		"GitHub did not list the pull requests. Try again in a few minutes.")
	failGitHubConnection = newFailure(http.StatusUnauthorized, "github_connection_ended",
		"GitHub no longer accepts the connection to your account. Connect GitHub again in the settings.")
)

// taskPull is the open pull request of a task's branch.
//
//ts:export TaskPull
type taskPull struct {
	Number int    `json:"number"`
	State  string `json:"state"` // as GitHub names it
	URL    string `json:"url"`
	Draft  bool   `json:"draft"`
}

// taskPulls holds the open pull requests of the tasks, by task id. Tasks without
// one are left out.
//
//ts:export TaskPulls
type taskPulls struct {
	Pulls map[uuid.UUID]taskPull `json:"pulls"`
}

// githubRepoID is a repository on github.com.
type githubRepoID struct{ owner, name string }

// ListTaskPulls answers GET /api/tasks/pulls for the live tasks that have a
// branch. A repository that the connected account cannot see has no pull
// requests to show.
func (h *Handler) ListTaskPulls(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	answer := taskPulls{Pulls: map[uuid.UUID]taskPull{}}
	branches := tasksByBranch(s.TasksForPrincipal(r.Context(), principalFromRequest(r), false))
	if h.github == nil || len(branches) == 0 {
		httpjson.Write(w, http.StatusOK, answer)
		return
	}
	token, err := h.github.Get(r.Context(), h.githubPrincipal(r.Context()))
	if errors.Is(err, github.ErrNotConnected) {
		httpjson.Write(w, http.StatusOK, answer)
		return
	}
	if err != nil {
		fail(w, r, failGitHubPulls, err)
		return
	}
	for repo, tasks := range branches {
		found, err := github.PullsForBranches(r.Context(), h.github.APIClient(), token, repo.owner, repo.name, slices.Collect(maps.Keys(tasks)))
		if errors.Is(err, github.ErrForbidden) || errors.Is(err, github.ErrNotFound) {
			logger.Handler.Info("no access to the pull requests of a repository", "repo", repo.owner+"/"+repo.name, "error", err)
			continue
		}
		if errors.Is(err, github.ErrUnauthorized) {
			fail(w, r, failGitHubConnection, err)
			return
		}
		if err != nil {
			fail(w, r, failGitHubPulls, err)
			return
		}
		for branch, pull := range found {
			for _, id := range tasks[branch] {
				answer.Pulls[id] = taskPull{Number: pull.Number, State: pull.State, URL: pull.HTMLURL, Draft: pull.Draft}
			}
		}
	}
	httpjson.Write(w, http.StatusOK, answer)
}

// tasksByBranch groups the ids of the tasks by the GitHub repository and the
// branch in it. A task on several repositories counts for the first by path, as
// in taskRepoRef.
func tasksByBranch(tasks []store.Task) map[githubRepoID]map[string][]uuid.UUID {
	known := map[string]*githubRepoID{} // by folder; nil for one that is not on GitHub
	lookUp := func(folder string) *githubRepoID {
		repo, seen := known[folder]
		if !seen {
			if owner, name, ok := githubRepo(folder); ok {
				repo = &githubRepoID{owner, name}
			}
			known[folder] = repo
		}
		return repo
	}
	branches := map[githubRepoID]map[string][]uuid.UUID{}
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
