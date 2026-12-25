// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package oauth

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var testProvider = Provider{
	Name:         "test",
	AuthorizeURL: "https://example.com/authorize",
	TokenURL:     "", // overridden per test
	ClientID:     "test-client-id",
	Scopes:       []string{"read", "write"},
	TokenEnvKey:  "TEST_TOKEN",
}

func TestManager_StartVerifierError(t *testing.T) {
	old := randReader
	randReader = failReader{}
	defer func() { randReader = old }()

	m := NewManager(testProvider)
	_, err := m.Start(context.Background(), testProvider.Name)
	if err == nil {
		t.Fatal("expected error when verifier generation fails")
	}
	if !strings.Contains(err.Error(), "generate verifier") {
		t.Errorf("err = %v; want contains 'generate verifier'", err)
	}
}

// partialReader succeeds for the first n calls then fails.
type partialReader struct {
	remaining int
}

func (r *partialReader) Read(b []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, fmt.Errorf("rand failure")
	}
	r.remaining--
	return rand.Reader.Read(b)
}

func TestManager_StartStateError(t *testing.T) {
	// Allow verifier (1 call) but fail on state (2nd call).
	old := randReader
	randReader = &partialReader{remaining: 1}
	defer func() { randReader = old }()

	m := NewManager(testProvider)
	_, err := m.Start(context.Background(), testProvider.Name)
	if err == nil {
		t.Fatal("expected error when state generation fails")
	}
	if !strings.Contains(err.Error(), "generate state") {
		t.Errorf("err = %v; want contains 'generate state'", err)
	}
}

func TestManager_StartBuildsCorrectURL(t *testing.T) {
	m := NewManager(testProvider)
	defer m.Cancel("test")

	authURL, err := m.Start(context.Background(), testProvider.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}

	if u.Scheme != "https" || u.Host != "example.com" || u.Path != "/authorize" {
		t.Errorf("unexpected base URL: %s", authURL)
	}

	q := u.Query()
	if q.Get("client_id") != "test-client-id" {
		t.Errorf("client_id = %q", q.Get("client_id"))
	}
	if q.Get("response_type") != "code" {
		t.Errorf("response_type = %q", q.Get("response_type"))
	}
	if q.Get("code_challenge_method") != "S256" {
		t.Errorf("code_challenge_method = %q", q.Get("code_challenge_method"))
	}
	if q.Get("code_challenge") == "" {
		t.Error("code_challenge is empty")
	}
	if q.Get("state") == "" {
		t.Error("state is empty")
	}
	if q.Get("scope") != "read write" {
		t.Errorf("scope = %q; want 'read write'", q.Get("scope"))
	}
	if q.Get("redirect_uri") == "" {
		t.Error("redirect_uri is empty")
	}
}

func TestManager_StartCancelsPreviousFlow(t *testing.T) {
	m := NewManager(testProvider)

	_, err := m.Start(context.Background(), testProvider.Name)
	if err != nil {
		t.Fatalf("Start 1: %v", err)
	}

	// Start a second flow — should cancel the first.
	_, err = m.Start(context.Background(), testProvider.Name)
	if err != nil {
		t.Fatalf("Start 2: %v", err)
	}

	m.Cancel("test")
}

func TestManager_StatusPending(t *testing.T) {
	m := NewManager(testProvider)
	defer m.Cancel("test")

	_, err := m.Start(context.Background(), testProvider.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	status := m.Status("test")
	if status.State != FlowPending {
		t.Errorf("State = %q; want %q", status.State, FlowPending)
	}
}

func TestManager_StatusNoFlow(t *testing.T) {
	m := NewManager(testProvider)
	status := m.Status("nonexistent")
	if status.State != FlowError {
		t.Errorf("State = %q; want %q", status.State, FlowError)
	}
}

func TestManager_Cancel(t *testing.T) {
	m := NewManager(testProvider)

	_, err := m.Start(context.Background(), testProvider.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	m.Cancel("test")

	// After cancel, status should be error (no active flow).
	status := m.Status("test")
	if status.State != FlowError {
		t.Errorf("State = %q; want %q", status.State, FlowError)
	}
}

func TestExchangeToken(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("method = %q; want POST", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm: %v", err)
		}
		if r.FormValue("grant_type") != "authorization_code" {
			t.Errorf("grant_type = %q", r.FormValue("grant_type"))
		}
		if r.FormValue("code") != "test-code" {
			t.Errorf("code = %q", r.FormValue("code"))
		}
		if r.FormValue("code_verifier") != "test-verifier" {
			t.Errorf("code_verifier = %q", r.FormValue("code_verifier"))
		}
		if r.FormValue("client_id") != "test-client-id" {
			t.Errorf("client_id = %q", r.FormValue("client_id"))
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "tok_abc123"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	token, err := exchangeToken(context.Background(), http.DefaultClient, p, "test-code", "test-verifier", "http://localhost:9999/callback", "test-state")
	if err != nil {
		t.Fatalf("exchangeToken: %v", err)
	}
	if token != "tok_abc123" {
		t.Errorf("token = %q; want %q", token, "tok_abc123")
	}
}

func TestExchangeToken_ErrorResponse(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.MarshalWrite(w, map[string]string{"error": "invalid_grant"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	_, err := exchangeToken(context.Background(), http.DefaultClient, p, "bad-code", "verifier", "http://localhost:9999/callback", "state")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestManager_StartNoScopes(t *testing.T) {
	p := testProvider
	p.Scopes = nil
	m := NewManager(p)
	defer m.Cancel(p.Name)

	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	u, _ := url.Parse(authURL)
	if u.Query().Get("scope") != "" {
		t.Errorf("scope = %q; want empty for nil Scopes", u.Query().Get("scope"))
	}
}

func TestManager_StartCustomCallbackPath(t *testing.T) {
	p := testProvider
	p.CallbackPath = "/auth/callback"
	m := NewManager(p)
	defer m.Cancel(p.Name)

	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	u, _ := url.Parse(authURL)
	redirectURI := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirectURI)
	if ru.Path != "/auth/callback" {
		t.Errorf("redirect_uri path = %q; want /auth/callback", ru.Path)
	}
}

func TestManager_FlowOAuthError(t *testing.T) {
	p := testProvider
	p.TokenURL = "http://localhost:1/unused"

	m := NewManager(p)
	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	u, _ := url.Parse(authURL)
	redirectURI := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirectURI)

	// Send an error callback.
	callbackURL := fmt.Sprintf("http://127.0.0.1:%s/callback?error=access_denied&error_description=User+denied", ru.Port())
	resp, err := http.Get(callbackURL)
	if err != nil {
		t.Fatalf("callback GET: %v", err)
	}
	_ = resp.Body.Close()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for flow error")
		default:
		}
		status := m.Status(p.Name)
		if status.State == FlowError {
			if status.Error != "The provider refused it: User denied." {
				t.Errorf("error = %q; want the provider's reason", status.Error)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestManager_FlowStateMismatch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "tok"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	m := NewManager(p)
	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	u, _ := url.Parse(authURL)
	redirectURI := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirectURI)

	// Send callback with wrong state.
	callbackURL := fmt.Sprintf("http://127.0.0.1:%s/callback?code=auth-code&state=wrong-state", ru.Port())
	resp, err := http.Get(callbackURL)
	if err != nil {
		t.Fatalf("callback GET: %v", err)
	}
	_ = resp.Body.Close()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for state mismatch error")
		default:
		}
		status := m.Status(p.Name)
		if status.State == FlowError {
			if status.Error != "The answer belongs to another sign-in. Start again." {
				t.Errorf("error = %q; want that the answer belongs elsewhere", status.Error)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestManager_FlowTokenExchangeError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("server error"))
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	m := NewManager(p)
	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	u, _ := url.Parse(authURL)
	state := u.Query().Get("state")
	redirectURI := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirectURI)

	callbackURL := fmt.Sprintf("http://127.0.0.1:%s/callback?code=auth-code&state=%s", ru.Port(), state)
	resp, err := http.Get(callbackURL)
	if err != nil {
		t.Fatalf("callback GET: %v", err)
	}
	_ = resp.Body.Close()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for token exchange error")
		default:
		}
		status := m.Status(p.Name)
		if status.State == FlowError {
			if !strings.Contains(status.Error, "gave no token") {
				t.Errorf("error = %q; want contains that there is no token", status.Error)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestManager_FlowTokenWriterError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "tok"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	m := NewManager(p)
	m.TokenWriter = func(_, _ string) error {
		return fmt.Errorf("disk full")
	}

	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	u, _ := url.Parse(authURL)
	state := u.Query().Get("state")
	redirectURI := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirectURI)

	callbackURL := fmt.Sprintf("http://127.0.0.1:%s/callback?code=auth-code&state=%s", ru.Port(), state)
	resp, err := http.Get(callbackURL)
	if err != nil {
		t.Fatalf("callback GET: %v", err)
	}
	_ = resp.Body.Close()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for token writer error")
		default:
		}
		status := m.Status(p.Name)
		if status.State == FlowError {
			if !strings.Contains(status.Error, "could not be saved") {
				t.Errorf("error = %q; want contains that it was not saved", status.Error)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestExchangeToken_JSON(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("method = %q; want POST", r.Method)
		}
		ct := r.Header.Get("Content-Type")
		if ct != "application/json" {
			t.Errorf("Content-Type = %q; want application/json", ct)
		}

		var body map[string]string
		if err := json.UnmarshalRead(r.Body, &body, jsonopt.Read); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["grant_type"] != "authorization_code" {
			t.Errorf("grant_type = %q", body["grant_type"])
		}
		if body["code"] != "test-code" {
			t.Errorf("code = %q", body["code"])
		}
		if body["state"] != "test-state" {
			t.Errorf("state = %q", body["state"])
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "json-tok"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL
	p.JSONTokenReq = true

	token, err := exchangeToken(context.Background(), http.DefaultClient, p, "test-code", "test-verifier", "http://localhost:9999/callback", "test-state")
	if err != nil {
		t.Fatalf("exchangeToken: %v", err)
	}
	if token != "json-tok" {
		t.Errorf("token = %q; want %q", token, "json-tok")
	}
}

func TestExchangeToken_JSONEmptyState(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if err := json.UnmarshalRead(r.Body, &body, jsonopt.Read); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if _, ok := body["state"]; ok {
			t.Errorf("state should not be present when empty")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "tok"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL
	p.JSONTokenReq = true

	_, err := exchangeToken(context.Background(), http.DefaultClient, p, "code", "verifier", "http://localhost:9999/cb", "")
	if err != nil {
		t.Fatalf("exchangeToken: %v", err)
	}
}

func TestExchangeToken_APIKey(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"api_key": "sk-abc123"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	token, err := exchangeToken(context.Background(), http.DefaultClient, p, "code", "verifier", "http://localhost:9999/callback", "state")
	if err != nil {
		t.Fatalf("exchangeToken: %v", err)
	}
	if token != "sk-abc123" {
		t.Errorf("token = %q; want %q", token, "sk-abc123")
	}
}

func TestExchangeToken_NoToken(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"something_else": "value"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	_, err := exchangeToken(context.Background(), http.DefaultClient, p, "code", "verifier", "http://localhost:9999/callback", "state")
	if err == nil {
		t.Fatal("expected error for missing token")
	}
	if !strings.Contains(err.Error(), "no access_token or api_key") {
		t.Errorf("err = %v; want contains 'no access_token or api_key'", err)
	}
}

func TestExchangeToken_InvalidJSON(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("not json"))
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	_, err := exchangeToken(context.Background(), http.DefaultClient, p, "code", "verifier", "http://localhost:9999/callback", "state")
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if !strings.Contains(err.Error(), "parse token response") {
		t.Errorf("err = %v; want contains 'parse token response'", err)
	}
}

func TestExchangeToken_NetworkError(t *testing.T) {
	p := testProvider
	p.TokenURL = "http://127.0.0.1:1/token" // nothing listening

	_, err := exchangeToken(context.Background(), http.DefaultClient, p, "code", "verifier", "http://localhost:9999/callback", "state")
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
}

// TestExchangeToken_HungEndpointHonorsContext stands up a token endpoint that
// accepts the connection but never responds. Without a context deadline,
// client.Do blocks forever and leaks the flow goroutine. The test runs
// exchangeToken in a goroutine and reports failure (rather than hanging the
// suite) if it does not return promptly after the short deadline elapses.
func TestExchangeToken_HungEndpointHonorsContext(t *testing.T) {
	stop := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Block until the client gives up (its context deadline) or the
		// test tears down. Releasing on stop lets ts.Close() return.
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer ts.Close()
	defer close(stop)

	run := func(t *testing.T, jsonReq bool) {
		t.Helper()
		p := testProvider
		p.TokenURL = ts.URL
		p.JSONTokenReq = jsonReq

		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		type result struct {
			tok string
			err error
		}
		done := make(chan result, 1)
		go func() {
			tok, err := exchangeToken(ctx, http.DefaultClient, p, "code", "verifier", "http://localhost:9999/cb", "state")
			done <- result{tok, err}
		}()

		select {
		case res := <-done:
			if res.err == nil {
				t.Fatalf("exchangeToken returned nil error for hung endpoint; tok=%q", res.tok)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("exchangeToken did not return after context deadline (goroutine leak)")
		}
	}

	t.Run("form", func(t *testing.T) { run(t, false) })
	t.Run("json", func(t *testing.T) { run(t, true) })
}

// TestManager_StartNeedsItsPort holds that a taken port is told apart from
// other failures, and that a sign-in gives its port back when it is cancelled.
func TestManager_StartNeedsItsPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := testProvider
	p.FixedPort = ln.Addr().(*net.TCPAddr).Port
	m := NewManager(p)
	if _, err = m.Start(t.Context(), p.Name); !errors.Is(err, ErrNoPort) {
		t.Errorf("err = %v on a taken port, want ErrNoPort", err)
	}
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		m := NewManager(p)
		if _, err := m.Start(t.Context(), p.Name); err != nil {
			t.Fatalf("the port was not given back: %v", err)
		}
		m.Cancel(p.Name)
	}
}

func TestManager_StartUnknownProvider(t *testing.T) {
	if _, err := NewManager(testProvider).Start(t.Context(), "llama"); !errors.Is(err, ErrUnknownProvider) {
		t.Errorf("err = %v, want ErrUnknownProvider", err)
	}
}

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, fmt.Errorf("read error") }
func (errReadCloser) Close() error             { return nil }

func TestExchangeToken_ReadBodyError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	// Create a client with a transport that replaces the response body with one that errors.
	client := &http.Client{
		Transport: &bodyErrTransport{wrapped: http.DefaultTransport},
	}

	p := testProvider
	p.TokenURL = ts.URL

	_, err := exchangeToken(context.Background(), client, p, "code", "verifier", "http://localhost:9999/cb", "state")
	if err == nil {
		t.Fatal("expected error from body read failure")
	}
	if !strings.Contains(err.Error(), "read response") {
		t.Errorf("err = %v; want contains 'read response'", err)
	}
}

type bodyErrTransport struct {
	wrapped http.RoundTripper
}

func (t *bodyErrTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.wrapped.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	resp.Body = errReadCloser{}
	return resp, nil
}

func TestManager_FullFlow(t *testing.T) {
	// Mock token endpoint.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "full-flow-token"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	var writtenKey, writtenToken string
	m := NewManager(p)
	m.TokenWriter = func(envKey, token string) error {
		writtenKey = envKey
		writtenToken = token
		return nil
	}

	authURL, err := m.Start(context.Background(), p.Name)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Extract state and callback port from the authorize URL.
	u, _ := url.Parse(authURL)
	state := u.Query().Get("state")
	redirectURI := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirectURI)

	// Send the callback.
	callbackURL := fmt.Sprintf("http://127.0.0.1:%s/callback?code=auth-code-123&state=%s", ru.Port(), state)
	resp, err := http.Get(callbackURL)
	if err != nil {
		t.Fatalf("callback GET: %v", err)
	}
	_ = resp.Body.Close()

	// Poll until success or timeout.
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for flow success; last status: %+v", m.Status(p.Name))
		default:
		}
		status := m.Status(p.Name)
		if status.State == FlowSuccess {
			break
		}
		if status.State == FlowError {
			t.Fatalf("flow failed: %s", status.Error)
		}
		time.Sleep(50 * time.Millisecond)
	}

	if writtenKey != "TEST_TOKEN" {
		t.Errorf("writtenKey = %q; want %q", writtenKey, "TEST_TOKEN")
	}
	if writtenToken != "full-flow-token" {
		t.Errorf("writtenToken = %q; want %q", writtenToken, "full-flow-token")
	}
}

// TestManager_RunFlowCancelsContextOnSuccess verifies that runFlow releases the
// flow context on the success path. Before the fix runFlow returned on success
// without calling flow.cancel(), leaving the 5-minute WithTimeout timer armed
// until the next Start or an explicit Cancel.
func TestManager_RunFlowCancelsContextOnSuccess(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, map[string]string{"access_token": "tok"}, jsonopt.Write)
	}))
	defer ts.Close()

	p := testProvider
	p.TokenURL = ts.URL

	cb, err := NewCallbackServer(context.Background(), 0, "/callback")
	if err != nil {
		t.Fatalf("NewCallbackServer: %v", err)
	}

	const state = "success-state"
	canceled := make(chan struct{})
	flow := &Flow{
		provider: p,
		verifier: "verifier",
		state:    state,
		callback: cb,
		cancel:   func() { close(canceled) },
		status:   FlowStatus{State: FlowPending},
	}

	m := NewManager()
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/callback", cb.Port())
	go m.runFlow(context.Background(), flow, redirectURI)

	// Deliver a valid callback so the flow reaches FlowSuccess.
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/callback?code=auth-code&state=%s", cb.Port(), state))
	if err != nil {
		t.Fatalf("callback GET: %v", err)
	}
	_ = resp.Body.Close()

	select {
	case <-canceled:
		// runFlow released the context on success.
	case <-time.After(5 * time.Second):
		t.Fatal("flow.cancel was not called after the flow completed (timer leak)")
	}
}
