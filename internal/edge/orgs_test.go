// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/oteltest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// signInService is a sign-in service that knows one person. It accepts only the
// access token it has for them, and gives that token for the refresh token
// "refresh". It does not tell their profile, which no test here needs.
type signInService struct {
	status int    // of the answer about the organizations, 200 when it is zero
	orgs   string // the answer about the organizations
	token  string
}

func (s *signInService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/token" && r.FormValue("refresh_token") == "refresh":
		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":3600}`, s.token)
	case r.Header.Get("Authorization") != "Bearer "+s.token:
		w.WriteHeader(http.StatusUnauthorized)
	case r.URL.Path == "/me/orgs":
		w.WriteHeader(cmp.Or(s.status, http.StatusOK))
		_, _ = io.WriteString(w, s.orgs)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// browser is where a person uses a server, which signs in over plain HTTP
// as a local one does. It keeps the cookies as the server sets and clears them.
type browser struct {
	t       *testing.T
	routes  *accountRoutes
	jar     *cookiejar.Jar
	client  *oidc.Client
	service *oteltest.Server
}

var browserOrigin = &url.URL{Scheme: "http", Host: "localhost:8080", Path: "/"}

// openBrowser has the server sign in at the service and returns a browser in which nobody
// is signed in yet.
func openBrowser(t *testing.T, a *accountRoutes, service *signInService) *browser {
	t.Helper()
	service.token = fakeJWT(t, "u-1", "a@b.com", time.Now().Add(time.Hour))
	server := oteltest.NewServer(t, service)
	client := oidc.New(oidc.Config{
		AuthURL:         server.URL,
		ClientID:        "wallfacer",
		RedirectURL:     browserOrigin.String() + "callback",
		CookieKey:       "0123456789abcdef0123456789abcdef",
		InsecureCookies: true,
	})
	a.provider = client
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, routes: a, jar: jar, client: client, service: server}
}

// signedInBrowser is openBrowser with the person signed in.
func signedInBrowser(t *testing.T, a *accountRoutes, service *signInService) *browser {
	t.Helper()
	b := openBrowser(t, a, service)
	b.keep(&oidc.Session{AccessToken: service.token, RefreshToken: "refresh", Expiry: time.Now().Add(time.Hour)})
	return b
}

// keep puts the cookie of a session into the browser.
func (b *browser) keep(session *oidc.Session) {
	b.t.Helper()
	w := httptest.NewRecorder()
	if err := b.client.SetSession(w, session); err != nil {
		b.t.Fatal(err)
	}
	b.jar.SetCookies(browserOrigin, w.Result().Cookies())
	if !b.signedIn() {
		b.t.Fatal("the browser does not hold the session it was given")
	}
}

func (b *browser) request(method, target, body string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, c := range b.jar.Cookies(browserOrigin) {
		r.AddCookie(c)
	}
	return r
}

func (b *browser) send(serve http.HandlerFunc, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	serve(w, r)
	b.jar.SetCookies(browserOrigin, w.Result().Cookies())
	return w
}

// signedIn reports whether the browser would present a session.
func (b *browser) signedIn() bool {
	_, err := b.client.GetSession(b.request(http.MethodGet, "/", ""))
	return err == nil
}

func (b *browser) getOrgs() *httptest.ResponseRecorder {
	return b.send(b.routes.AuthOrgs, b.request(http.MethodGet, "/api/auth/orgs", ""))
}

func (b *browser) switchOrg(orgID string) *httptest.ResponseRecorder {
	return b.send(b.routes.PatchAuthMe, b.request(http.MethodPatch, "/api/auth/me", `{"org_id":"`+orgID+`"}`))
}

// TestAuthOrgs_SingleOrgReturns200 confirms a user with one org gets
// a 200 with a one-entry list (not 204). The frontend renders a
// static label in this case so the user sees which org their token
// is scoped to — visible confirmation that /api/auth/orgs is wired
// even for the common single-org case.
func TestAuthOrgs_SingleOrgReturns200(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc","slug":"alice","owner":true}]`})

	wantResponse(t, b.getOrgs(), http.StatusOK, `{"orgs":[{"id":"org-a","name":"Alice Inc","slug":"alice"}],"current_id":""}`)
}

// TestAuthOrgs_NothingToShowReturns204 covers a person without organizations and
// a list that the sign-in service does not give.
func TestAuthOrgs_NothingToShowReturns204(t *testing.T) {
	t.Parallel()
	for name, service := range map[string]*signInService{
		"no organizations":  {orgs: `[]`},
		"the service fails": {status: http.StatusInternalServerError, orgs: "down"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wantResponse(t, signedInBrowser(t, &accountRoutes{}, service).getOrgs(), http.StatusNoContent, "")
		})
	}
}

// TestAuthOrgs_MultiOrgReturns200 covers the happy path: more than one
// org produces a 200 with the full list + current_id from claims.
func TestAuthOrgs_MultiOrgReturns200(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"},{"id":"org-b","name":"Bob Corp"}]`})

	req := b.request(http.MethodGet, "/api/auth/orgs", "")
	w := b.send(b.routes.AuthOrgs, req.WithContext(auth.WithIdentity(req.Context(), &auth.Identity{Sub: "u1", OrgID: "org-b"})))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
	var got orgsResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Orgs) != 2 {
		t.Fatalf("orgs len = %d, want 2", len(got.Orgs))
	}
	if got.CurrentID != "org-b" {
		t.Errorf("current_id = %q, want org-b", got.CurrentID)
	}
}

// TestAuthOrgs_NoSessionReturns204 covers the unauthenticated branch:
// no session cookie means no access token to forward, so we match
// /api/auth/me's 204-for-anonymous behavior.
func TestAuthOrgs_NoSessionReturns204(t *testing.T) {
	t.Parallel()
	b := openBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"}]`})

	wantResponse(t, b.getOrgs(), http.StatusNoContent, "")
}

// TestOrgs_WithASessionThatRanOut covers a person who comes back after the access
// token has expired. It is renewed for the request, which goes on with the new
// one.
func TestOrgs_WithASessionThatRanOut(t *testing.T) {
	t.Parallel()
	service := &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"}]`}
	b := openBrowser(t, &accountRoutes{}, service)
	ranOut := &oidc.Session{AccessToken: "old", RefreshToken: "refresh", Expiry: time.Now().Add(-time.Hour)}

	b.keep(ranOut)
	wantResponse(t, b.getOrgs(), http.StatusOK, `"id":"org-a"`)
	b.keep(ranOut)
	wantResponse(t, b.switchOrg("org-a"), http.StatusOK, `{"redirect_url":"/login?org_id=org-a"}`)
	if b.signedIn() {
		t.Error("the renewed session was left in the browser")
	}

	b.keep(&oidc.Session{AccessToken: "old", RefreshToken: "revoked", Expiry: time.Now().Add(-time.Hour)})
	wantResponse(t, b.switchOrg("org-a"), http.StatusUnauthorized, `"code":"sign_in_required"`)
}

// TestAuthOrgs_LocalModeReturns204 covers the local-mode path: no auth
// client configured at all.
func TestAuthOrgs_LocalModeReturns204(t *testing.T) {
	t.Parallel()
	a := &accountRoutes{}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/orgs", nil)
	w := httptest.NewRecorder()
	a.AuthOrgs(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
}

// TestPatchAuthMe_HappyPath covers the successful switch: valid
// target, member of that org, response contains the /login URL with
// org_id, session cookie is cleared.
func TestPatchAuthMe_HappyPath(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"},{"id":"org-b","name":"Bob Corp"}]`})

	wantResponse(t, b.switchOrg("org-b"), http.StatusOK, `{"redirect_url":"/login?org_id=org-b"}`)
	if b.signedIn() {
		t.Error("session cookie not cleared on switch")
	}
}

// TestPatchAuthMe_NonMemberReturns403 closes the attack/mistake
// case: switching to an org the user is not a member of returns 403
// instead of silently redirecting.
func TestPatchAuthMe_NonMemberReturns403(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"}]`})

	wantResponse(t, b.switchOrg("org-evil"), http.StatusForbidden, `"code":"organization_not_member"`)
	if !b.signedIn() {
		t.Error("the refused switch signed the person out")
	}
}

// TestPatchAuthMe_Unauthenticated401 covers the no-session case.
func TestPatchAuthMe_Unauthenticated401(t *testing.T) {
	t.Parallel()
	b := openBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"}]`})

	wantResponse(t, b.switchOrg("org-a"), http.StatusUnauthorized, `"code":"sign_in_required"`)
}

// TestPatchAuthMe_EmptyOrgIDSwitchesToPersonal covers the
// switch-to-personal path: empty org_id is a valid request (not an
// error), clears the session cookie, and returns a redirect to
// /login?org_id= which the auth service reads as "clear
// active_org on this SSO session".
func TestPatchAuthMe_EmptyOrgIDSwitchesToPersonal(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{orgs: `[]`})

	wantResponse(t, b.switchOrg(""), http.StatusOK, `{"redirect_url":"/login?org_id="}`)
	if b.signedIn() {
		t.Error("session cookie not cleared on switch-to-personal")
	}
}

// TestSwitchOrg_EndsTheSession covers the address that the console uses. The
// client keeps the session of a plain HTTP server under a cookie name without
// the "__Host-" prefix, and it is that cookie which has to go.
func TestSwitchOrg_EndsTheSession(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{orgs: `[{"id":"org-a","name":"Alice Inc"}]`})

	w := b.send(b.routes.SwitchOrg, b.request(http.MethodPost, "/api/me/switch-org", `{"org_id":"org-a"}`))
	wantResponse(t, w, http.StatusOK, `{"redirect":"/login?org_id=org-a"}`)
	if b.signedIn() {
		t.Errorf("after the switch the browser still presents its session; Set-Cookie = %v", w.Header().Values("Set-Cookie"))
	}
}

// TestOrgSwitch_RedirectSignInOff_KeepsSession covers both switch endpoints on
// an instance whose redirect URL does not lead back to it: the switch would
// end in a /login that cannot complete, so it is refused with the same error
// as /login and the session cookie is left in place.
func TestOrgSwitch_RedirectSignInOff_KeepsSession(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, &accountRoutes{}, &signInService{})
	b.routes.strayRedirect = map[string]any{"bound_port": 53211}
	for name, endpoint := range map[string]http.HandlerFunc{"SwitchOrg": b.routes.SwitchOrg, "PatchAuthMe": b.routes.PatchAuthMe} {
		w := b.send(endpoint, b.request(http.MethodPost, "/api/me/switch-org", `{"org_id":""}`))
		wantResponse(t, w, http.StatusServiceUnavailable, `"code":"redirect_sign_in_unavailable"`)
		if cookies := w.Result().Cookies(); len(cookies) != 0 {
			t.Errorf("%s: Set-Cookie = %v, want the session left alone", name, cookies)
		}
	}
}

// TestHostRoute_SwitchOrgFailures keeps the person signed in when the switch
// cannot be made.
func TestHostRoute_SwitchOrgFailures(t *testing.T) {
	t.Parallel()
	const target, body = "/api/me/switch-org", `{"org_id":"org-a"}`
	a := &accountRoutes{}
	wantResponse(t, callRoute(t, a.SwitchOrg, http.MethodPost, target, body), http.StatusServiceUnavailable, "sign_in_not_configured")

	service := &signInService{}
	b := signedInBrowser(t, a, service)
	switchOrg := func(body string) *httptest.ResponseRecorder {
		return b.send(a.SwitchOrg, b.request(http.MethodPost, target, body))
	}
	wantResponse(t, switchOrg("{"), http.StatusBadRequest, "invalid_body")

	for _, tc := range []struct {
		name   string
		answer func()
		status int
		code   string
	}{
		{"the auth service fails", func() { service.status, service.orgs = http.StatusInternalServerError, "down" }, http.StatusBadGateway, "organizations_unavailable"},
		{"the auth service sends junk", func() { service.status, service.orgs = http.StatusOK, "<html>" }, http.StatusBadGateway, "organizations_unavailable"},
		{"the organization is not ours", func() { service.orgs = `[{"id":"org-b"}]` }, http.StatusForbidden, "organization_not_member"},
		{"the auth service is unreachable", b.service.Close, http.StatusBadGateway, "organizations_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.answer()
			rec := switchOrg(body)
			wantResponse(t, rec, tc.status, tc.code)
			if cookies := rec.Result().Cookies(); len(cookies) != 0 {
				t.Errorf("the failed switch set cookies %v", cookies)
			}
		})
	}
}
