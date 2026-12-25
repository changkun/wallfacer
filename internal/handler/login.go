// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	// /login and the org switch answer with this when the authorization-code
	// sign-in cannot complete on this instance.
	failRedirectSignInOff = newFailure(http.StatusServiceUnavailable, "redirect_sign_in_unavailable",
		"Sign-in by browser redirect is off because Wallfacer is not running on its configured port. Sign in with a device code from the account menu, or restart Wallfacer when that port is free.")
	failSignInNotConfigured = newFailure(http.StatusServiceUnavailable, "sign_in_not_configured",
		"Sign-in is not set up on this server.")
)

// AuthProvider is a sign-in service as the handlers use it. It keeps the session
// of a person in their browser, in a cookie that only it can name, read and
// clear.
//
// A server without a sign-in has an untyped nil, for which the handlers answer
// themselves. The provider in use is *oidc.Client.
type AuthProvider interface {
	// HandleLogin sends the browser to the sign-in service. The parameter
	// return_to is the page to come back to, and one of another server is
	// ignored. The parameter org_id is the organization to act for, or empty for
	// the personal account. Without it the service decides.
	HandleLogin(http.ResponseWriter, *http.Request)

	// HandleCallback receives the browser from the sign-in service, starts the
	// session and sends the browser on to the page that HandleLogin was given. A
	// sign-in that failed starts none.
	HandleCallback(http.ResponseWriter, *http.Request)

	// HandleLogout ends the session here and at the sign-in service, and sends
	// the browser to the page in the parameter return_to.
	HandleLogout(http.ResponseWriter, *http.Request)

	// HandleLogoutNotify ends the session here because the person signed out at
	// the sign-in service, which loads this address in a frame.
	HandleLogoutNotify(http.ResponseWriter, *http.Request)

	// ClearSession ends the session here and leaves the answer to the caller. At
	// the sign-in service the person stays signed in.
	ClearSession(http.ResponseWriter)

	// GetSession returns the session that came with the request, as it is.
	GetSession(*http.Request) (*oidc.Session, error)

	// UserFromRequest returns the person who is signed in, or nil. It renews a
	// session that has run out.
	UserFromRequest(http.ResponseWriter, *http.Request) *oidc.User

	// BuildMe returns the person who is signed in and their organizations. Both
	// results are nil when nobody is. It renews a session that has run out. An
	// error beside a person means that the service did not tell everything, which
	// the provider has logged. The organizations are nil when they are unknown
	// and empty when there are none.
	BuildMe(http.ResponseWriter, *http.Request) (*oidc.Me, error)

	// AuthURL returns the address of the sign-in service, which is always the
	// same.
	AuthURL() string
}

// SetAuth installs an OIDC sign-in provider. Pass nil to leave auth
// unconfigured (the default). Called from the CLI boot path when
// WALLFACER_CLOUD=true and oidc.New returns a valid client.
func (h *Handler) SetAuth(p AuthProvider) {
	h.auth = p
	if p != nil {
		h.authURL = p.AuthURL()
	}
}

// SetDeviceAuth installs the local-mode RFC 8628 device-code driver that backs
// /api/auth/device/{start,poll,cancel}. Pass nil (the default) to leave the
// endpoints answering 503. Called from the local-mode CLI boot path; cloud
// deployments use the /login + authorization-code flow instead.
func (h *Handler) SetDeviceAuth(d *DeviceAuth) {
	h.deviceAuth = d
}

// SetRedirectSignInOff marks the authorization-code sign-in behind /login as
// unable to complete on this instance. The issuer returns the browser, with
// the authorization code, to the configured redirect URL; when that URL names
// a port this process is not bound to, the code reaches whatever listens there
// instead. details is the developer account of the mismatch. Called from the
// CLI boot path after the listener is bound. The device-code flow needs no
// redirect and is unaffected.
func (h *Handler) SetRedirectSignInOff(details map[string]any) {
	h.redirectSignInOff = true
	h.redirectSignInDetails = details
}

// redirectSignInUnavailable answers a request that would start the
// authorization-code sign-in while SetRedirectSignInOff has it switched off,
// and reports whether it answered. A caller that gets true returns without
// touching the session.
func (h *Handler) redirectSignInUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if !h.redirectSignInOff {
		return false
	}
	failWith(w, r, failRedirectSignInOff, nil, h.redirectSignInDetails)
	return true
}

// SetCloudMode marks the handler as serving a multi-tenant cloud deployment
// (WALLFACER_CLOUD). It gates org/personal workspace isolation: only cloud
// deployments hide workspaces a principal can't see. A local single-user run
// (the default) keeps every workspace visible regardless of session org.
func (h *Handler) SetCloudMode(enabled bool) {
	h.cloudMode = enabled
}

// HasAuth reports whether a cloud-mode OIDC client is wired. Used by
// server-side wiring to decide whether to apply authorization wrappers
// (e.g. RequireSuperadmin) to individual routes.
func (h *Handler) HasAuth() bool { return h.auth != nil }

// Login redirects the browser to the auth service's authorize endpoint.
// Returns 503 when auth is not configured so broken deployments fail
// loudly instead of silently 404'ing, and 503 with the
// redirect_sign_in_unavailable envelope when the callback would not return to
// this instance (see SetRedirectSignInOff).
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		fail(w, r, failSignInNotConfigured, nil)
		return
	}
	if h.redirectSignInUnavailable(w, r) {
		return
	}
	h.auth.HandleLogin(w, r)
}

// Callback completes the OAuth exchange and sets the session cookie.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		fail(w, r, failSignInNotConfigured, nil)
		return
	}
	h.auth.HandleCallback(w, r)
}

// Logout clears the session and redirects to the auth service logout.
// Falls back to a bare cookie clear + redirect to "/" when auth is not
// configured, so the endpoint remains safe to link to unconditionally.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	// Clear the coordination token first so the connector stops dialing and
	// drops its live connection: signing out must also stop pulling comments.
	if fn := h.coordinationLogout(); fn != nil {
		fn()
	}
	if h.auth == nil {
		oidc.ClearSession(w)
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	h.auth.HandleLogout(w, r)
}

// LogoutNotify is the front-channel logout target: the auth service loads
// it in a hidden iframe when a user signs out centrally, and we clear our
// local session cookie in response. Always returns 200 so the iframe load
// doesn't flag as an error. When the AuthProvider is configured, delegates
// to its HandleLogoutNotify so any product-specific cleanup runs; otherwise
// falls back to a bare cookie clear (the cookie name doesn't depend on
// provider state).
func (h *Handler) LogoutNotify(w http.ResponseWriter, r *http.Request) {
	// Central sign-out must also stop the connector: clear the coordination token
	// so it drops the connection and never re-dials without a token.
	if fn := h.coordinationLogout(); fn != nil {
		fn()
	}
	if h.auth != nil {
		h.auth.HandleLogoutNotify(w, r)
		return
	}
	oidc.ClearSession(w)
	w.WriteHeader(http.StatusOK)
}

// signedInAccount is who is signed in, as the console shows them: the person,
// the organization they act for and those they can change to.
//
//ts:export Account
type signedInAccount struct {
	Sub         string `json:"sub"`
	PrincipalID string `json:"principal_id"` // the same value as sub
	Email       string `json:"email"`
	Name        string `json:"name"`       // empty when the sign-in service did not say it
	AvatarURL   string `json:"avatar_url"` // empty when there is no picture
	Initials    string `json:"initials"`
	OrgID       string `json:"org_id"` // empty for the personal account
	OrgName     string `json:"org_name"`
	// Orgs is null when the sign-in service did not say it.
	Orgs []accountOrganization `json:"orgs"`
	// Roles are for display only. What a person may do is decided from their token.
	Roles   []string `json:"roles"`
	AuthURL string   `json:"auth_url,omitempty"` // address of the sign-in service
}

// accountOrganization is an organization the person belongs to.
//
//ts:export AccountOrganization
type accountOrganization struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug,omitempty"`
	Owner bool   `json:"owner"`
}

func newSignedInAccount(me *oidc.Me, authURL string) signedInAccount {
	var orgs []accountOrganization
	if me.Orgs != nil {
		orgs = make([]accountOrganization, len(me.Orgs))
	}
	for i, o := range me.Orgs {
		orgs[i] = accountOrganization(o)
	}
	return signedInAccount{
		Sub: me.Sub, PrincipalID: me.Sub, Email: me.Email, Name: me.Name, AvatarURL: me.AvatarURL, Initials: me.Initials,
		OrgID: me.OrgID, OrgName: me.OrgName, Orgs: orgs, Roles: me.Roles, AuthURL: authURL,
	}
}

// AuthMe returns the signed-in person for the account menu. 204 No Content
// means "no session" (not an error).
func (h *Handler) AuthMe(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// What the sign-in service did not say is left out of the answer, and the
	// provider has logged why.
	me, _ := h.auth.BuildMe(w, r)
	if me == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.MarshalWrite(w, newSignedInAccount(me, h.authURL), jsonopt.Write)
}
