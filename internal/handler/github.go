// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failGitHubNotSetUp = failure.New(failure.Unavailable, "github_not_set_up",
		"GitHub is not connected.")
	failGitHubNotDisconnected = failure.New(failure.Fault, "github_not_disconnected",
		"GitHub could not be disconnected. See the server log.")
	failGitHubAppAddress = failure.New(failure.Invalid, "github_app_address",
		"Enter the address of a GitHub Enterprise Server, such as https://github.example.com.")
)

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
		h.SettingsChanged() // which say what is possible with it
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
	h.SettingsChanged()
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
	fail(w, r, core.GitHubFailure(err), err)
}
