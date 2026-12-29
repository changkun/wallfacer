// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskNotOnGitHub = newFailure(http.StatusConflict, "task_not_on_github",
		"The task has no branch in a repository on GitHub, so it can have no pull request.")
	failTaskBranchNotPushed = newFailure(http.StatusConflict, "task_branch_not_pushed",
		"The branch of the task is not on GitHub. Push it first, then open the pull request.")
)

// taskPullRequest answers for the branch of a task.
//
//ts:export TaskPullRequest
type taskPullRequest struct {
	// Repository is "owner/name", or empty when there can be no pull request:
	// the task has no branch, or none of its folders comes from GitHub.
	Repository string `json:"repository"`
	// Branch is the branch of the task in that repository.
	Branch string `json:"branch"`
	// BranchOnGitHub is whether GitHub has the branch. Without it no pull
	// request can be opened.
	BranchOnGitHub bool `json:"branch_on_github"`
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

// githubBranch is the branch of a task in its repository on GitHub.
type githubBranch struct {
	folder string
	repo   github.Repo
	name   string
	onto   string // the branch that it is merged into
}

// branchOnGitHub returns the branch of a task in the first of its repositories, by
// path, that is on GitHub. It is false when there can be no pull request.
func (h *Handler) branchOnGitHub(task *store.Task) (githubBranch, bool) {
	if task.BranchName == "" || h.github == nil {
		return githubBranch{}, false
	}
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		repo, ok := h.repoOnGitHub(folder)
		if !ok {
			continue
		}
		onto, _ := runner.Target(task, folder)
		if onto == "" {
			onto = "main"
		}
		return githubBranch{folder: folder, repo: repo, name: cmp.Or(task.Pulls[folder].Branch, task.BranchName), onto: onto}, true
	}
	return githubBranch{}, false
}

// repoOnGitHub returns the repository that a folder comes from.
func (h *Handler) repoOnGitHub(folder string) (github.Repo, bool) {
	return shipping.GitHub{Connection: h.github}.RepoOf(folder)
}

// taskForPR returns the task and its branch on GitHub. It answers the request
// when it returns false.
func (b *Board) taskForPR(w http.ResponseWriter, r *http.Request, id uuid.UUID) (*store.Task, githubBranch, bool) {
	s := b.store
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return nil, githubBranch{}, false
	}
	if b.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return nil, githubBranch{}, false
	}
	branch, ok := b.branchOnGitHub(task)
	if !ok {
		fail(w, r, failTaskNotOnGitHub, nil)
		return nil, githubBranch{}, false
	}
	return task, branch, true
}

// TaskPRStatus answers GET …/tasks/{id}/pr with the open pull request of the
// task's branch. That there is none, or can be none, is an answer like any other.
func (b *Board) TaskPRStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	branch, ok := b.branchOnGitHub(task)
	if !ok {
		reply.JSON(w, http.StatusOK, taskPullRequest{})
		return
	}
	answer := taskPullRequest{Repository: branch.repo.String(), Branch: branch.name, BranchOnGitHub: true}
	pull, err := b.github.PullOf(r.Context(), branch.repo, branch.name)
	switch {
	case err != nil:
		failGitHub(w, r, err)
		return
	case pull != nil:
		answer.PullRequest = new(newTaskPull(*pull))
	default:
		if answer.BranchOnGitHub, err = b.github.HasBranch(r.Context(), branch.repo, branch.name); err != nil {
			failGitHub(w, r, err)
			return
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}

// CreateTaskPR creates (or returns the existing) PR for the task's branch.
// Title/body default from the task; a request body may override them.
func (b *Board) CreateTaskPR(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, branch, ok := b.taskForPR(w, r, id)
	if !ok {
		return
	}
	body, ok := decodeOptionalBody[struct {
		Title string `json:"title,omitzero"`
		Body  string `json:"body,omitzero"`
		Draft bool   `json:"draft"`
	}](w, r)
	if !ok {
		return
	}
	title, text := shipping.PullText(task, "", shipping.Closing(task, branch.repo, branch.folder, branch.onto), "")
	if own := strings.TrimSpace(body.Title); own != "" {
		title = own
	}
	if strings.TrimSpace(body.Body) != "" {
		text = body.Body
	}
	pull, err := b.github.Propose(r.Context(), branch.repo, github.Proposal{
		Title: title, Text: text, Branch: branch.name, Onto: branch.onto, Draft: body.Draft,
	})
	if errors.Is(err, github.ErrRefused) {
		// GitHub does not say which of the possible reasons it is.
		if pushed, lookupErr := b.github.HasBranch(r.Context(), branch.repo, branch.name); lookupErr == nil && !pushed {
			failWith(w, r, failTaskBranchNotPushed, err, map[string]any{"branch": branch.name})
			return
		}
	}
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	if err := b.store.SetPull(r.Context(), id, branch.folder, store.PullRef{ID: pull.ID, Number: pull.Number, URL: pull.URL}); err != nil {
		// The pull request is open. The shipping page finds it by its branch.
		logger.Handler.WarnContext(r.Context(), "the pull request of a task is not stored", "task", id, "error", err)
	}
	reply.JSON(w, http.StatusOK, newTaskPull(pull))
}
