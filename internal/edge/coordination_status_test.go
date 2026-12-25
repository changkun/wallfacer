// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// connection is a gate to a comment server in the state that a test needs.
type connection struct{ noServer, optedIn, signedIn, connected, authRejected bool }

func (c *connection) gate() *coordinationGate {
	g := &coordinationGate{
		servers: commentServers{
			configured: "wss://comments.example",
			latere:     func() (string, bool) { return "t", c.signedIn },
		},
		connected:    func() bool { return c.connected },
		authRejected: func() bool { return c.authRejected },
	}
	if c.noServer {
		g.servers.configured = ""
	}
	g.optedIn.Store(c.optedIn)
	return g
}

// statusOf returns what the edge says about its connection.
func statusOf(t *testing.T, e *Edge) (status coordinationStatus) {
	t.Helper()
	rec := callRoute(t, e.GetCoordinationStatus, http.MethodGet, "/api/coordination/status", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &status, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	return status
}

// TestCoordinationStatusUnauthorized covers the surfaced auth-rejection state:
// signed in and opted in, but the coordinator refuses the token, must report
// state "unauthorized" (not an endless "connecting") so the failure is visible.
func TestCoordinationStatusUnauthorized(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		toggle    *connection
		wantState coordinationState
	}{
		{"no server comes before what else is missing", &connection{noServer: true}, "no-server"},
		{"no server, signed in", &connection{noServer: true, optedIn: true, signedIn: true}, "no-server"},
		{"unauthorized", &connection{optedIn: true, signedIn: true, authRejected: true}, "unauthorized"},
		{"connecting", &connection{optedIn: true, signedIn: true}, "connecting"},
		{"connected wins over auth flag", &connection{optedIn: true, signedIn: true, connected: true, authRejected: true}, "connected"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := &Edge{sharing: tc.toggle.gate()}
			got := statusOf(t, e)
			if got.State != tc.wantState {
				t.Fatalf("state = %q, want %q", got.State, tc.wantState)
			}
			if got.AuthRejected != tc.toggle.authRejected {
				t.Fatalf("auth_rejected = %v, want %v", got.AuthRejected, tc.toggle.authRejected)
			}
		})
	}
}

// TestCoordination_OptIn switches coordination on and off and reports the state
// that follows from it and from the sign-in.
func TestCoordination_OptIn(t *testing.T) {
	t.Parallel()
	toggle := &connection{}
	e := &Edge{sharing: toggle.gate()}
	optIn := func(body string) *httptest.ResponseRecorder {
		return callRoute(t, e.SetCoordinationOptIn, http.MethodPost, "/api/coordination/opt-in", body)
	}

	if got := statusOf(t, e).State; got != "signed-out" {
		t.Errorf("state = %q, want signed-out", got)
	}
	toggle.signedIn = true
	for _, tc := range []struct {
		body  string
		state coordinationState
	}{
		{`{"enabled":true}`, "connecting"}, {`{"enabled":false}`, "opted-out"},
	} {
		wantResponse(t, optIn(tc.body), http.StatusOK, "opted_in")
		if got := statusOf(t, e).State; got != tc.state {
			t.Errorf("after %s: state = %q, want %q", tc.body, got, tc.state)
		}
	}
	wantResponse(t, optIn("{"), http.StatusBadRequest, "invalid_body")
}
