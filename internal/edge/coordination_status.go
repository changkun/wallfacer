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
	coordinationNoServer   coordinationState = "no-server" // none was joined or configured
	coordinationSignedOut  coordinationState = "signed-out"
	coordinationOptedOut   coordinationState = "opted-out"
	coordinationConnected  coordinationState = "connected"
	coordinationRefused    coordinationState = "unauthorized" // the user has to sign in again
	coordinationConnecting coordinationState = "connecting"
)

// coordinationStatus has nothing but State when there is no comment server.
//
//ts:export CoordinationStatus
type coordinationStatus struct {
	Available    bool              `json:"available"`
	OptedIn      bool              `json:"opted_in"`
	SignedIn     bool              `json:"signed_in"`
	Connected    bool              `json:"connected"`
	AuthRejected bool              `json:"auth_rejected"`
	State        coordinationState `json:"state,omitzero"`
	// Joined is set when this computer has joined a server of its own. Otherwise
	// the comments go by the sign-in at latere.ai.
	Joined *joinedAs `json:"joined,omitempty"`
}

// joinedAs is a server that this computer has joined, and whom it acts for there.
//
//ts:export JoinedServer
type joinedAs struct {
	Server       string `json:"server"` // its address
	PersonID     string `json:"person_id"`
	Person       string `json:"person"`
	Organization string `json:"organization"`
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
	if m, joined := t.Joined(); joined {
		status.Joined = &joinedAs{Server: string(m.Server), PersonID: m.PersonID, Person: m.Person, Organization: m.Organization}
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
