// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// proxyKeyAndJWKS returns an RSA key and a JWKS server exposing its
// public half, for building a real jwt.Validator in tests.
func proxyKeyAndJWKS(t *testing.T) (*rsa.PrivateKey, *httptest.Server) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks, _ := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"kid": proxyKid(key),
			"alg": "RS256",
			"use": "sig",
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}},
	}, jsonopt.Write)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	}))
	t.Cleanup(srv.Close)
	return key, srv
}

func proxyKid(key *rsa.PrivateKey) string {
	h := sha256.Sum256(key.N.Bytes())
	return base64.RawURLEncoding.EncodeToString(h[:])[:8]
}

// signProxyJWT mints a valid sandbox-sidecar JWT with the given aud
// and scopes.
func signProxyJWT(t *testing.T, key *rsa.PrivateKey, sub, aud string, scopes []string) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": proxyKid(key)}, jsonopt.Write)
	payload, _ := json.Marshal(map[string]any{
		"sub":            sub,
		"iss":            "https://auth.latere.ai",
		"aud":            aud,
		"exp":            float64(time.Now().Add(time.Hour).Unix()),
		"iat":            float64(time.Now().Unix()),
		"principal_type": "user",
		"scp":            scopes,
	}, jsonopt.Write)
	in := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func proxyValidator(t *testing.T, jwksURL string) *jwt.Validator {
	t.Helper()
	return latere.BuildValidator(oidc.Config{AuthURL: jwksURL}, jwksURL, "https://auth.latere.ai", "")
}

// proxyMux wires the routes of the proxy exactly as
// internal/edge/endpoints.go does, so tests exercise the same routing.
func proxyMux(p *SandboxProxy) *http.ServeMux {
	mux := http.NewServeMux()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		mux.HandleFunc(method+" /internal/sandbox-proxy/llm/anthropic/", p.LLMAnthropic)
		mux.HandleFunc(method+" /internal/sandbox-proxy/llm/openai/", p.LLMOpenAI)
	}
	return mux
}

func proxyRequest(t *testing.T, mux *http.ServeMux, method, path, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// A disabled proxy 503s on every route before any JWT logic runs.
func TestSandboxProxyDisabled503(t *testing.T) {
	t.Parallel()
	mux := proxyMux(NewSandboxProxy(SandboxProxyConfig{}, nil))
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages"},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/chat/completions"},
	} {
		rec := proxyRequest(t, mux, tc.method, tc.path, "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: status = %d, want 503", tc.method, tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "sandbox_proxy_disabled") {
			t.Errorf("%s %s: body = %q, want disabled message", tc.method, tc.path, rec.Body.String())
		}
	}
}

// Fail-closed regression: an ENABLED proxy with a nil validator must
// reject every route instead of treating requests as
// anonymous-but-authorized.
func TestSandboxProxyEnabledNilValidatorRejects(t *testing.T) {
	t.Parallel()
	cfg := SandboxProxyConfig{
		Enabled:      true,
		AnthropicKey: "sk-ant",
		OpenAIKey:    "sk-oai",
	}
	mux := proxyMux(NewSandboxProxy(cfg, nil))
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages"},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/chat/completions"},
	} {
		rec := proxyRequest(t, mux, tc.method, tc.path, "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: status = %d, want 503 (fail closed)", tc.method, tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "sandbox_proxy_without_sign_in") {
			t.Errorf("%s %s: body = %q, want validator-not-configured message", tc.method, tc.path, rec.Body.String())
		}
	}
}

// A valid JWT clears the auth gate on the LLM route: with no provider
// key configured the request fails AFTER requireClaims with the
// distinct provider-key 503, proving the JWT was accepted.
func TestSandboxProxyLLMValidJWTPassesAuthGate(t *testing.T) {
	t.Parallel()
	key, jwks := proxyKeyAndJWKS(t)
	cfg := SandboxProxyConfig{
		Enabled: true,
	}
	mux := proxyMux(NewSandboxProxy(cfg, proxyValidator(t, jwks.URL)))

	tok := signProxyJWT(t, key, "user-42", "wallfacer-sandbox-proxy", []string{"llm:proxy"})
	rec := proxyRequest(t, mux, http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages", tok)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 provider-key error (body %q)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "sandbox_proxy_without_key") {
		t.Errorf("body = %q, want provider-key message (JWT gate must have passed)", rec.Body.String())
	}
}

// TestSandboxProxyLLMEndpointAllowlist pins the reachable provider
// surface: only inference endpoints are forwarded with the org's key.
// Files, fine-tuning and every other path 404 after the JWT gate and
// before the provider-key check, so a valid sandbox token gains
// nothing beyond inference.
func TestSandboxProxyLLMEndpointAllowlist(t *testing.T) {
	t.Parallel()
	key, jwks := proxyKeyAndJWKS(t)
	cfg := SandboxProxyConfig{
		Enabled: true,
	}
	mux := proxyMux(NewSandboxProxy(cfg, proxyValidator(t, jwks.URL)))
	tok := signProxyJWT(t, key, "user-42", "wallfacer-sandbox-proxy", []string{"llm:proxy"})

	cases := []struct {
		method, path string
		wantCode     int
	}{
		// Allowed: the key is unset, so 503 proves the allowlist passed.
		{http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages", http.StatusServiceUnavailable},
		{http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages/count_tokens", http.StatusServiceUnavailable},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/chat/completions", http.StatusServiceUnavailable},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/responses", http.StatusServiceUnavailable},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/embeddings", http.StatusServiceUnavailable},
		{http.MethodGet, "/internal/sandbox-proxy/llm/openai/v1/models", http.StatusServiceUnavailable},
		// Refused.
		{http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/files", http.StatusNotFound},
		{http.MethodGet, "/internal/sandbox-proxy/llm/anthropic/v1/files", http.StatusNotFound},
		{http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages/batches", http.StatusNotFound},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/files", http.StatusNotFound},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/fine_tuning/jobs", http.StatusNotFound},
		{http.MethodGet, "/internal/sandbox-proxy/llm/openai/v1/fine_tuning/jobs", http.StatusNotFound},
		{http.MethodDelete, "/internal/sandbox-proxy/llm/openai/v1/models", http.StatusMethodNotAllowed},
		{http.MethodGet, "/internal/sandbox-proxy/llm/openai/v1/chat/completions", http.StatusNotFound},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/chat/completions/", http.StatusNotFound},
		{http.MethodPost, "/internal/sandbox-proxy/llm/openai/", http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := proxyRequest(t, mux, tc.method, tc.path, tok)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tc.wantCode, rec.Body.String())
			}
			if tc.wantCode == http.StatusNotFound && !strings.Contains(rec.Body.String(), "sandbox_proxy_endpoint_unknown") {
				t.Errorf("body = %q, want allowlist refusal", rec.Body.String())
			}
		})
	}
}

// Rejection matrix through the real validator: missing bearer,
// garbage token, wrong audience, wrong scope.
func TestSandboxProxyRejections(t *testing.T) {
	t.Parallel()
	key, jwks := proxyKeyAndJWKS(t)
	cfg := SandboxProxyConfig{
		Enabled:      true,
		AnthropicKey: "sk-ant",
	}
	mux := proxyMux(NewSandboxProxy(cfg, proxyValidator(t, jwks.URL)))

	cases := []struct {
		name     string
		bearer   string
		wantCode int
		wantBody string
	}{
		{"missing bearer", "", http.StatusUnauthorized, "sandbox_proxy_token_invalid"},
		{"garbage token", "not-a-jwt", http.StatusUnauthorized, "sandbox_proxy_token_invalid"},
		{
			"wrong audience",
			signProxyJWT(t, key, "user-42", "some-other-service", []string{"llm:proxy"}),
			http.StatusForbidden, "the audience is another",
		},
		{
			"wrong scope",
			signProxyJWT(t, key, "user-42", "wallfacer-sandbox-proxy", []string{"read:files"}),
			http.StatusForbidden, "the scope llm:proxy is missing",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := proxyRequest(t, mux, http.MethodPost, "/internal/sandbox-proxy/llm/anthropic/v1/messages", tc.bearer)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tc.wantCode, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("body = %q, want %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}
