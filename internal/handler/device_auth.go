// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/oidc"

	"golang.org/x/oauth2"
)

// DeviceAuth drives the local SPA's RFC 8628 device-code sign-in via three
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
type DeviceAuth struct {
	OIDC      *oidc.Client
	Store     cli.TokenStore
	NewClient func() *oidc.Client // optional override for tests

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

// AuthDeviceStart is exposed as a *Handler method so the apicontract-driven
// route registry in internal/cli/endpoints.go can map it like any other endpoint.
// AuthDevicePoll and AuthDeviceCancel below mirror the same pattern.
func (h *Handler) AuthDeviceStart(w http.ResponseWriter, r *http.Request) {
	if h.deviceAuth == nil {
		deviceUnavailable(w, r)
		return
	}
	h.deviceAuth.start(w, r)
}

// AuthDevicePoll proxies to the device-code driver; see AuthDeviceStart.
func (h *Handler) AuthDevicePoll(w http.ResponseWriter, r *http.Request) {
	if h.deviceAuth == nil {
		deviceUnavailable(w, r)
		return
	}
	h.deviceAuth.poll(w, r)
}

// AuthDeviceCancel proxies to the device-code driver; see AuthDeviceStart.
func (h *Handler) AuthDeviceCancel(w http.ResponseWriter, r *http.Request) {
	if h.deviceAuth == nil {
		deviceUnavailable(w, r)
		return
	}
	h.deviceAuth.cancel(w, r)
}

func deviceUnavailable(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "device-code auth not configured", http.StatusServiceUnavailable)
}

type startRequest struct {
	OrgID    string `json:"org_id,omitempty"`
	Personal bool   `json:"personal,omitzero"`
}

type startResponse struct {
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	UserCode                string `json:"user_code"`
	ExpiresIn               int    `json:"expires_in"`
}

func (d *DeviceAuth) start(w http.ResponseWriter, r *http.Request) {
	body, ok := httpjson.DecodeOptionalBody[startRequest](w, r)
	if !ok {
		return
	}

	d.mu.Lock()
	if d.flow != nil {
		// Cancel the in-flight flow before starting a new one.
		d.flow.cancel()
		d.flow = nil
	}
	d.mu.Unlock()

	client := d.OIDC
	if d.NewClient != nil {
		client = d.NewClient()
	}
	if client == nil {
		http.Error(w, "device-code auth not configured", http.StatusServiceUnavailable)
		return
	}

	// The sign-in is completed on another device after this request has been
	// answered, so the flow drops the request's cancellation.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	extra := url.Values{}
	if body.Personal || body.OrgID != "" {
		extra["org_id"] = []string{body.OrgID}
	}

	da, err := client.DeviceAuth(ctx, extra)
	if err != nil {
		cancel()
		http.Error(w, fmt.Sprintf("device authorization: %v", err), http.StatusBadGateway)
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
		tok, perr := client.DeviceAccessToken(flow.ctx, da)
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

type pollResponse struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

func (d *DeviceAuth) poll(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	flow := d.flow
	d.mu.Unlock()

	if flow == nil {
		httpjson.Write(w, http.StatusOK, pollResponse{Status: "idle"})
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
			// Default to a generic failure. Only an explicit OAuth denial or
			// expiry maps to those user-facing reasons; a token-store Save error
			// or any other server-side failure must not be reported as "denied".
			status := "failed"
			if rerr, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
				switch rerr.ErrorCode {
				case "expired_token":
					status = "expired"
				case "access_denied":
					status = "denied"
				}
			}
			httpjson.Write(w, http.StatusOK, pollResponse{Status: status, Error: err.Error()})
			return
		}
		// Mint the session cookie on this response so /api/me reflects the
		// sign-in. The token is also in the shared file store (for the CLI /
		// coordination connector), but /api/me reads the cookie session. A
		// cookie-write failure is non-fatal: the login still succeeded and the
		// file-store consumers work; the SPA's fetchMe just falls back to 204.
		if d.OIDC != nil && tok != nil {
			if serr := d.OIDC.SetSession(w, oidc.SessionFromToken(tok, 0)); serr != nil {
				slog.Warn("device-auth: set session cookie", "error", serr)
			}
		}
		httpjson.Write(w, http.StatusOK, pollResponse{Status: "done"})
	default:
		httpjson.Write(w, http.StatusOK, pollResponse{Status: "pending"})
	}
}

func (d *DeviceAuth) cancel(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	if d.flow != nil {
		d.flow.cancel()
		d.flow = nil
	}
	d.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
