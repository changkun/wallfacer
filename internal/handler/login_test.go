// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// fakeAuthProvider is a sign-in at which me is signed in, or nobody. It embeds
// the interface without a value, so a test that reaches a method which is not
// written here fails.
type fakeAuthProvider struct {
	AuthProvider
	me         *oidc.Me
	loginCalls int
}

func (*fakeAuthProvider) AuthURL() string { return "https://auth.latere.ai" }

func (f *fakeAuthProvider) HandleLogin(w http.ResponseWriter, _ *http.Request) {
	f.loginCalls++
	w.WriteHeader(http.StatusFound)
}

func (f *fakeAuthProvider) BuildMe(http.ResponseWriter, *http.Request) (*oidc.Me, error) {
	return f.me, nil
}

// TestAuthMe_BuildMe_IncludesOrgs guards the account-menu contract: /api/me must
// serialize the org list (and principal_id) from BuildMe so the account menu
// can render the org switcher. Empty orgs was the "no orgs showing" bug after
// the stale-token fetch was replaced with BuildMe.
func TestAuthMe_BuildMe_IncludesOrgs(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	h.SetAuth(&fakeAuthProvider{me: &oidc.Me{
		Sub:     "u-1",
		Email:   "a@b.com",
		Name:    "Alice",
		OrgID:   "o1",
		OrgName: "Acme",
		Orgs: []oidc.OrgEntry{
			{ID: "o1", Name: "Acme", Owner: true},
			{ID: "o2", Name: "Beta"},
		},
	}})

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	w := httptest.NewRecorder()
	h.AuthMe(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", w.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["principal_id"] != "u-1" {
		t.Errorf("principal_id = %v, want u-1", got["principal_id"])
	}
	orgs, _ := got["orgs"].([]any)
	if len(orgs) != 2 {
		t.Fatalf("orgs = %v, want 2 entries", got["orgs"])
	}
	if got["org_id"] != "o1" {
		t.Errorf("org_id = %v, want o1", got["org_id"])
	}
}

// TestAuthMe_SaysEverythingTheSignInLibraryKnows holds the whole answer: every
// field of the library under its name, and the two that are added. It fails
// when a later version of the library says more, which is then passed on or left
// out on purpose.
func TestAuthMe_SaysEverythingTheSignInLibraryKnows(t *testing.T) {
	t.Parallel()
	for name, me := range map[string]*oidc.Me{
		"a member of organizations": {
			Sub: "u-1", Email: "a@b.com", Name: "Alice", AvatarURL: "https://cdn/a.png", Initials: "A", OrgID: "o1", OrgName: "Acme",
			Orgs: []oidc.OrgEntry{{ID: "o1", Name: "Acme", Slug: "acme", Owner: true}, {ID: "o2", Name: "Beta"}}, Roles: []string{"platform_admin"},
		},
		"a person without an organization":       {Sub: "u-1", Orgs: []oidc.OrgEntry{}, Roles: []string{}},
		"a person of whom only the token speaks": {Sub: "u-1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _ := newTestHandlerWithWorkspaces(t)
			h.SetAuth(&fakeAuthProvider{me: me})
			w := httptest.NewRecorder()
			h.AuthMe(w, httptest.NewRequest(http.MethodGet, "/api/me", nil))
			if kind, cache := w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"); w.Code != http.StatusOK || kind != "application/json" || cache != "no-store" {
				t.Errorf("GET /api/me = %d with the type %q and the caching %q, want 200, application/json and no-store", w.Code, kind, cache)
			}

			known, err := json.Marshal(me, jsonopt.Write)
			if err != nil {
				t.Fatal(err)
			}
			var got, want map[string]any
			if err := errors.Join(json.Unmarshal(w.Body.Bytes(), &got, jsonopt.Read), json.Unmarshal(known, &want, jsonopt.Read)); err != nil {
				t.Fatal(err)
			}
			want["principal_id"], want["auth_url"] = "u-1", "https://auth.latere.ai"
			if !reflect.DeepEqual(got, want) {
				t.Errorf("GET /api/me = %v, want %v", got, want)
			}
		})
	}
}

// TestAuthMe_WithoutTheOrganizations says who is signed in when the sign-in
// service does not tell their organizations, and that those are unknown.
func TestAuthMe_WithoutTheOrganizations(t *testing.T) {
	t.Parallel()
	b := signedInBrowser(t, newTestHandler(t), &signInService{status: http.StatusInternalServerError})
	w := b.send(b.h.AuthMe, b.request(http.MethodGet, "/api/me", ""))
	wantResponse(t, w, http.StatusOK, `"sub":"u-1"`)
	wantResponse(t, w, http.StatusOK, `"orgs":null`)
}

// TestAuthMe_NilClient_Returns204 confirms local mode silently reports no
// session rather than surfacing a 5xx that the UI would have to special-case.
func TestAuthMe_NilClient_Returns204(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	w := httptest.NewRecorder()
	h.AuthMe(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("code = %d; want 204", w.Code)
	}
}

// TestAuthMe_NoSession_Returns204 covers cloud mode with no cookie: the
// auth provider exists but the user hasn't signed in.
func TestAuthMe_NoSession_Returns204(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	h.SetAuth(&fakeAuthProvider{})

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	w := httptest.NewRecorder()
	h.AuthMe(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("code = %d; want 204", w.Code)
	}
}

// TestLogin_NilClient_Returns503 ensures a misconfigured deployment surfaces
// a clear 503 rather than an opaque panic or empty response.
func TestLogin_NilClient_Returns503(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	h.Login(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d; want 503", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, `"code":"sign_in_not_configured"`) {
		t.Errorf("body = %q; want the code sign_in_not_configured", body)
	}
}

// TestLogin_WithClient_Delegates verifies a configured provider's
// HandleLogin is invoked (indirectly confirms the nil-guard short-circuits
// only when intended).
func TestLogin_WithClient_Delegates(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	f := &fakeAuthProvider{}
	h.SetAuth(f)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	h.Login(w, req)
	if f.loginCalls != 1 {
		t.Errorf("loginCalls = %d; want 1", f.loginCalls)
	}
}

// TestLogin_RedirectSignInOff_AnswersErrorEnvelope covers an instance whose
// redirect URL does not lead back to it: /login must not hand the browser to
// the provider, and answers one code, the fixed user sentence, and the
// developer detail in its own field.
func TestLogin_RedirectSignInOff_AnswersErrorEnvelope(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	f := &fakeAuthProvider{}
	h.SetAuth(f)
	h.SetRedirectSignInOff(map[string]any{
		"redirect_url": "http://localhost:8080/callback",
		"bound_port":   53211,
	})

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	h.Login(w, req)

	if f.loginCalls != 0 {
		t.Errorf("loginCalls = %d; want 0, the provider must not start the flow", f.loginCalls)
	}
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d; want 503", w.Code)
	}
	var env httpjson.ErrorEnvelope
	if err := json.UnmarshalRead(w.Body, &env, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Error.Code != "redirect_sign_in_unavailable" {
		t.Errorf("code = %q; want redirect_sign_in_unavailable", env.Error.Code)
	}
	if env.Error.Message != failRedirectSignInOff.Message() {
		t.Errorf("message = %q; want the fixed sentence %q", env.Error.Message, failRedirectSignInOff.Message())
	}
	if got := env.Error.Details["redirect_url"]; got != "http://localhost:8080/callback" {
		t.Errorf("details.redirect_url = %v; want http://localhost:8080/callback", got)
	}
	if got := env.Error.Details["bound_port"]; got != float64(53211) {
		t.Errorf("details.bound_port = %v; want 53211", got)
	}
}

// TestRedirectSignInUnavailable_UserSentence holds the sentence to the user
// register: present, free of the addresses and ports that belong in the
// details, and the sentence the SPA shows for the same state, so the code
// reads the same on both surfaces.
func TestRedirectSignInUnavailable_UserSentence(t *testing.T) {
	t.Parallel()
	if failRedirectSignInOff.Message() == "" {
		t.Fatal("redirect_sign_in_unavailable has no user sentence")
	}
	for _, tell := range []string{"localhost", "://", "/login", "/callback", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9"} {
		if strings.Contains(failRedirectSignInOff.Message(), tell) {
			t.Errorf("user sentence %q carries %q, which belongs in the details", failRedirectSignInOff.Message(), tell)
		}
	}
	en, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "i18n", "en.ts"))
	if err != nil {
		t.Fatalf("read the SPA's English dictionary: %v", err)
	}
	if entry := "'auth.redirect_unavailable': '" + failRedirectSignInOff.Message() + "'"; !strings.Contains(string(en), entry) {
		t.Errorf("the SPA's English dictionary has no entry %s", entry)
	}
}

// TestLogin_PublicClient_RedirectsToAuthorize is the end-to-end guard for the
// default sign-in path: a real public (secret-less) client redirects /login to
// the auth service's /authorize with client_id=wallfacer and the loopback
// redirect_uri registered for that client. If either drifts, the auth service
// rejects the flow, which is exactly the "login doesn't work" failure.
func TestLogin_PublicClient_RedirectsToAuthorize(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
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
	h.SetAuth(client)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	h.Login(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", w.Code)
	}
	loc := w.Header().Get("Location")
	for _, want := range []string{
		"https://auth.latere.ai/authorize",
		"client_id=wallfacer",
		// redirect_uri=http://localhost:8080/callback, URL-encoded.
		"redirect_uri=http%3A%2F%2Flocalhost%3A8080%2Fcallback",
		"code_challenge=", // PKCE is mandatory for public clients
	} {
		if !strings.Contains(loc, want) {
			t.Errorf("Location %q missing %q", loc, want)
		}
	}
}

// TestLogoutNotify_ClearsCookie covers the front-channel logout path: the
// auth service broadcasts by loading /logout/notify in a hidden iframe, and
// we must clear the cookie even when the AuthProvider is nil (the cookie
// name and key derivation don't depend on provider state).
func TestLogoutNotify_ClearsCookie(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/logout/notify", nil)
	w := httptest.NewRecorder()
	h.LogoutNotify(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d; want 200", w.Code)
	}
	// oidc.ClearSession writes a Set-Cookie with MaxAge <= 0 to expire it.
	setCookie := w.Header().Get("Set-Cookie")
	if setCookie == "" {
		t.Fatal("expected Set-Cookie header clearing the session; got none")
	}
}

// TestLogout_NilClient_RedirectsHome keeps the endpoint safe to link to
// from the UI even before auth is configured.
func TestLogout_NilClient_RedirectsHome(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/logout", nil)
	w := httptest.NewRecorder()
	h.Logout(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("code = %d; want 302", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/" {
		t.Errorf("Location = %q; want /", loc)
	}
}

// TestGetConfig_CloudFlagFalse — no auth provider: response contains
// cloud=false and omits auth_url entirely (omitempty keeps the wire small
// for the common local-mode case).
func TestGetConfig_CloudFlagFalse(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	h.GetConfig(w, req)

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got, _ := resp["auth_enabled"].(bool); got {
		t.Errorf("auth_enabled = true; want false")
	}
	if _, present := resp["auth_url"]; present {
		t.Errorf("auth_url present in local-mode response; want omitted")
	}
}

// TestGetConfig_CloudFlagTrue — auth provider installed: cloud=true and
// auth_url echoes the provider's AuthURL().
func TestGetConfig_CloudFlagTrue(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	h.SetAuth(&fakeAuthProvider{})

	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	h.GetConfig(w, req)

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got, _ := resp["auth_enabled"].(bool); !got {
		t.Errorf("auth_enabled = false; want true")
	}
	if got, _ := resp["auth_url"].(string); got != "https://auth.latere.ai" {
		t.Errorf("auth_url = %q; want https://auth.latere.ai", got)
	}
}

// TestGetConfig_AuthRedirectEnabled covers the flag the SPA reads before it
// sends the browser to /login: true with a provider, false once the redirect
// sign-in is switched off, and false with no provider at all.
func TestGetConfig_AuthRedirectEnabled(t *testing.T) {
	t.Parallel()
	flag := func(t *testing.T, h *Board) bool {
		t.Helper()
		w := httptest.NewRecorder()
		h.GetConfig(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		var resp map[string]any
		if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
			t.Fatalf("decode: %v", err)
		}
		got, ok := resp["auth_redirect_enabled"].(bool)
		if !ok {
			t.Fatalf("auth_redirect_enabled = %v; want a boolean", resp["auth_redirect_enabled"])
		}
		return got
	}

	h, _ := newTestHandlerWithWorkspaces(t)
	if flag(t, h) {
		t.Error("auth_redirect_enabled = true with no provider; want false")
	}
	h.SetAuth(&fakeAuthProvider{})
	if !flag(t, h) {
		t.Error("auth_redirect_enabled = false with a provider; want true")
	}
	h.SetRedirectSignInOff(map[string]any{"bound_port": 53211})
	if flag(t, h) {
		t.Error("auth_redirect_enabled = true after SetRedirectSignInOff; want false")
	}
}
