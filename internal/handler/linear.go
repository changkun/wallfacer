// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failLinearNotSetUp = failure.New(failure.Unavailable, "linear_not_set_up",
		"Linear is not connected.")
	failLinearKey = failure.New(failure.Invalid, "linear_key_refused",
		"Linear rejected this API key.")
	failLinearNotDisconnected = failure.New(failure.Fault, "linear_not_disconnected",
		"Linear could not be disconnected. See the server log.")
)

// LinearConnection answers GET /api/linear with the state of the connection.
func (h *Handler) LinearConnection(w http.ResponseWriter, r *http.Request) {
	if h.Linear() == nil {
		reply.JSON(w, http.StatusOK, linear.Status{})
		return
	}
	status, err := h.Linear().Status()
	if err != nil {
		fail(w, r, core.LinearFailure(err), err)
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
		fail(w, r, core.LinearFailure(err), err)
	default:
		h.SettingsChanged() // which say whether there is one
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
	h.SettingsChanged()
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
		fail(w, r, core.LinearFailure(err), err)
		return
	}
	reply.JSON(w, http.StatusOK, linearTeams{Teams: append([]linear.Team{}, teams...)})
}
