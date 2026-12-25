// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
)

// coordinationState is what a person has to know about the connection.
//
//ts:export CoordinationState
type coordinationState string

const (
	coordinationNoServer   coordinationState = "no-server" // WALLFACER_COORDINATION_URL is not set
	coordinationSignedOut  coordinationState = "signed-out"
	coordinationOptedOut   coordinationState = "opted-out"
	coordinationConnected  coordinationState = "connected"
	coordinationRefused    coordinationState = "unauthorized" // the user has to sign in again
	coordinationConnecting coordinationState = "connecting"
)

// coordinationStatus has nothing but State when no comment server is
// configured.
//
//ts:export CoordinationStatus
type coordinationStatus struct {
	Available    bool              `json:"available"`
	OptedIn      bool              `json:"opted_in"`
	SignedIn     bool              `json:"signed_in"`
	Connected    bool              `json:"connected"`
	AuthRejected bool              `json:"auth_rejected"`
	State        coordinationState `json:"state,omitzero"`
}

// GetCoordinationStatus reports whether comments on specs are shared, and what
// is missing when they are not.
func (e *Edge) GetCoordinationStatus(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	t := e.sharing
	// Whether somebody is signed in is not asked: that costs a request to the
	// identity service for a token with nowhere to go.
	if !t.HasServer() {
		httpjson.Write(w, http.StatusOK, coordinationStatus{State: coordinationNoServer})
		return
	}
	status := coordinationStatus{
		Available:    true,
		OptedIn:      t.OptedIn(),
		SignedIn:     t.SignedIn(),
		Connected:    t.Connected(),
		AuthRejected: t.AuthRejected(),
	}
	// The first thing the user has to do comes first.
	switch {
	case !status.SignedIn:
		status.State = coordinationSignedOut
	case !status.OptedIn:
		status.State = coordinationOptedOut
	case status.Connected:
		status.State = coordinationConnected
	case status.AuthRejected:
		status.State = coordinationRefused
	default:
		status.State = coordinationConnecting
	}
	httpjson.Write(w, http.StatusOK, status)
}

type coordinationOptInRequest struct {
	Enabled bool `json:"enabled"`
}

//ts:export CoordinationOptIn
type coordinationOptInResponse struct {
	OptedIn bool `json:"opted_in"`
}

// SetCoordinationOptIn flips the coordination opt-in. Body {"enabled": bool}.
func (e *Edge) SetCoordinationOptIn(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[coordinationOptInRequest](w, r)
	if !ok {
		return
	}
	e.sharing.SetOptedIn(req.Enabled)
	httpjson.Write(w, http.StatusOK, coordinationOptInResponse{OptedIn: req.Enabled})
}
