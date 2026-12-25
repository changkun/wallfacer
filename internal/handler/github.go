// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/github"
)

var (
	failGitHubUnavailable = newFailure(http.StatusBadGateway, "github_unavailable",
		"GitHub did not answer as expected. Try again in a few minutes.")
	failGitHubNotSetUp = newFailure(http.StatusServiceUnavailable, "github_not_set_up",
		"This server has no place to keep a GitHub connection. The server log has the reason.")
	failGitHubNotConnected = newFailure(http.StatusUnauthorized, "github_not_connected",
		"Your account is not connected to GitHub. Connect it in the settings.")
	failGitHubConnection = newFailure(http.StatusUnauthorized, "github_connection_ended",
		"GitHub no longer accepts the connection to your account. Connect GitHub again in the settings.")
	failGitHubRateLimit = newFailure(http.StatusTooManyRequests, "github_rate_limit",
		"GitHub takes no more requests from your account for now. Try again later.")
	failGitHubForbidden = newFailure(http.StatusForbidden, "github_forbidden",
		"Your GitHub account may not do this in the repository. Ask its owner for access.")
	failGitHubNotFound = newFailure(http.StatusNotFound, "github_not_found",
		"GitHub has no such repository, or your account cannot see it.")
	failGitHubRefused = newFailure(http.StatusConflict, "github_refused",
		"GitHub did not accept this. A pull request needs a pushed branch with commits that the base branch lacks.")
)

// githubToken returns the token of the person who asks. It answers the request
// when it returns false.
func (h *Handler) githubToken(w http.ResponseWriter, r *http.Request) (*github.Token, bool) {
	if h.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return nil, false
	}
	token, err := h.github.Get(r.Context(), h.githubPrincipal(r.Context()))
	if err != nil {
		failGitHub(w, r, err)
		return nil, false
	}
	return token, true
}

// failGitHub answers a request that GitHub, or the connection to it, refused.
func failGitHub(w http.ResponseWriter, r *http.Request, err error) {
	f := failGitHubUnavailable
	apiErr, _ := errors.AsType[*github.APIError](err)
	switch {
	case errors.Is(err, github.ErrNotConnected):
		f = failGitHubNotConnected
	case errors.Is(err, github.ErrUnauthorized):
		f = failGitHubConnection
	case errors.Is(err, github.ErrRateLimited):
		f = failGitHubRateLimit
	case errors.Is(err, github.ErrForbidden):
		f = failGitHubForbidden
	case errors.Is(err, github.ErrNotFound):
		f = failGitHubNotFound
	case apiErr != nil && apiErr.StatusCode == http.StatusUnprocessableEntity:
		f = failGitHubRefused
	}
	fail(w, r, f, err)
}
