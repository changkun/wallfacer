// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// fakeAuthProvider satisfies the handler.AuthProvider interface well
// enough to flip h.HasAuth() to true. The individual method bodies are
// never called by the routes exercised here; they exist only to
// satisfy the interface.
type fakeAuthProvider struct{}

func (fakeAuthProvider) HandleLogin(http.ResponseWriter, *http.Request)        {}
func (fakeAuthProvider) HandleCallback(http.ResponseWriter, *http.Request)     {}
func (fakeAuthProvider) HandleLogout(http.ResponseWriter, *http.Request)       {}
func (fakeAuthProvider) HandleLogoutNotify(http.ResponseWriter, *http.Request) {}
func (fakeAuthProvider) UserFromRequest(http.ResponseWriter, *http.Request) *oidc.User {
	return nil
}
func (fakeAuthProvider) AuthURL() string { return "https://auth.latere.ai" }

// newSuperadminMuxHandler builds the Handler + BuildMux combo used
// by the three tests below. apiKey is always empty (no static-key
// gate); cloud toggles whether SetAuth is called (enabling cloud mode
// + superadmin enforcement on /api/admin/*).
func newSuperadminMuxHandler(t *testing.T, cloud bool) http.Handler {
	t.Helper()
	workdir := t.TempDir()
	s, err := storetest.NewFileStore(t, workdir+"/data")
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	t.Cleanup(s.Close)
	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:      workdir + "/.env",
		WorktreesDir: workdir + "/worktrees",
		Workspaces:   []string{workdir},
	})
	h := handler.NewHandler(s, r, workdir, []string{workdir}, nil)
	if cloud {
		h.SetAuth(fakeAuthProvider{})
	}
	reg := metrics.NewRegistry()
	return BuildMux(h, reg, IndexViewData{}, testFS(t), nil, false)
}

// TestAdminRebuildIndex_CloudSuperadmin200 mirrors the spec: cloud
// mode + superadmin claim in context reaches the handler, which
// returns a non-error status.
func TestAdminRebuildIndex_CloudSuperadmin200(t *testing.T) {
	mux := newSuperadminMuxHandler(t, true)
	req := httptest.NewRequest(http.MethodPost, "/api/admin/rebuild-index", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), &authkit.Identity{Sub: "root", Roles: []string{authkit.RolePlatformAdmin}}))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
}

// TestAdminRebuildIndex_Refused asks for the rebuild without an account and with
// one that administers nothing.
func TestAdminRebuildIndex_Refused(t *testing.T) {
	mux := newSuperadminMuxHandler(t, true)
	for _, tt := range []struct {
		name   string
		id     *authkit.Identity
		status int
		code   string
	}{
		{"nobody", nil, http.StatusUnauthorized, "sign_in_required"},
		{"alice", &authkit.Identity{Sub: "alice"}, http.StatusForbidden, "administrator_required"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/rebuild-index", nil)
		if tt.id != nil {
			req = req.WithContext(auth.WithIdentity(req.Context(), tt.id))
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		var got httpjson.ErrorEnvelope
		if err := json.Unmarshal(w.Body.Bytes(), &got, jsonopt.Read); err != nil || w.Code != tt.status || got.Error.Code != tt.code || got.Error.Message == "" {
			t.Errorf("%s: %d %s, want %d with the code %s", tt.name, w.Code, w.Body, tt.status, tt.code)
		}
	}
}

// TestAdminRebuildIndex_LocalMode200 confirms local mode is untouched:
// no claims, no wrapper, handler still reachable. This is today's
// behavior and the spec requires it.
func TestAdminRebuildIndex_LocalMode200(t *testing.T) {
	mux := newSuperadminMuxHandler(t, false)
	req := httptest.NewRequest(http.MethodPost, "/api/admin/rebuild-index", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
}
