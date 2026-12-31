// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failLinearNotSetUp = newFailure(http.StatusServiceUnavailable, "linear_not_set_up",
		"Linear is not connected.")
	failLinearKey = newFailure(http.StatusBadRequest, "linear_key_refused",
		"Linear rejected this API key.")
	failLinearUnavailable = newFailure(http.StatusBadGateway, "linear_unavailable",
		"Linear is not responding. Try again in a few minutes.")
	failLinearNotConnected = newFailure(http.StatusUnauthorized, "linear_not_connected",
		"Linear is not connected. Connect it in Settings › Connections.")
	failLinearEnded = newFailure(http.StatusUnauthorized, "linear_connection_ended",
		"Linear rejected the saved API key. Enter a new one in Settings › Connections.")
	failLinearRateLimit = newFailure(http.StatusTooManyRequests, "linear_rate_limit",
		"Linear's request limit is reached. Try again later.")
	failLinearForbidden = newFailure(http.StatusForbidden, "linear_forbidden",
		"The Linear API key needs read and write access.")
	failLinearNotFound = newFailure(http.StatusNotFound, "linear_not_found",
		"The issue or team was not found in Linear, or your account has no access to it.")
	failLinearRefused = newFailure(http.StatusConflict, "linear_refused",
		"Linear rejected the request.")
	failLinearNotRead = newFailure(http.StatusInternalServerError, "linear_connection_not_read",
		"The Linear connection could not be read. See the server log.")
	failLinearNotSaved = newFailure(http.StatusInternalServerError, "linear_not_saved",
		"The API key could not be saved. See the server log.")
	failLinearNotDisconnected = newFailure(http.StatusInternalServerError, "linear_not_disconnected",
		"Linear could not be disconnected. See the server log.")
)

// SetLinear sets the connection to Linear. Without one, nothing here asks Linear.
func (h *Handler) SetLinear(c *linear.Connection) { h.linear = c }

// Linear returns the connection to Linear, or nil without one.
func (h *Handler) Linear() *linear.Connection { return h.linear }

// LinearConnection answers GET /api/linear with the state of the connection.
func (h *Handler) LinearConnection(w http.ResponseWriter, r *http.Request) {
	if h.Linear() == nil {
		reply.JSON(w, http.StatusOK, linear.Status{})
		return
	}
	status, err := h.Linear().Status()
	if err != nil {
		fail(w, r, linearFailure(err), err)
		return
	}
	reply.JSON(w, http.StatusOK, status)
}

// LinearConnect answers PUT /api/linear. The key is a secret and is in no answer.
func (h *Handler) LinearConnect(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeBody[struct {
		Key string `json:"key"`
	}](w, r)
	if !ok {
		return
	}
	if h.Linear() == nil {
		fail(w, r, failLinearNotSetUp, nil)
		return
	}
	status, err := h.Linear().Connect(r.Context(), strings.TrimSpace(body.Key))
	switch {
	case errors.Is(err, issues.ErrEnded):
		fail(w, r, failLinearKey, err)
	case err != nil:
		fail(w, r, linearFailure(err), err)
	default:
		h.settingsChanged() // which say whether there is one
		reply.JSON(w, http.StatusOK, status)
	}
}

// LinearDisconnect answers DELETE /api/linear.
func (h *Handler) LinearDisconnect(w http.ResponseWriter, r *http.Request) {
	if h.Linear() == nil {
		fail(w, r, failLinearNotSetUp, nil)
		return
	}
	if err := h.Linear().Disconnect(); err != nil {
		fail(w, r, failLinearNotDisconnected, err)
		return
	}
	h.settingsChanged()
	w.WriteHeader(http.StatusNoContent)
}

// linearTeams has the teams of the person, by their names.
//
//ts:export LinearTeamList
type linearTeams struct {
	Teams []linear.Team `json:"teams"`
}

// ListLinearTeams answers GET /api/linear/teams.
func (h *Handler) ListLinearTeams(w http.ResponseWriter, r *http.Request) {
	if h.Linear() == nil {
		fail(w, r, failLinearNotSetUp, nil)
		return
	}
	teams, err := h.Linear().Teams(r.Context())
	if err != nil {
		fail(w, r, linearFailure(err), err)
		return
	}
	reply.JSON(w, http.StatusOK, linearTeams{Teams: append([]linear.Team{}, teams...)})
}

// linearFailure returns the answer for a question that Linear, or the connection to it,
// refused.
func linearFailure(err error) failure {
	switch {
	case errors.Is(err, linear.ErrNotRead):
		return failLinearNotRead
	case errors.Is(err, linear.ErrNotKept):
		return failLinearNotSaved
	case errors.Is(err, issues.ErrNotConnected):
		return failLinearNotConnected
	case errors.Is(err, issues.ErrEnded):
		return failLinearEnded
	case errors.Is(err, issues.ErrLimited):
		return failLinearRateLimit
	case errors.Is(err, issues.ErrForbidden):
		return failLinearForbidden
	case errors.Is(err, issues.ErrNotFound):
		return failLinearNotFound
	case errors.Is(err, issues.ErrRefused):
		return failLinearRefused
	}
	return failLinearUnavailable
}
