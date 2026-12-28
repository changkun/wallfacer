// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"

	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	// /login and the org switch answer with this when the authorization-code
	// sign-in cannot complete on this instance.
	failRedirectSignInOff = failure.New(http.StatusServiceUnavailable, "redirect_sign_in_unavailable",
		"Sign-in by browser redirect is off because Wallfacer is not running on its configured port. Sign in with a device code from the account menu, or restart Wallfacer when that port is free.")
	failSignInNotConfigured = failure.New(http.StatusServiceUnavailable, "sign_in_not_configured",
		"Sign-in is not set up on this server.")
)

// authProvider is a sign-in service as the handlers use it. It keeps the session
// of a person in their browser, in a cookie that only it can name, read and
// clear.
//
// A server without a sign-in has an untyped nil, for which the handlers answer
// themselves. The provider in use is *oidc.Client.
type authProvider interface {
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
	// the sign-in service, which loads this address in a frame. It answers 200
	// then, and anything else when it was opened in another way.
	HandleLogoutNotify(http.ResponseWriter, *http.Request)

	// ClearSession ends the session here and leaves the answer to the caller. At
	// the sign-in service the person stays signed in.
	ClearSession(http.ResponseWriter)

	// BuildMe returns the person who is signed in and their organizations. Both
	// results are nil when nobody is. It renews a session that has run out. An
	// error beside a person means that the service did not tell everything, which
	// the provider has logged: without a list, the organizations are then
	// unknown.
	BuildMe(http.ResponseWriter, *http.Request) (*oidc.Me, error)

	// AuthURL returns the address of the sign-in service, which is always the
	// same.
	AuthURL() string
}

// accountRoutes answers the routes about the person who is signed in. Its zero
// value is a server without a sign-in.
type accountRoutes struct {
	provider authProvider // nil without a sign-in
	// device signs in with a code. It is nil where the token has no place to be
	// kept, and the console then uses /login.
	device *deviceAuth
	// strayRedirect is set when the sign-in behind /login cannot end on this
	// server, and says why for a developer: the service returns the browser, with
	// the authorization code, to the configured address, and when that names a
	// port of another process the code reaches that one. A sign-in with a code
	// needs no redirect.
	strayRedirect map[string]any
	// tokens keeps the login of this machine, which ends with the one in the
	// browser. Nil when there is none.
	tokens cli.TokenStore
}

// redirectSignInUnavailable answers a request that would begin a sign-in which
// cannot end on this server, and reports whether it answered. A caller that gets
// true returns without touching the session.
func (a *accountRoutes) redirectSignInUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if a.strayRedirect == nil {
		return false
	}
	failRedirectSignInOff.AnswerWith(w, r, nil, a.strayRedirect)
	return true
}

// forgetLogin ends the login of the whole machine. The connection to the comment
// server finds none and ends, so nothing arrives while the person is signed out.
func (a *accountRoutes) forgetLogin() {
	if a.tokens == nil {
		return
	}
	if err := a.tokens.Clear(); err != nil {
		logger.Main.Warn("the login of this machine could not be deleted", "error", err)
	}
}

// Login redirects the browser to the auth service's authorize endpoint.
// Returns 503 when auth is not configured so broken deployments fail
// loudly instead of silently 404'ing, and 503 with the
// redirect_sign_in_unavailable envelope when the callback would not return to
// this instance (see strayRedirect).
func (a *accountRoutes) Login(w http.ResponseWriter, r *http.Request) {
	if a.provider == nil {
		failSignInNotConfigured.Answer(w, r, nil)
		return
	}
	if a.redirectSignInUnavailable(w, r) {
		return
	}
	a.provider.HandleLogin(w, r)
}

// Callback completes the OAuth exchange and sets the session cookie.
func (a *accountRoutes) Callback(w http.ResponseWriter, r *http.Request) {
	if a.provider == nil {
		failSignInNotConfigured.Answer(w, r, nil)
		return
	}
	a.provider.HandleCallback(w, r)
}

// sessionChange answers a change of the session that ends at the sign-in service. The
// console sends the browser to Redirect.
//
//ts:export SessionChange
type sessionChange struct {
	Redirect string `json:"redirect"`
}

// Logout signs out (POST /logout): it ends the session of the browser and the login of the
// computer, and answers with the address that signs out at the sign-in service.
//
// It is no address to open, because a link on any website would then sign the whole
// computer out: the browser sends the session along. A page of another site cannot send
// this request (see refuseForeignOrigin).
func (a *accountRoutes) Logout(w http.ResponseWriter, r *http.Request) {
	if a.provider == nil {
		httpjson.Write(w, http.StatusOK, sessionChange{Redirect: "/"})
		return
	}
	a.forgetLogin()
	// The provider knows where the browser may come back to, and tells it only in a redirect.
	a.provider.HandleLogout(headersOnly{w}, r)
	next := sessionChange{Redirect: w.Header().Get("Location")}
	w.Header().Del("Location")
	httpjson.Write(w, http.StatusOK, next)
}

// headersOnly takes the headers of an answer and leaves the rest to its owner.
type headersOnly struct{ http.ResponseWriter }

func (headersOnly) WriteHeader(int)                {}
func (headersOnly) Write(body []byte) (int, error) { return len(body), nil }

// LogoutNotify ends the session because the person has signed out at the sign-in service,
// which loads this address in a hidden frame. The provider refuses one that was opened in
// another way, as by a link on a website, and then the login of the computer stays as well.
func (a *accountRoutes) LogoutNotify(w http.ResponseWriter, r *http.Request) {
	if a.provider == nil {
		w.WriteHeader(http.StatusOK) // there is no session to end
		return
	}
	answer := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
	a.provider.HandleLogoutNotify(answer, r)
	if answer.status == http.StatusOK {
		a.forgetLogin()
	}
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
func (a *accountRoutes) AuthMe(w http.ResponseWriter, r *http.Request) {
	if a.provider == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// What the sign-in service did not say is left out of the answer, and the
	// provider has logged why.
	me, _ := a.provider.BuildMe(w, r)
	if me == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.MarshalWrite(w, newSignedInAccount(me, a.provider.AuthURL()), jsonopt.Write)
}
