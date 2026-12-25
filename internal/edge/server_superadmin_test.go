// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// newSuperadminMuxHandler returns the routes for the tests below. withSignIn
// gives the server a sign-in, without which nobody can be told apart and the
// rebuild asks for no administrator.
func newSuperadminMuxHandler(t *testing.T, withSignIn bool) http.Handler {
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
	h := newHandler(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	e := New(h, calendar.NewBook(t.TempDir()))
	if withSignIn {
		e.account.provider = &fakeAuthProvider{}
	}
	return e.Routes(reg, IndexViewData{}, testFS(t), nil)
}

// TestAdminRebuildIndex_Administrator lets an administrator of the
// platform rebuild the index.
func TestAdminRebuildIndex_Administrator(t *testing.T) {
	mux := newSuperadminMuxHandler(t, true)
	req := httptest.NewRequest(http.MethodPost, "/api/o/personal/w/"+workspacetest.ID+"/rebuild-index", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), &auth.Identity{Sub: "root", Administrator: true}))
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
		id     *auth.Identity
		status int
		code   string
	}{
		{"nobody", nil, http.StatusUnauthorized, "sign_in_required"},
		{"alice", &auth.Identity{Sub: "alice"}, http.StatusForbidden, "administrator_required"},
	} {
		req := httptest.NewRequest(http.MethodPost, workspacetest.Address+"/rebuild-index", nil)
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
	req := httptest.NewRequest(http.MethodPost, workspacetest.Address+"/rebuild-index", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
}
