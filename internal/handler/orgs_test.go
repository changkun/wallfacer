// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// fakeAuthClientWithSession extends the fakeAuthProvider used in other
// handler tests with a GetSession method so *Handler.AuthOrgs /
// PatchAuthMe can pull the access token. Narrow to what the tested
// code path needs.
type fakeAuthClientWithSession struct {
	fakeAuthProvider
	sess *oidc.Session
	err  error
}

func (f *fakeAuthClientWithSession) GetSession(_ *http.Request) (*oidc.Session, error) {
	return f.sess, f.err
}

// lastOrgsRequest captures the most recent request sent to the
// stubbed auth service so tests can assert on the Authorization
// header without wiring channels.
var lastOrgsRequest *http.Request

func stubOrgsHTTPCapture(t *testing.T, status int, body string) {
	t.Helper()
	lastOrgsRequest = nil
	original := httpGet
	httpGet = func(req *http.Request) (*http.Response, error) {
		lastOrgsRequest = req
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
		}, nil
	}
	t.Cleanup(func() { httpGet = original })
}

// TestAuthOrgs_SingleOrgReturns200 confirms a user with one org gets
// a 200 with a one-entry list (not 204). The frontend renders a
// static label in this case so the user sees which org their token
// is scoped to — visible confirmation that /api/auth/orgs is wired
// even for the common single-org case.
func TestAuthOrgs_SingleOrgReturns200(t *testing.T) {
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})

	stubOrgsHTTPCapture(t, http.StatusOK, `[{"id":"org-a","name":"Alice Inc","slug":"alice"}]`)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/orgs", nil)
	w := httptest.NewRecorder()
	h.AuthOrgs(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if lastOrgsRequest == nil {
		t.Fatal("auth service was never called")
	}
	if got := lastOrgsRequest.Header.Get("Authorization"); got != "Bearer tok" {
		t.Errorf("Authorization header = %q, want Bearer tok", got)
	}
}

// TestAuthOrgs_NoMembershipsReturns204 covers the genuine "nothing
// to render" case: the user has zero orgs.
func TestAuthOrgs_NoMembershipsReturns204(t *testing.T) {
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})

	stubOrgsHTTPCapture(t, http.StatusOK, `[]`)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/orgs", nil)
	w := httptest.NewRecorder()
	h.AuthOrgs(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
}

// TestAuthOrgs_MultiOrgReturns200 covers the happy path: more than one
// org produces a 200 with the full list + current_id from claims.
func TestAuthOrgs_MultiOrgReturns200(t *testing.T) {
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})

	stubOrgsHTTPCapture(t, http.StatusOK, `[{"id":"org-a","name":"Alice Inc"},{"id":"org-b","name":"Bob Corp"}]`)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/orgs", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), &authkit.Identity{Sub: "u1", OrgID: "org-b"}))
	w := httptest.NewRecorder()
	h.AuthOrgs(w, req)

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
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: nil, err: http.ErrNoCookie})

	req := httptest.NewRequest(http.MethodGet, "/api/auth/orgs", nil)
	w := httptest.NewRecorder()
	h.AuthOrgs(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
}

// TestAuthOrgs_LocalModeReturns204 covers the local-mode path: no auth
// client configured at all.
func TestAuthOrgs_LocalModeReturns204(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/orgs", nil)
	w := httptest.NewRecorder()
	h.AuthOrgs(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", w.Code)
	}
}

// TestPatchAuthMe_HappyPath covers the successful switch: valid
// target, member of that org, response contains the /login URL with
// org_id, session cookie is cleared.
func TestPatchAuthMe_HappyPath(t *testing.T) {
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})

	stubOrgsHTTPCapture(t, http.StatusOK, `[{"id":"org-a","name":"Alice Inc"},{"id":"org-b","name":"Bob Corp"}]`)

	body := bytes.NewBufferString(`{"org_id":"org-b"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/auth/me", body)
	w := httptest.NewRecorder()
	h.PatchAuthMe(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
	var got patchAuthMeResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.RedirectURL != "/login?org_id=org-b" {
		t.Errorf("redirect_url = %q, want /login?org_id=org-b", got.RedirectURL)
	}
	// The session cookie must have been cleared (Max-Age=0 or a past
	// expiry).
	cleared := false
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 || !c.Expires.IsZero() {
			cleared = true
			break
		}
	}
	if !cleared {
		t.Error("session cookie not cleared on switch")
	}
}

// TestPatchAuthMe_NonMemberReturns403 closes the attack/mistake
// case: switching to an org the user is not a member of returns 403
// instead of silently redirecting.
func TestPatchAuthMe_NonMemberReturns403(t *testing.T) {
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})

	stubOrgsHTTPCapture(t, http.StatusOK, `[{"id":"org-a","name":"Alice Inc"}]`)

	body := bytes.NewBufferString(`{"org_id":"org-evil"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/auth/me", body)
	w := httptest.NewRecorder()
	h.PatchAuthMe(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}

// TestPatchAuthMe_Unauthenticated401 covers the no-session case.
func TestPatchAuthMe_Unauthenticated401(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: nil, err: http.ErrNoCookie})

	body := bytes.NewBufferString(`{"org_id":"org-a"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/auth/me", body)
	w := httptest.NewRecorder()
	h.PatchAuthMe(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

// TestPatchAuthMe_EmptyOrgIDSwitchesToPersonal covers the
// switch-to-personal path: empty org_id is a valid request (not an
// error), clears the session cookie, and returns a redirect to
// /login?org_id= which the auth service reads as "clear
// active_org on this SSO session".
func TestPatchAuthMe_EmptyOrgIDSwitchesToPersonal(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})

	body := bytes.NewBufferString(`{"org_id":""}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/auth/me", body)
	w := httptest.NewRecorder()
	h.PatchAuthMe(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got patchAuthMeResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.RedirectURL != "/login?org_id=" {
		t.Errorf("redirect_url = %q, want /login?org_id=", got.RedirectURL)
	}
	// Session cookie must be cleared.
	cleared := false
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 || !c.Expires.IsZero() {
			cleared = true
			break
		}
	}
	if !cleared {
		t.Error("session cookie not cleared on switch-to-personal")
	}
}

// TestOrgSwitch_PlainHTTP_ClearsTheSessionTheBrowserHolds covers a local
// instance, which serves plain HTTP: there the client stores the session under
// the cookie name without the "__Host-" prefix, and the switch has to expire
// that cookie, not the prefixed default. A cookie jar stands in for the
// browser, so the assertion is on the session it still presents afterwards.
func TestOrgSwitch_PlainHTTP_ClearsTheSessionTheBrowserHolds(t *testing.T) {
	t.Parallel()
	endpoints := map[string]func(*Handler, http.ResponseWriter, *http.Request){
		"SwitchOrg":   (*Handler).SwitchOrg,
		"PatchAuthMe": (*Handler).PatchAuthMe,
	}
	origin, err := url.Parse("http://localhost:8080/")
	if err != nil {
		t.Fatal(err)
	}
	for name, endpoint := range endpoints {
		t.Run(name, func(t *testing.T) {
			client := oidc.New(oidc.Config{
				AuthURL:         "https://auth.latere.ai",
				ClientID:        "wallfacer",
				RedirectURL:     "http://localhost:8080/callback",
				CookieKey:       "0123456789abcdef0123456789abcdef",
				InsecureCookies: true,
			})
			if client == nil {
				t.Fatal("oidc.New returned nil for a public browser client")
			}
			h := newTestHandler(t)
			h.SetAuth(client)

			// The browser signs in: it holds the cookie the client set.
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			signIn := httptest.NewRecorder()
			if err := client.SetSession(signIn, &oidc.Session{
				// Not a JWT, so the handler's token refresh resolves no user
				// and makes no call to the issuer.
				AccessToken: "access-token",
				Expiry:      time.Now().Add(time.Hour),
				User:        oidc.User{Identity: authkit.Identity{Sub: "u-1", OrgID: "org-a"}},
			}); err != nil {
				t.Fatalf("set session: %v", err)
			}
			jar.SetCookies(origin, signIn.Result().Cookies())

			// An empty org_id is the switch to the personal context; it needs
			// no membership lookup at the issuer.
			req := httptest.NewRequest(http.MethodPost, "/api/me/switch-org", bytes.NewBufferString(`{"org_id":""}`))
			for _, c := range jar.Cookies(origin) {
				req.AddCookie(c)
			}
			if _, err := client.GetSession(req); err != nil {
				t.Fatalf("the browser holds no session before the switch: %v", err)
			}
			w := httptest.NewRecorder()
			endpoint(h, w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
			}
			jar.SetCookies(origin, w.Result().Cookies())

			after := httptest.NewRequest(http.MethodGet, "/api/me", nil)
			for _, c := range jar.Cookies(origin) {
				after.AddCookie(c)
			}
			if sess, err := client.GetSession(after); err == nil {
				t.Errorf("after the switch the browser still presents the session of %s in %s; Set-Cookie = %v",
					sess.User.Sub, sess.User.OrgID, w.Header().Values("Set-Cookie"))
			}
		})
	}
}

// TestOrgSwitch_RedirectSignInOff_KeepsSession covers both switch endpoints on
// an instance whose redirect URL does not lead back to it: the switch would
// end in a /login that cannot complete, so it is refused with the same error
// as /login and the session cookie is left in place.
func TestOrgSwitch_RedirectSignInOff_KeepsSession(t *testing.T) {
	t.Parallel()
	endpoints := map[string]func(*Handler, http.ResponseWriter, *http.Request){
		"SwitchOrg":   (*Handler).SwitchOrg,
		"PatchAuthMe": (*Handler).PatchAuthMe,
	}
	for name, endpoint := range endpoints {
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t)
			h.SetAuth(&fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}})
			h.SetRedirectSignInOff(map[string]any{"bound_port": 53211})

			req := httptest.NewRequest(http.MethodPost, "/api/me/switch-org", bytes.NewBufferString(`{"org_id":""}`))
			w := httptest.NewRecorder()
			endpoint(h, w, req)

			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503: %s", w.Code, w.Body.String())
			}
			var env httpjson.ErrorEnvelope
			if err := json.UnmarshalRead(w.Body, &env, jsonopt.Read); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if env.Error.Code != failRedirectSignInOff.code {
				t.Errorf("code = %q, want %q", env.Error.Code, failRedirectSignInOff.code)
			}
			if cookies := w.Result().Cookies(); len(cookies) != 0 {
				t.Errorf("Set-Cookie = %v, want the session left alone", cookies)
			}
		})
	}
}
