// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
)

// GitHub write surface (spec: github-integration component 4):
//
//	POST /api/github/pulls     create a pull request (existing-PR detection)
//	POST /api/github/comments  comment on a PR or issue
//
// Both require a connected token and the selected repo as "owner/name". PR
// title/body are taken from the request; sandbox auto-generation is a follow-up.

var (
	failGitHubRepository = newFailure(http.StatusBadRequest, "github_repository_invalid",
		"Name the repository as owner/name.")
	failGitHubPullIncomplete = newFailure(http.StatusBadRequest, "github_pull_incomplete",
		"A pull request needs a title, its branch and the branch to merge it into.")
	failGitHubCommentNumber = newFailure(http.StatusBadRequest, "github_comment_number_missing",
		"Give the number of the pull request or issue to comment on.")
)

// splitRepo parses "owner/name". It answers the request when it returns false.
func splitRepo(w http.ResponseWriter, r *http.Request, repo string) (owner, name string, ok bool) {
	o, n, found := strings.Cut(strings.TrimSpace(repo), "/")
	if !found || o == "" || n == "" {
		fail(w, r, failGitHubRepository, nil)
		return "", "", false
	}
	return o, n, true
}

type createPullRequest struct {
	Repo  string `json:"repo"`
	Base  string `json:"base"`
	Head  string `json:"head"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Draft bool   `json:"draft"`
}

// GitHubCreatePull opens a pull request from head into base. The branch must
// already be pushed (use the existing git push controls); if a PR already
// exists for the branch, the open one is returned instead of an error.
func (h *Handler) GitHubCreatePull(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody[createPullRequest](w, r)
	if !ok {
		return
	}
	owner, name, ok := splitRepo(w, r, body.Repo)
	if !ok {
		return
	}
	if body.Head == "" || body.Base == "" || body.Title == "" {
		fail(w, r, failGitHubPullIncomplete, nil)
		return
	}
	tok, ok := h.githubToken(w, r)
	if !ok {
		return
	}
	pr, err := github.CreatePull(r.Context(), h.github.APIClient(), tok, owner, name, github.CreatePullParams{
		Title: body.Title, Body: body.Body, Head: body.Head, Base: body.Base, Draft: body.Draft,
	})
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, pr)
}

type createCommentRequest struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Body   string `json:"body"`
}

// GitHubCreateComment posts a conversation comment to a PR or issue.
func (h *Handler) GitHubCreateComment(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody[createCommentRequest](w, r)
	if !ok {
		return
	}
	owner, name, ok := splitRepo(w, r, body.Repo)
	if !ok {
		return
	}
	if body.Number <= 0 {
		fail(w, r, failGitHubCommentNumber, nil)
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
	cm, err := github.CreateComment(r.Context(), h.github.APIClient(), tok, owner, name, body.Number, body.Body)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, cm)
}
