// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskNotOnGitHub = newFailure(http.StatusConflict, "task_not_on_github",
	"The task has no branch in a repository on GitHub, so it can have no pull request.")

// taskPullRequests answers for the branches of a task.
//
//ts:export TaskPullRequests
type taskPullRequests struct {
	// Repositories are those on GitHub that the task has changed. There are none when there
	// can be no pull request.
	Repositories []taskPullRequest `json:"repositories"`
	// Offered is whether the work can go into a pull request that it would not go into by
	// itself.
	Offered bool `json:"offered"`
}

// taskPullRequest answers for the branch of a task in one repository.
//
//ts:export TaskPullRequest
type taskPullRequest struct {
	Repository string `json:"repository"` // "owner/name"
	Branch     string `json:"branch"`
	// PullRequest is the open pull request, if there is one.
	PullRequest *taskPull `json:"pull_request"`
	// Unknown is whether GitHub did not answer for this repository, while it did for another.
	Unknown bool `json:"unknown"`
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
// each repository on GitHub that it has changed. That there is none, or can be none, is an
// answer like any other.
func (b *Board) TaskPRStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	ctx := r.Context()
	task, err := b.store.GetTask(ctx, id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	folders, err := b.changedOnGitHub(ctx, task)
	if err != nil {
		fail(w, r, failTaskDiff, err)
		return
	}
	answer := taskPullRequests{Repositories: make([]taskPullRequest, len(folders))}
	waits := task.Status == store.TaskStatusWaiting && !task.WaitsForHost()
	var unanswered []error
	for i, folder := range folders {
		of, err := b.pullOf(ctx, task, folder)
		if err != nil {
			unanswered = append(unanswered, err)
		}
		answer.Repositories[i] = of
		answer.Offered = answer.Offered || waits && of.PullRequest == nil && !of.Unknown && !b.lands(ctx, task, folder).ByPull()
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

// changedOnGitHub returns those of foldersOnGitHub that the task has changed, or has a pull
// request in.
func (b *Board) changedOnGitHub(ctx context.Context, task *store.Task) ([]string, error) {
	folders := b.foldersOnGitHub(task)
	if len(folders) == 0 {
		return nil, nil
	}
	task, patches, err := readPatches(ctx, b.store, task)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(folders, func(folder string) bool {
		_, pull := task.Pulls[folder]
		return !pull && !slices.ContainsFunc(patches, func(p taskPatch) bool { return p.workspace == folder })
	}), nil
}

// pullOf asks GitHub for the open pull request of a task's branch in one of its folders.
func (b *Board) pullOf(ctx context.Context, task *store.Task, folder string) (taskPullRequest, error) {
	repo, _ := b.repoOnGitHub(folder)
	of := taskPullRequest{Repository: repo.String(), Branch: cmp.Or(task.Pulls[folder].Branch, task.BranchName)}
	pull, err := b.github.PullOf(ctx, repo, of.Branch)
	of.Unknown = err != nil
	if pull != nil {
		of.PullRequest = new(newTaskPull(*pull))
	}
	return of, err
}
