// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"errors"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
)

var (
	failGitHubUnavailable = failure.New(failure.Upstream, "github_unavailable",
		"GitHub is not responding. Try again in a few minutes.")
	failGitHubNotConnected = failure.New(failure.NotSignedIn, "github_not_connected",
		"GitHub is not connected. Connect it in Settings › Connections.")
	failGitHubConnection = failure.New(failure.NotSignedIn, "github_connection_ended",
		"The GitHub connection has expired. Reconnect it in Settings › Connections.")
	failGitHubRateLimit = failure.New(failure.TooOften, "github_rate_limit",
		"GitHub's request limit is reached. Try again later.")
	failGitHubForbidden = failure.New(failure.Forbidden, "github_forbidden",
		"Wallfacer has no access to do this in the repository. Add the repository in Settings › Connections, or ask its owner.")
	failGitHubNotFound = failure.New(failure.NotFound, "github_not_found",
		"The repository was not found on GitHub, or Wallfacer has no access to it. Add it in Settings › Connections.")
	failGitHubRefused = failure.New(failure.Conflict, "github_refused",
		"GitHub rejected the request. A pull request needs a pushed branch with new commits.")
	failGitHubNoApp = failure.New(failure.Conflict, "github_no_app",
		"No GitHub App is set up. Enter its client ID in Settings › Connections.")
	failGitHubAppRefused = failure.New(failure.Conflict, "github_app_refused",
		"GitHub rejected this app. Check its client ID, and that device flow is enabled in its settings on GitHub.")
	failGitHubNotRead = failure.New(failure.Fault, "github_connection_not_read",
		"The GitHub connection could not be read. See the server log.")
)

// SetGitHub sets the connection to GitHub. Without one, nothing here asks GitHub.
func (a *App) SetGitHub(c *github.Connection) {
	a.github, a.shipped = c, shipping.NewStates(a.place, c)
}

// GitHub returns the connection to GitHub, or nil without one.
func (a *App) GitHub() *github.Connection { return a.github }

// GitHubFailure returns the answer for what GitHub, or the connection to it, refused.
func GitHubFailure(err error) failure.Failure {
	switch {
	case errors.Is(err, github.ErrNotRead):
		return failGitHubNotRead
	case errors.Is(err, github.ErrNoApp):
		return failGitHubNoApp
	case errors.Is(err, github.ErrAppRefused):
		return failGitHubAppRefused
	case errors.Is(err, github.ErrNotConnected):
		return failGitHubNotConnected
	case errors.Is(err, github.ErrUnauthorized):
		return failGitHubConnection
	case errors.Is(err, github.ErrRateLimited):
		return failGitHubRateLimit
	case errors.Is(err, github.ErrForbidden):
		return failGitHubForbidden
	case errors.Is(err, github.ErrNotFound):
		return failGitHubNotFound
	case errors.Is(err, github.ErrRefused):
		return failGitHubRefused
	}
	return failGitHubUnavailable
}
