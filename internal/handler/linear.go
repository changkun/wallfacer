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
		"This server has no connection to Linear.")
	failLinearKey = newFailure(http.StatusBadRequest, "linear_key_refused",
		"Linear does not accept this key.")
	failLinearUnavailable = newFailure(http.StatusBadGateway, "linear_unavailable",
		"Linear did not answer as expected. Try again in a few minutes.")
	failLinearNotConnected = newFailure(http.StatusUnauthorized, "linear_not_connected",
		"Your account is not connected to Linear. Connect it in the settings.")
	failLinearEnded = newFailure(http.StatusUnauthorized, "linear_connection_ended",
		"Linear no longer accepts your key. Enter another one in the settings.")
	failLinearRateLimit = newFailure(http.StatusTooManyRequests, "linear_rate_limit",
		"Linear takes no more requests from your account for now. Try again later.")
	failLinearForbidden = newFailure(http.StatusForbidden, "linear_forbidden",
		"Your key for Linear may not do this. It has to be allowed to read and to write.")
	failLinearNotFound = newFailure(http.StatusNotFound, "linear_not_found",
		"Linear has no such issue or team, or your account does not see it.")
	failLinearRefused = newFailure(http.StatusConflict, "linear_refused",
		"Linear did not accept this.")
	failLinearNotRead = newFailure(http.StatusInternalServerError, "linear_connection_not_read",
		"The connection to Linear could not be read. The server log has the reason.")
	failLinearNotSaved = newFailure(http.StatusInternalServerError, "linear_not_saved",
		"The key could not be saved. The server log has the reason.")
	failLinearNotDisconnected = newFailure(http.StatusInternalServerError, "linear_not_disconnected",
		"The connection to Linear could not be removed. The server log has the reason.")
)

// SetLinear gives the handler the connection to Linear. Without one, nothing here asks
// Linear.
func (h *Handler) SetLinear(c *linear.Connection) { h.linear = c }

// LinearConnection answers GET /api/linear with the state of the connection.
func (h *Handler) LinearConnection(w http.ResponseWriter, r *http.Request) {
	if h.linear == nil {
		reply.JSON(w, http.StatusOK, linear.Status{})
		return
	}
	status, err := h.linear.Status()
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
	if h.linear == nil {
		fail(w, r, failLinearNotSetUp, nil)
		return
	}
	status, err := h.linear.Connect(r.Context(), strings.TrimSpace(body.Key))
	switch {
	case errors.Is(err, issues.ErrEnded):
		fail(w, r, failLinearKey, err)
	case err != nil:
		fail(w, r, linearFailure(err), err)
	default:
		h.boards.settings.Publish(struct{}{}) // which say whether there is one
		reply.JSON(w, http.StatusOK, status)
	}
}

// LinearDisconnect answers DELETE /api/linear.
func (h *Handler) LinearDisconnect(w http.ResponseWriter, r *http.Request) {
	if h.linear == nil {
		fail(w, r, failLinearNotSetUp, nil)
		return
	}
	if err := h.linear.Disconnect(); err != nil {
		fail(w, r, failLinearNotDisconnected, err)
		return
	}
	h.boards.settings.Publish(struct{}{})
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
	if h.linear == nil {
		fail(w, r, failLinearNotSetUp, nil)
		return
	}
	teams, err := h.linear.Teams(r.Context())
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
