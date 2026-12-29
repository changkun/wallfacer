// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskNotOnGitHub = newFailure(http.StatusConflict, "task_not_on_github",
	"The task has no branch in a repository on GitHub, so it can have no pull request.")

// taskPullRequest answers for the branch of a task.
//
//ts:export TaskPullRequest
type taskPullRequest struct {
	// Repository is "owner/name", or empty when there can be no pull request:
	// the task has no branch, or none of its folders comes from GitHub.
	Repository string `json:"repository"`
	// Branch is the branch of the task in that repository.
	Branch string `json:"branch"`
	// Offered is whether the work can go into a pull request that it would not go into by
	// itself.
	Offered bool `json:"offered"`
	// PullRequest is the open pull request, if there is one.
	PullRequest *taskPull `json:"pull_request"`
}

// taskPull is an open pull request as a task shows it.
//
//ts:export TaskPull
type taskPull struct {
	Number int              `json:"number"`
	Title  string           `json:"title"`
	State  github.PullState `json:"state"`
	Author string           `json:"author"`
	Draft  bool             `json:"draft"`
	URL    string           `json:"html_url"`
}

func newTaskPull(p github.Pull) taskPull {
	return taskPull{Number: p.Number, Title: p.Title, State: p.State, Author: p.Author, Draft: p.Draft, URL: p.URL}
}

// foldersOnGitHub returns the folders of a task, by path, whose branch can have a pull request.
func (h *Handler) foldersOnGitHub(task *store.Task) []string {
	if task.BranchName == "" || h.github == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(task.WorktreePaths)), func(folder string) bool {
		_, ok := h.repoOnGitHub(folder)
		return !ok
	})
}

// repoOnGitHub returns the repository that a folder comes from.
func (h *Handler) repoOnGitHub(folder string) (github.Repo, bool) {
	return shipping.GitHub{Connection: h.github}.RepoOf(folder)
}

// TaskPRStatus answers GET …/tasks/{id}/pr with the open pull request of the task's branch in
// the first of its repositories that is on GitHub. That there is none, or can be none, is an
// answer like any other.
func (b *Board) TaskPRStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	ctx := r.Context()
	task, err := b.store.GetTask(ctx, id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	folders := b.foldersOnGitHub(task)
	if len(folders) == 0 {
		reply.JSON(w, http.StatusOK, taskPullRequest{})
		return
	}
	repo, _ := b.repoOnGitHub(folders[0])
	answer := taskPullRequest{Repository: repo.String(), Branch: cmp.Or(task.Pulls[folders[0]].Branch, task.BranchName)}
	pull, err := b.github.PullOf(ctx, repo, answer.Branch)
	switch {
	case err != nil:
		failGitHub(w, r, err)
		return
	case pull != nil:
		answer.PullRequest = new(newTaskPull(*pull))
	default:
		answer.Offered = task.Status == store.TaskStatusWaiting && !task.WaitsForHost() &&
			slices.ContainsFunc(folders, func(folder string) bool { return !b.lands(ctx, task, folder).ByPull() })
	}
	reply.JSON(w, http.StatusOK, answer)
}
