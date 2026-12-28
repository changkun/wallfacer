// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
)

// deviceAuth drives the local SPA's RFC 8628 device-code sign-in via three
// endpoints:
//
//	POST /api/auth/device/start  -> { user_code, verification_uri, ... }
//	GET  /api/auth/device/poll   -> { status: pending | done | denied, ... }
//	POST /api/auth/device/cancel -> {}
//
// Token persistence is done via cli.FileTokenStore at
// <UserConfigDir>/latere/token.json, the same path latere-cli and the
// `wallfacer auth login` CLI use, so all three share a single login.
//
// One concurrent device flow at a time; an in-flight flow is overwritten
// when /start is called again (the previous flow is cancelled).
//
// Both fields are required. A server that offers no sign-in with a code has no
// deviceAuth.
type deviceAuth struct {
	OIDC  *oidc.Client
	Store cli.TokenStore

	mu   sync.Mutex
	flow *deviceFlowState
}

type deviceFlowState struct {
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	expiresAt time.Time

	// Populated when the poll loop finishes.
	finalErr error
	// token holds the issued token once the poll loop succeeds, so the poll
	// request that observes completion can mint the session cookie (the start
	// goroutine's ResponseWriter is long gone by then). Nil on error.
	token *oauth2.Token
}

// AuthDeviceStart begins a sign-in with a code. One for an organization is also
// how the person who is signed in changes to it: the code leads to a session for
// the other organization, and the present one lasts until then.
func (a *accountRoutes) AuthDeviceStart(w http.ResponseWriter, r *http.Request) {
	if a.device == nil {
		deviceUnavailable(w, r)
		return
	}
	req, ok := failure.DecodeOptional[startRequest](w, r)
	if !ok {
		return
	}
	// Whoever is not signed in can be asked for no list, and signs in anew.
	if req.OrgID != "" {
		if why, err := a.notMember(w, r, req.OrgID); why != nil && *why != failure.SignInRequired {
			why.Answer(w, r, err)
			return
		}
	}
	a.device.start(w, r, *req)
}

// AuthDevicePoll says how far the sign-in with a code is.
func (a *accountRoutes) AuthDevicePoll(w http.ResponseWriter, r *http.Request) {
	if a.device == nil {
		deviceUnavailable(w, r)
		return
	}
	a.device.poll(w, r)
}

// AuthDeviceCancel ends a sign-in with a code that is on its way.
func (a *accountRoutes) AuthDeviceCancel(w http.ResponseWriter, r *http.Request) {
	if a.device == nil {
		deviceUnavailable(w, r)
		return
	}
	a.device.cancel(w, r)
}

var (
	failSignInCodeUnavailable = failure.New(http.StatusServiceUnavailable, "sign_in_code_unavailable",
		"This server does not offer to sign in with a code.")
	failSignInCodeNotGiven = failure.New(http.StatusBadGateway, "sign_in_code_not_given",
		"The sign-in service gave no code. Check the network, then try again.")
)

func deviceUnavailable(w http.ResponseWriter, r *http.Request) {
	failSignInCodeUnavailable.Answer(w, r, nil)
}

// startRequest says for whom the person signs in. Without both, the sign-in
// service decides.
//
//ts:export DeviceSignInRequest
type startRequest struct {
	OrgID    string `json:"org_id,omitempty"`
	Personal bool   `json:"personal,omitzero"` // the personal account, and no organization
}

// startResponse has the code and the page to enter it on.
//
//ts:export DeviceSignIn
type startResponse struct {
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	UserCode                string `json:"user_code"`
	ExpiresIn               int    `json:"expires_in"` // seconds
}

func (d *deviceAuth) start(w http.ResponseWriter, r *http.Request, req startRequest) {
	d.mu.Lock()
	if d.flow != nil {
		// Cancel the in-flight flow before starting a new one.
		d.flow.cancel()
		d.flow = nil
	}
	d.mu.Unlock()

	// The sign-in is completed on another device after this request has been
	// answered, so the flow drops the request's cancellation.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	extra := url.Values{}
	if req.Personal || req.OrgID != "" {
		extra["org_id"] = []string{req.OrgID}
	}

	da, err := d.OIDC.DeviceAuth(ctx, extra)
	if err != nil {
		cancel()
		failSignInCodeNotGiven.Answer(w, r, err)
		return
	}

	verify := da.VerificationURIComplete
	if verify == "" {
		verify = da.VerificationURI
	}

	flow := &deviceFlowState{
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
		expiresAt: da.Expiry,
	}
	if da.Expiry.IsZero() {
		// oauth2 sometimes omits Expiry; fall back to ExpiresIn semantics.
		flow.expiresAt = time.Now().Add(15 * time.Minute)
	}

	d.mu.Lock()
	d.flow = flow
	d.mu.Unlock()

	go func() {
		defer close(flow.done)
		tok, perr := d.OIDC.DeviceAccessToken(flow.ctx, da)
		if perr != nil {
			d.mu.Lock()
			flow.finalErr = perr
			d.mu.Unlock()
			return
		}
		if perr := d.Store.Save(tok); perr != nil {
			d.mu.Lock()
			flow.finalErr = perr
			d.mu.Unlock()
			return
		}
		d.mu.Lock()
		flow.token = tok
		d.mu.Unlock()
	}()

	expiresIn := max(int(time.Until(flow.expiresAt).Seconds()), 0)
	httpjson.Write(w, http.StatusOK, startResponse{
		VerificationURI:         da.VerificationURI,
		VerificationURIComplete: verify,
		UserCode:                da.UserCode,
		ExpiresIn:               expiresIn,
	})
}

// pollResponse says how far a sign-in with a code is. Error is a sentence for
// the person who signs in.
//
//ts:export DeviceSignInProgress
type pollResponse struct {
	Status deviceStatus `json:"status"`
	Error  string       `json:"error,omitempty"`
}

type deviceStatus string

const (
	deviceIdle    deviceStatus = "idle" // no sign-in is under way
	devicePending deviceStatus = "pending"
	deviceDone    deviceStatus = "done"
	deviceDenied  deviceStatus = "denied"
	deviceExpired deviceStatus = "expired"
	deviceFailed  deviceStatus = "failed"
)

// signInFailed says why a sign-in did not work. Only what the sign-in service
// says counts as denied or expired.
func signInFailed(err error) pollResponse {
	if refused, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
		switch refused.ErrorCode {
		case "expired_token":
			return pollResponse{Status: deviceExpired, Error: "The code was not entered in time. Start again."}
		case "access_denied":
			return pollResponse{Status: deviceDenied, Error: "The sign-in was refused."}
		}
	}
	return pollResponse{Status: deviceFailed, Error: "The sign-in did not work. The server log has the reason."}
}

func (d *deviceAuth) poll(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	flow := d.flow
	d.mu.Unlock()

	if flow == nil {
		httpjson.Write(w, http.StatusOK, pollResponse{Status: deviceIdle})
		return
	}
	select {
	case <-flow.done:
		d.mu.Lock()
		err := flow.finalErr
		tok := flow.token
		// Clear the flow now that it's terminal.
		d.flow = nil
		d.mu.Unlock()
		// Release the flow's context timer (the 15-minute WithTimeout created in
		// start). The poll goroutine has already returned, so this is a pure
		// resource release, not a cancellation.
		flow.cancel()
		if err != nil {
			slog.Warn("device-auth: sign-in failed", "error", err)
			httpjson.Write(w, http.StatusOK, signInFailed(err))
			return
		}
		// Mint the session cookie on this response so /api/me reflects the
		// sign-in. The token is also in the shared file store (for the CLI /
		// coordination connector), but /api/me reads the cookie session. A
		// cookie-write failure is non-fatal: the login still succeeded and the
		// file-store consumers work; the SPA's fetchMe just falls back to 204.
		if err := d.OIDC.SetSession(w, oidc.SessionFromToken(tok, 0)); err != nil {
			slog.Warn("device-auth: set session cookie", "error", err)
		}
		httpjson.Write(w, http.StatusOK, pollResponse{Status: deviceDone})
	default:
		httpjson.Write(w, http.StatusOK, pollResponse{Status: devicePending})
	}
}

func (d *deviceAuth) cancel(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	if d.flow != nil {
		d.flow.cancel()
		d.flow = nil
	}
	d.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
