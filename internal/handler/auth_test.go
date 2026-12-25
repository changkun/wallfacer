// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/oauth"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func newAuthTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	storeDir, err := os.MkdirTemp("", "wallfacer-auth-test-*")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(storeDir) })
	t.Cleanup(s.WaitCompaction)

	ws := t.TempDir()
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}

	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:    envPath,
		Workspaces: []string{ws},
	})
	t.Cleanup(r.Shutdown)

	h := newHandler(t, s, r, t.TempDir(), []string{ws}, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/{provider}/start", h.StartOAuth)
	mux.HandleFunc("GET /api/auth/{provider}/status", h.OAuthStatus)
	mux.HandleFunc("POST /api/auth/{provider}/cancel", h.CancelOAuth)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	// The callback ports of the real providers are fixed, and another program or
	// test may hold them.
	providers := oauth.Providers()
	for i := range providers {
		providers[i].FixedPort = 0
	}
	h.oauthManager = oauth.NewManager(providers...)
	t.Cleanup(func() {
		for _, p := range providers {
			h.oauthManager.Cancel(p.Name)
		}
	})
	return srv
}

func TestStartOAuth_UnknownProvider(t *testing.T) {
	srv := newAuthTestServer(t)

	resp, err := http.Post(srv.URL+"/api/auth/llama/start", "", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d; want 404", resp.StatusCode)
	}
}

func TestStartOAuth_ReturnsAuthorizeURL(t *testing.T) {
	srv := newAuthTestServer(t)

	resp, err := http.Post(srv.URL+"/api/auth/claude/start", "", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d; want 200 (body: %s)", resp.StatusCode, body)
	}

	var result struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	if err := json.UnmarshalRead(resp.Body, &result, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.AuthorizeURL == "" {
		t.Error("authorize_url is empty")
	}
	if !strings.Contains(result.AuthorizeURL, "claude.ai") {
		t.Errorf("authorize_url = %q; want to contain 'claude.ai'", result.AuthorizeURL)
	}
}

func TestOAuthStatus_NoActiveFlow(t *testing.T) {
	srv := newAuthTestServer(t)

	resp, err := http.Get(srv.URL + "/api/auth/claude/status")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var status struct {
		State string `json:"state"`
	}
	if err := json.UnmarshalRead(resp.Body, &status, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if status.State != "error" {
		t.Errorf("state = %q; want 'error' (no active flow)", status.State)
	}
}

func TestCancelOAuth_NoActiveFlow(t *testing.T) {
	srv := newAuthTestServer(t)

	resp, err := http.Post(srv.URL+"/api/auth/claude/cancel", "", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d; want 204", resp.StatusCode)
	}
}

func TestStartOAuth_Integration(t *testing.T) {
	srv := newAuthTestServer(t)

	// Start flow.
	resp, err := http.Post(srv.URL+"/api/auth/codex/start", "", nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("start status = %d", resp.StatusCode)
	}

	// Check status — should be pending.
	resp, err = http.Get(srv.URL + "/api/auth/codex/status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var status struct {
		State string `json:"state"`
	}
	_ = json.UnmarshalRead(resp.Body, &status, jsonopt.Read)
	_ = resp.Body.Close()
	if status.State != "pending" {
		t.Errorf("state = %q; want 'pending'", status.State)
	}

	// Cancel.
	resp, err = http.Post(srv.URL+"/api/auth/codex/cancel", "", nil)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Errorf("cancel status = %d; want 204", resp.StatusCode)
	}

	// Status after cancel — should be error (no active flow).
	resp, err = http.Get(srv.URL + "/api/auth/codex/status")
	if err != nil {
		t.Fatalf("status after cancel: %v", err)
	}
	_ = json.UnmarshalRead(resp.Body, &status, jsonopt.Read)
	_ = resp.Body.Close()
	if status.State != "error" {
		t.Errorf("state after cancel = %q; want 'error'", status.State)
	}
}

func TestStartOAuth_PortInUse(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })
	claude := oauth.ClaudeProvider
	claude.FixedPort = taken.Addr().(*net.TCPAddr).Port
	h := &Handler{oauthManager: oauth.NewManager(claude)}
	r := httptest.NewRequest(http.MethodPost, "/api/auth/claude/start", nil)
	r.SetPathValue("provider", "claude")
	w := httptest.NewRecorder()
	h.StartOAuth(w, r)
	wantResponse(t, w, http.StatusConflict, "sign_in_port_in_use")
}
