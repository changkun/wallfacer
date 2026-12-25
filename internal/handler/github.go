// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
)

var (
	failGitHubUnavailable = newFailure(http.StatusBadGateway, "github_unavailable",
		"GitHub did not answer as expected. Try again in a few minutes.")
	failGitHubNotSetUp = newFailure(http.StatusServiceUnavailable, "github_not_set_up",
		"This server has no connection to GitHub.")
	failGitHubNotConnected = newFailure(http.StatusUnauthorized, "github_not_connected",
		"Your account is not connected to GitHub. Connect it in the settings.")
	failGitHubConnection = newFailure(http.StatusUnauthorized, "github_connection_ended",
		"GitHub no longer accepts the connection to your account. Connect GitHub again in the settings.")
	failGitHubRateLimit = newFailure(http.StatusTooManyRequests, "github_rate_limit",
		"GitHub takes no more requests from your account for now. Try again later.")
	failGitHubForbidden = newFailure(http.StatusForbidden, "github_forbidden",
		"The connection to GitHub may not do this in the repository. Choose the repository in the settings, or ask its owner for access.")
	failGitHubNotFound = newFailure(http.StatusNotFound, "github_not_found",
		"GitHub has no such repository, or the connection does not reach it. Choose the repository in the settings.")
	failGitHubRefused = newFailure(http.StatusConflict, "github_refused",
		"GitHub did not accept this. A pull request needs a pushed branch with commits that the base branch lacks.")
	failGitHubNoApp = newFailure(http.StatusConflict, "github_no_app",
		"No GitHub App is set. Enter the client ID of one in the settings first.")
	failGitHubAppRefused = newFailure(http.StatusConflict, "github_app_refused",
		"GitHub gives no code for this app. Check its client ID, and that the device flow is switched on in its settings on GitHub.")
	failGitHubNotRead = newFailure(http.StatusInternalServerError, "github_connection_not_read",
		"The connection to GitHub could not be read. The server log has the reason.")
	failGitHubNotDisconnected = newFailure(http.StatusInternalServerError, "github_not_disconnected",
		"The connection to GitHub could not be removed. The server log has the reason.")
	failGitHubAppAddress = newFailure(http.StatusBadRequest, "github_app_address",
		"The address of a GitHub Enterprise Server begins with https:// and has nothing after the name of the machine.")
)

// SetGitHub gives the handler the connection to GitHub. Without one, nothing here
// asks GitHub.
func (h *Handler) SetGitHub(c *github.Connection) {
	h.github, h.shipped = c, shipping.NewStates(c)
}

// GitHubConnection answers GET /api/github with the state of the connection. The
// console asks again while a code waits for the person.
func (h *Handler) GitHubConnection(w http.ResponseWriter, r *http.Request) {
	if h.github == nil {
		httpjson.Write(w, http.StatusOK, github.Status{})
		return
	}
	status, err := h.github.Status(r.Context())
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, status)
}

// GitHubConnect answers POST /api/github/connect with a code that the person
// enters on GitHub.
func (h *Handler) GitHubConnect(w http.ResponseWriter, r *http.Request) {
	if h.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	status, err := h.github.Connect(r.Context())
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, status)
}

// GitHubDisconnect answers DELETE /api/github. It deletes the tokens, and a code
// that waits.
func (h *Handler) GitHubDisconnect(w http.ResponseWriter, r *http.Request) {
	if h.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	if err := h.github.Disconnect(); err != nil {
		fail(w, r, failGitHubNotDisconnected, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetGitHubApp answers PUT /api/github/app. Without a client ID the public app is
// used again. A connection belongs to its app, so another app needs another one.
func (h *Handler) SetGitHubApp(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody[github.App](w, r)
	if !ok {
		return
	}
	if h.github == nil {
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
	if err := envconfig.Update(h.envFile, envconfig.Updates{GitHubURL: &app.URL, GitHubClientID: &app.ClientID, GitHubApp: &app.Name}); err != nil {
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
