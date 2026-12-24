// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/handler"
)

// upstream answers in place of the model provider and keeps the request.
type upstream struct {
	got  *http.Request
	body string
	err  error
}

func (u *upstream) RoundTrip(r *http.Request) (*http.Response, error) {
	u.got = r
	if u.err != nil {
		return nil, u.err
	}
	b, err := io.ReadAll(r.Body)
	u.body = string(b)
	return &http.Response{
		StatusCode: http.StatusTeapot,
		Header:     http.Header{"Content-Type": {"text/event-stream"}, "Request-Id": {"r-1"}},
		Body:       io.NopCloser(strings.NewReader("data: one\n\ndata: two\n\n")),
	}, err
}

// sandboxCaller returns a token of a sandbox and the check that accepts it.
func sandboxCaller(t *testing.T) (token string, p *handler.SandboxProxy) {
	t.Helper()
	const issuer = "https://auth.latere.ai"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	enc := base64.RawURLEncoding.EncodeToString
	jwks := toJSON(t, map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "kid": "k", "alg": "RS256", "use": "sig",
		"n": enc(key.N.Bytes()), "e": enc(big.NewInt(int64(key.E)).Bytes()),
	}}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, jwks) }))
	t.Cleanup(srv.Close)

	in := enc([]byte(`{"alg":"RS256","typ":"JWT","kid":"k"}`)) + "." + enc([]byte(toJSON(t, map[string]any{
		"sub": "user-42", "iss": issuer, "aud": "wallfacer-sandbox-proxy", "principal_type": "user",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "scp": []string{"llm:proxy"},
	})))
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	must(t, err)

	cfg := handler.SandboxProxyConfig{Enabled: true, AnthropicKey: "anthropic-key", OpenAIKey: "openai-key"}
	return in + "." + enc(sig), handler.NewSandboxProxy(cfg, auth.BuildValidator(oidc.Config{AuthURL: srv.URL}, srv.URL, issuer, ""))
}

// The provider gets the server's key and never the sandbox's token, and its
// answer is passed on as it is.
func TestSandboxProxy_ReplacesTheCredential(t *testing.T) {
	token, p := sandboxCaller(t)
	cases := []struct {
		path, url          string
		serve              http.HandlerFunc
		apiKey, authHeader string
	}{
		{"/internal/sandbox-proxy/llm/anthropic/v1/messages", "https://api.anthropic.com/v1/messages?beta=true", p.LLMAnthropic, "anthropic-key", ""},
		{"/internal/sandbox-proxy/llm/openai/v1/responses", "https://api.openai.com/v1/responses?beta=true", p.LLMOpenAI, "", "Bearer openai-key"},
	}
	for _, tc := range cases {
		t.Run(tc.url, func(t *testing.T) {
			u := &upstream{}
			p.Client = &http.Client{Transport: u}
			req := httptest.NewRequest(http.MethodPost, tc.path+"?beta=true", strings.NewReader(`{"model":"m"}`))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Anthropic-Version", "2023-06-01")
			req.Header.Set("Connection", "keep-alive")
			rec := httptest.NewRecorder()
			tc.serve(rec, req)

			wantReply(t, rec, http.StatusTeapot, "data: one\n\ndata: two\n\n")
			if rec.Header().Get("Request-Id") != "r-1" || rec.Header().Get("Content-Type") != "text/event-stream" {
				t.Errorf("answer headers = %v", rec.Header())
			}
			if got := u.got.URL.String(); got != tc.url {
				t.Errorf("forwarded to %s, want %s", got, tc.url)
			}
			if u.body != `{"model":"m"}` {
				t.Errorf("forwarded body = %q", u.body)
			}
			h := u.got.Header
			if h.Get("X-Api-Key") != tc.apiKey || h.Get("Authorization") != tc.authHeader {
				t.Errorf("credentials = %q %q, want %q %q", h.Get("X-Api-Key"), h.Get("Authorization"), tc.apiKey, tc.authHeader)
			}
			if h.Get("Anthropic-Version") != "2023-06-01" || h.Get("Connection") != "" {
				t.Errorf("forwarded headers = %v", h)
			}
		})
	}
}

func TestSandboxProxy_ProviderOutOfReach(t *testing.T) {
	token, p := sandboxCaller(t)
	p.Client = &http.Client{Transport: &upstream{err: errors.New("no route")}}
	req := httptest.NewRequest(http.MethodPost, "/internal/sandbox-proxy/llm/openai/v1/responses", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	p.LLMOpenAI(rec, req)
	wantReply(t, rec, http.StatusBadGateway, "no route")
}
