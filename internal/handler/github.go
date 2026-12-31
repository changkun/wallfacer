// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

var (
	failGitHubUnavailable = newFailure(http.StatusBadGateway, "github_unavailable",
		"GitHub is not responding. Try again in a few minutes.")
	failGitHubNotSetUp = newFailure(http.StatusServiceUnavailable, "github_not_set_up",
		"GitHub is not connected.")
	failGitHubNotConnected = newFailure(http.StatusUnauthorized, "github_not_connected",
		"GitHub is not connected. Connect it in Settings › Connections.")
	failGitHubConnection = newFailure(http.StatusUnauthorized, "github_connection_ended",
		"The GitHub connection has expired. Reconnect it in Settings › Connections.")
	failGitHubRateLimit = newFailure(http.StatusTooManyRequests, "github_rate_limit",
		"GitHub's request limit is reached. Try again later.")
	failGitHubForbidden = newFailure(http.StatusForbidden, "github_forbidden",
		"Wallfacer has no access to do this in the repository. Add the repository in Settings › Connections, or ask its owner.")
	failGitHubNotFound = newFailure(http.StatusNotFound, "github_not_found",
		"The repository was not found on GitHub, or Wallfacer has no access to it. Add it in Settings › Connections.")
	failGitHubRefused = newFailure(http.StatusConflict, "github_refused",
		"GitHub rejected the request. A pull request needs a pushed branch with new commits.")
	failGitHubNoApp = newFailure(http.StatusConflict, "github_no_app",
		"No GitHub App is set up. Enter its client ID in Settings › Connections.")
	failGitHubAppRefused = newFailure(http.StatusConflict, "github_app_refused",
		"GitHub rejected this app. Check its client ID, and that device flow is enabled in its settings on GitHub.")
	failGitHubNotRead = newFailure(http.StatusInternalServerError, "github_connection_not_read",
		"The GitHub connection could not be read. See the server log.")
	failGitHubNotDisconnected = newFailure(http.StatusInternalServerError, "github_not_disconnected",
		"GitHub could not be disconnected. See the server log.")
	failGitHubAppAddress = newFailure(http.StatusBadRequest, "github_app_address",
		"Enter the address of a GitHub Enterprise Server, such as https://github.example.com.")
)

// SetGitHub sets the connection to GitHub. Without one, nothing here asks GitHub.
func (h *Handler) SetGitHub(c *github.Connection) {
	h.github, h.shipped = c, shipping.NewStates(c)
}

// GitHub returns the connection to GitHub, or nil without one.
func (h *Handler) GitHub() *github.Connection { return h.github }

// GitHubConnection answers GET /api/github with the state of the connection. The
// console asks again while a code waits for the person.
func (h *Handler) GitHubConnection(w http.ResponseWriter, r *http.Request) {
	if h.GitHub() == nil {
		reply.JSON(w, http.StatusOK, github.Status{})
		return
	}
	was, _ := h.GitHub().IsConnected() // Status has the same error
	status, err := h.GitHub().Status(r.Context())
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	if is := status.Login != ""; is != was {
		h.settingsChanged() // which say what is possible with it
	}
	reply.JSON(w, http.StatusOK, status)
}

// GitHubConnect answers POST /api/github/connect with a code that the person
// enters on GitHub.
func (h *Handler) GitHubConnect(w http.ResponseWriter, r *http.Request) {
	if h.GitHub() == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	status, err := h.GitHub().Connect(r.Context())
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, status)
}

// GitHubDisconnect answers DELETE /api/github. It deletes the tokens, and a code
// that waits.
func (h *Handler) GitHubDisconnect(w http.ResponseWriter, r *http.Request) {
	if h.GitHub() == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	if err := h.GitHub().Disconnect(); err != nil {
		fail(w, r, failGitHubNotDisconnected, err)
		return
	}
	h.settingsChanged()
	w.WriteHeader(http.StatusNoContent)
}

// SetGitHubApp answers PUT /api/github/app. Without a client ID the public app is
// used again. A connection belongs to its app, so another app needs another one.
func (h *Handler) SetGitHubApp(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody[github.App](w, r)
	if !ok {
		return
	}
	if h.GitHub() == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	app := github.App{
		URL:      strings.TrimRight(strings.TrimSpace(body.URL), "/"),
		ClientID: strings.TrimSpace(body.ClientID),
		Name:     strings.TrimSpace(body.Name),
	}
	if app.URL == github.PublicURL {
		app.URL = ""
	}
	if !isServerAddress(app.URL) {
		fail(w, r, failGitHubAppAddress, nil)
		return
	}
	if err := envconfig.Update(h.EnvFile(), envconfig.Updates{GitHubURL: &app.URL, GitHubClientID: &app.ClientID, GitHubApp: &app.Name}); err != nil {
		fail(w, r, failSettingsNotSaved, err)
		return
	}
	h.GitHubConnection(w, r)
}

// isServerAddress reports whether tokens can be sent to address: it is empty, for
// github.com, or an https address without a path. The machine may be in a private
// network, as most of these servers are.
func isServerAddress(address string) bool {
	if address == "" {
		return true
	}
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.Path == "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

// failGitHub answers a request that GitHub, or the connection to it, refused.
func failGitHub(w http.ResponseWriter, r *http.Request, err error) {
	fail(w, r, githubFailure(err), err)
}

// githubFailure returns the answer for what GitHub, or the connection to it, refused.
func githubFailure(err error) failure {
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
