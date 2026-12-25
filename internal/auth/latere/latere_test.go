// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package latere_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/auth/latere"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// --- Test helpers ----------------------------------------------------------
//
// The jwtauth package's test helpers are package-internal. The bits we need
// (keypair, JWKS server, token signing) are small; inlining them keeps the
// test binary self-contained.

func genKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func rsaKid(pub *rsa.PublicKey) string {
	h := sha256.Sum256(pub.N.Bytes())
	return base64.RawURLEncoding.EncodeToString(h[:])[:8]
}

func b64(v any) string {
	b, _ := json.Marshal(v, jsonopt.Write)
	return base64.RawURLEncoding.EncodeToString(b)
}

func signToken(t *testing.T, key *rsa.PrivateKey, header, payload map[string]any) string {
	t.Helper()
	h := b64(header)
	p := b64(payload)
	input := h + "." + p
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func serveJWKS(t *testing.T, keys ...*rsa.PrivateKey) *httptest.Server {
	t.Helper()
	type jwk struct {
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		Alg string `json:"alg"`
		Use string `json:"use"`
		N   string `json:"n"`
		E   string `json:"e"`
	}
	var out struct {
		Keys []jwk `json:"keys"`
	}
	for _, k := range keys {
		out.Keys = append(out.Keys, jwk{
			Kty: "RSA",
			Kid: rsaKid(&k.PublicKey),
			Alg: "RS256",
			Use: "sig",
			N:   base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
		})
	}
	data, _ := json.Marshal(out, jsonopt.Write)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func defaultHeader(key *rsa.PrivateKey) map[string]any {
	return map[string]any{"alg": "RS256", "typ": "JWT", "kid": rsaKid(&key.PublicKey)}
}

func defaultPayload(expAt time.Time) map[string]any {
	return map[string]any{
		"sub":            "user-abc",
		"iss":            "https://auth.latere.ai",
		"aud":            "my-client",
		"exp":            float64(expAt.Unix()),
		"iat":            float64(time.Now().Unix()),
		"principal_type": "user",
		"email":          "alice@example.com",
		"org_id":         "org-1",
	}
}

// claimsCapture is a tiny HandlerFunc that records whether claims were in
// the context and exposes them for assertions.
type claimsCapture struct {
	seen *auth.Identity
	ok   bool
}

func (c *claimsCapture) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.seen, c.ok = auth.PrincipalFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
}

// --- BuildValidator --------------------------------------------------------

func TestBuildValidator_NilWhenAuthURLEmpty(t *testing.T) {
	if v := latere.BuildValidator(oidc.Config{}, "", "", ""); v != nil {
		t.Fatalf("BuildValidator(empty) = %v, want nil", v)
	}
}

func TestBuildValidator_UsesAuthURLDefaults(t *testing.T) {
	v := latere.BuildValidator(oidc.Config{AuthURL: "https://auth.example.com"}, "", "", "")
	if v == nil {
		t.Fatal("BuildValidator returned nil with valid AuthURL")
	}
}

// --- OptionalAuth ----------------------------------------------------------

func TestOptionalAuth_ValidTokenInjectsClaims(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	tok := signToken(t, key, defaultHeader(key), defaultPayload(time.Now().Add(time.Hour)))

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !capt.ok {
		t.Fatal("PrincipalFromContext returned !ok")
	}
	if capt.seen.Sub != "user-abc" {
		t.Errorf("claims.Sub = %q, want user-abc", capt.seen.Sub)
	}
	if capt.seen.OrgID != "org-1" {
		t.Errorf("claims.OrgID = %q, want org-1", capt.seen.OrgID)
	}
}

// What the core may ask about a caller is read from the claims of the service.
func TestOptionalAuth_SaysWhatTheCallerIs(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "", "")
	for name, tt := range map[string]struct {
		claims map[string]any
		want   auth.Identity
	}{
		"a person":                       {nil, auth.Identity{Sub: "user-abc", OrgID: "org-1"}},
		"an owner of the organization":   {map[string]any{"roles": []string{"owner"}}, auth.Identity{Sub: "user-abc", OrgID: "org-1"}},
		"an administrator":               {map[string]any{"roles": []string{"platform_admin", "member"}}, auth.Identity{Sub: "user-abc", OrgID: "org-1", Administrator: true}},
		"a program with its own account": {map[string]any{"principal_type": "service"}, auth.Identity{Sub: "user-abc", OrgID: "org-1", Service: true}},
	} {
		t.Run(name, func(t *testing.T) {
			payload := defaultPayload(time.Now().Add(time.Hour))
			maps.Copy(payload, tt.claims)
			capt := &claimsCapture{}
			r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
			r.Header.Set("Authorization", "Bearer "+signToken(t, key, defaultHeader(key), payload))
			latere.OptionalAuth(v, capt.handler()).ServeHTTP(httptest.NewRecorder(), r)
			if !capt.ok || *capt.seen != tt.want {
				t.Errorf("the caller is %+v, want %+v", capt.seen, tt.want)
			}
		})
	}
}

func TestOptionalAuth_ExpiredTokenPassesThroughAnonymous(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	tok := signToken(t, key, defaultHeader(key), defaultPayload(time.Now().Add(-time.Hour)))

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if capt.ok {
		t.Fatalf("expected no claims on expired token, got %+v", capt.seen)
	}
}

func TestOptionalAuth_AudienceMismatchPassesThroughAnonymous(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	payload := defaultPayload(time.Now().Add(time.Hour))
	payload["aud"] = "other-client"
	tok := signToken(t, key, defaultHeader(key), payload)

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (pass through)", w.Code)
	}
	if capt.ok {
		t.Fatalf("expected no claims on audience mismatch, got %+v", capt.seen)
	}
}

// TestOptionalAuth_IssuerAudienceRejected pins the audience contract: the
// auth server stamps the issuer (AuthURL) into every access token's aud, so
// a validator that admitted the issuer would admit a token minted for any
// other latere service. Only aud=ClientID is accepted.
func TestOptionalAuth_IssuerAudienceRejected(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, srv.URL, "")

	payload := defaultPayload(time.Now().Add(time.Hour))
	payload["iss"] = srv.URL
	payload["aud"] = srv.URL // issuer audience, NOT the client id
	tok := signToken(t, key, defaultHeader(key), payload)

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (pass through)", w.Code)
	}
	if capt.ok {
		t.Fatalf("issuer-audience token accepted; got claims %+v", capt.seen)
	}
}

// TestOptionalAuth_ClientAndIssuerAudienceAccepted covers the shape auth mints
// for a client registered for its own audience: aud=[issuer, client_id]. The
// client id entry is what admits the token.
func TestOptionalAuth_ClientAndIssuerAudienceAccepted(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, srv.URL, "")

	payload := defaultPayload(time.Now().Add(time.Hour))
	payload["iss"] = srv.URL
	payload["aud"] = []string{srv.URL, "my-client"}
	tok := signToken(t, key, defaultHeader(key), payload)

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if !capt.ok {
		t.Fatal("aud=[issuer, client_id] token rejected; PrincipalFromContext returned !ok")
	}
	if capt.seen.Sub != "user-abc" {
		t.Errorf("claims.Sub = %q, want user-abc", capt.seen.Sub)
	}
}

func TestOptionalAuth_MalformedHeaderPassesThrough(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer junk-not-a-jwt")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (pass through)", w.Code)
	}
	if capt.ok {
		t.Fatal("expected no claims on malformed token")
	}
}

func TestOptionalAuth_NoHeaderPassesThrough(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	capt := &claimsCapture{}
	h := latere.OptionalAuth(v, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if capt.ok {
		t.Fatal("expected no claims when no Authorization header")
	}
}

func TestOptionalAuth_NilValidatorIsIdentity(t *testing.T) {
	capt := &claimsCapture{}
	h := latere.OptionalAuth(nil, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	r.Header.Set("Authorization", "Bearer anything")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || capt.ok {
		t.Fatalf("nil validator should be identity; code=%d ok=%v", w.Code, capt.ok)
	}
}

// --- Auth (strict) ---------------------------------------------------------

func refuse(w http.ResponseWriter, _ *http.Request, cause error) {
	http.Error(w, cause.Error(), http.StatusUnauthorized)
}

func TestAuth_ValidToken200(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	tok := signToken(t, key, defaultHeader(key), defaultPayload(time.Now().Add(time.Hour)))

	capt := &claimsCapture{}
	h := latere.Auth(v, refuse, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/admin/rebuild-index", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !capt.ok || capt.seen.Sub != "user-abc" {
		t.Fatalf("expected claims.Sub = user-abc, got ok=%v seen=%+v", capt.ok, capt.seen)
	}
}

func TestAuth_MissingTokenReturns401(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	h := latere.Auth(v, refuse, (&claimsCapture{}).handler())
	r := httptest.NewRequest(http.MethodGet, "/api/admin/rebuild-index", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAuth_ExpiredTokenReturns401(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	tok := signToken(t, key, defaultHeader(key), defaultPayload(time.Now().Add(-time.Hour)))

	h := latere.Auth(v, refuse, (&claimsCapture{}).handler())
	r := httptest.NewRequest(http.MethodGet, "/api/admin/rebuild-index", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAuth_AudienceMismatchReturns401(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "")

	payload := defaultPayload(time.Now().Add(time.Hour))
	payload["aud"] = "other-client"
	tok := signToken(t, key, defaultHeader(key), payload)

	h := latere.Auth(v, refuse, (&claimsCapture{}).handler())
	r := httptest.NewRequest(http.MethodGet, "/api/admin/rebuild-index", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAuth_NilValidatorIsIdentity(t *testing.T) {
	capt := &claimsCapture{}
	h := latere.Auth(nil, refuse, capt.handler())
	r := httptest.NewRequest(http.MethodGet, "/api/admin/rebuild-index", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || capt.ok {
		t.Fatalf("nil validator should be identity; code=%d ok=%v", w.Code, capt.ok)
	}
}

// --- PrincipalFromContext --------------------------------------------------

func TestPrincipalFromContext_EmptyContextReturnsFalse(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, ok := auth.PrincipalFromContext(r.Context()); ok {
		t.Fatal("PrincipalFromContext on empty ctx should return (nil, false)")
	}
}

// The audience the validator accepts is configuration, AUTH_AUDIENCE, and
// defaults to the client id. A token minted for that audience is admitted; a
// token addressed to the issuer alone, which is what a login token is, and a
// token for the client id when another audience is configured, are not.
func TestBuildValidator_AcceptsOnlyTheConfiguredAudience(t *testing.T) {
	key := genKey(t)
	srv := serveJWKS(t, key)
	v := latere.BuildValidator(oidc.Config{AuthURL: srv.URL, ClientID: "my-client"}, srv.URL, "https://auth.latere.ai", "wf-api")

	for name, c := range map[string]struct {
		aud  any
		want bool
	}{
		"the configured audience":  {"wf-api", true},
		"the client id":            {"my-client", false},
		"the issuer alone (login)": {"https://auth.latere.ai", false},
	} {
		t.Run(name, func(t *testing.T) {
			payload := defaultPayload(time.Now().Add(time.Hour))
			payload["aud"] = c.aud
			tok := signToken(t, key, defaultHeader(key), payload)
			got := &claimsCapture{}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			latere.OptionalAuth(v, got.handler()).ServeHTTP(httptest.NewRecorder(), req)
			if got.ok != c.want {
				t.Fatalf("identity present = %v, want %v", got.ok, c.want)
			}
		})
	}
}
