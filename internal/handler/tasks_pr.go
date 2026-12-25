// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskNotOnGitHub = newFailure(http.StatusConflict, "task_not_on_github",
		"The task has no branch in a repository on GitHub, so it can have no pull request.")
	failTaskBranchNotPushed = newFailure(http.StatusConflict, "task_branch_not_pushed",
		"The branch of the task is not on GitHub. Push it first, then open the pull request.")
	failTaskWithoutPull = newFailure(http.StatusConflict, "task_no_pull_request",
		"The branch of the task has no open pull request. Open one first.")
	failPullCommentEmpty = newFailure(http.StatusBadRequest, "github_comment_empty",
		"The comment is empty. Write something first.")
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
	PullRequest *github.PullRequest `json:"pull_request"`
}

// taskRepoRef resolves the GitHub owner/name, base, and head branch for a task
// from its primary git worktree. ok is false when the task has no branch or no
// GitHub (github.com) origin.
func taskRepoRef(task *store.Task) (owner, name, base, head string, ok bool) {
	head = task.BranchName
	if head == "" {
		return "", "", "", "", false
	}
	// Iterate worktree paths in a stable order so a multi-repo task resolves to
	// the same GitHub repo on every call; ranging a map directly would pick a
	// nondeterministic origin. Mirrors primaryWorktree in tasks_autoimplement.go.
	for _, repoPath := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		if owner, name, ok = githubRepo(repoPath); !ok {
			continue
		}
		if b, err := gitutil.DefaultBranch(repoPath); err == nil && b != "" {
			base = b
		} else {
			base = "main"
		}
		return owner, name, base, head, true
	}
	return "", "", "", "", false
}

// githubRepo returns the repository on github.com that a folder comes from.
func githubRepo(repoPath string) (owner, name string, ok bool) {
	if !gitutil.IsGitRepo(repoPath) {
		return "", "", false
	}
	parts := strings.SplitN(coordinator.RepoKey(repoPath), "/", 3) // host/owner/name
	if len(parts) != 3 || parts[0] != "github.com" {
		return "", "", false
	}
	return parts[1], parts[2], true
}

// taskForPR returns the task and where its pull request belongs. It answers the
// request when it returns false.
func (h *Handler) taskForPR(w http.ResponseWriter, r *http.Request, id uuid.UUID) (task *store.Task, owner, name, base, head string, ok bool) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return nil, "", "", "", "", false
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return nil, "", "", "", "", false
	}
	owner, name, base, head, ok = taskRepoRef(task)
	if !ok {
		fail(w, r, failTaskNotOnGitHub, nil)
		return nil, "", "", "", "", false
	}
	return task, owner, name, base, head, true
}

// TaskPRStatus answers GET /api/tasks/{id}/pr with the open pull request of the
// task's branch. That there is none, or can be none, is an answer like any other.
func (h *Handler) TaskPRStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	owner, name, _, head, ok := taskRepoRef(task)
	if !ok || h.github == nil {
		httpjson.Write(w, http.StatusOK, taskPullRequest{})
		return
	}
	token, ok := h.githubToken(w, r)
	if !ok {
		return
	}
	pull, err := github.PullForBranch(r.Context(), h.github.APIClient(), token, owner, name, head)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	pushed := pull != nil
	if !pushed {
		if pushed, err = github.HasBranch(r.Context(), h.github.APIClient(), token, owner, name, head); err != nil {
			failGitHub(w, r, err)
			return
		}
	}
	httpjson.Write(w, http.StatusOK, taskPullRequest{
		Repository: owner + "/" + name, Branch: head, BranchOnGitHub: pushed, PullRequest: pull,
	})
}

// CreateTaskPR creates (or returns the existing) PR for the task's branch.
// Title/body default from the task; a request body may override them.
func (h *Handler) CreateTaskPR(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, owner, name, base, head, ok := h.taskForPR(w, r, id)
	if !ok {
		return
	}
	body, ok := decodeOptionalBody[struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		Draft bool   `json:"draft"`
	}](w, r)
	if !ok {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		title = prTitleForTask(task)
	}
	prBody := body.Body
	if strings.TrimSpace(prBody) == "" {
		prBody = task.CommitMessage
	}
	tok, ok := h.githubToken(w, r)
	if !ok {
		return
	}
	pr, err := github.CreatePull(r.Context(), h.github.APIClient(), tok, owner, name, github.CreatePullParams{
		Title: title, Body: prBody, Head: head, Base: base, Draft: body.Draft,
	})
	if errors.Is(err, github.ErrRefused) {
		// GitHub does not say which of the possible reasons it is.
		if pushed, lookupErr := github.HasBranch(r.Context(), h.github.APIClient(), tok, owner, name, head); lookupErr == nil && !pushed {
			failWith(w, r, failTaskBranchNotPushed, err, map[string]any{"branch": head})
			return
		}
	}
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, pr)
}

// TaskPRComment posts a comment to the task's PR.
func (h *Handler) TaskPRComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	_, owner, name, _, head, ok := h.taskForPR(w, r, id)
	if !ok {
		return
	}
	body, ok := decodeBody[struct {
		Body string `json:"body"`
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(body.Body) == "" {
		fail(w, r, failPullCommentEmpty, nil)
		return
	}
	tok, ok := h.githubToken(w, r)
	if !ok {
		return
	}
	pr, err := github.PullForBranch(r.Context(), h.github.APIClient(), tok, owner, name, head)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	if pr == nil {
		fail(w, r, failTaskWithoutPull, nil)
		return
	}
	cm, err := github.CreateComment(r.Context(), h.github.APIClient(), tok, owner, name, pr.Number, body.Body)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, cm)
}

// prTitleForTask derives a PR title from the task, preferring its title, then a
// trimmed prompt, then a branch-based fallback.
func prTitleForTask(task *store.Task) string {
	if t := strings.TrimSpace(task.Title); t != "" {
		return t
	}
	if p := strings.TrimSpace(task.Prompt); p != "" {
		// Truncate by rune, not byte, so a multi-byte (e.g. CJK) prompt is not
		// cut mid-rune into an invalid-UTF-8 title. Mirrors stats.go's TopTasks.
		if r := []rune(p); len(r) > 72 {
			p = string(r[:72])
		}
		firstLine, _, _ := strings.Cut(p, "\n")
		return firstLine
	}
	return "Changes from " + task.BranchName
}
