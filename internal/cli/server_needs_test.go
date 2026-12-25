// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
)

// muxWithoutWorkspace returns the routes of a server that has sign-in but no
// workspace open.
func muxWithoutWorkspace(t *testing.T, cloudMode bool) *http.ServeMux {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(nil, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	h := handler.NewHandler(nil, r, dir, nil, nil)
	h.SetAuth(fakeAuthProvider{})
	return BuildMux(h, metrics.NewRegistry(), IndexViewData{}, testDocsFS(), nil, cloudMode)
}

// errorCode sends a request without a sign-in and returns the code of the
// failure it is answered with.
func errorCode(mux http.Handler, method, target string) string {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	var failure httpjson.ErrorEnvelope
	if json.Unmarshal(w.Body.Bytes(), &failure, jsonopt.Read) != nil {
		return ""
	}
	return failure.Error.Code
}

// TestBuildMux_WithoutWorkspaceOrAccount asks every route without a sign-in on
// a server that has no workspace open. The sign-in is asked for before the
// workspace, and only the routes named here answer without one.
func TestBuildMux_WithoutWorkspaceOrAccount(t *testing.T) {
	withoutWorkspace := []string{
		"GetConfig", "UpdateConfig", "GetEnvConfig", "UpdateEnvConfig", "TestSandbox",
		"BrowseWorkspaces", "PickFolder", "MkdirWorkspace", "RenameWorkspace",
		"ListWorkspaces", "CreateWorkspace", "UpdateWorkspace", "DeleteWorkspace", "ActivateWorkspace",
		"GitStatus", "GitStatusStream", "StreamTasks",
		"ListArtifacts", "ServeArtifact", "ListDocs", "GetDoc", "SearchDocs", "ServeDocAsset", "HandleTerminalWS",
	}
	withAccount := []string{"ListSpecComments", "SubmitSpecComment", "StreamSpecComments"}
	fill := strings.NewReplacer("{id}", "8d2b6f0e-6c0f-4a51-9d0a-3f2f7f0f7f01", "{path...}", "guide/images/board.png")
	for _, cloudMode := range []bool{false, true} {
		mux := muxWithoutWorkspace(t, cloudMode)
		for _, route := range apicontract.Routes {
			want := "no_workspace"
			switch {
			case slices.Contains(withoutWorkspace, route.Name):
				continue // asked below, without those that open a window
			case slices.Contains(withAccount, route.Name), cloudMode && route.Name == "SubmitFeedback":
				want = "sign_in_required"
			}
			if got := errorCode(mux, route.Method, fill.Replace(route.Pattern)); got != want {
				t.Errorf("cloud mode %t: %s fails with the code %q, want %q", cloudMode, route.Name, got, want)
			}
		}
		for _, target := range []string{
			"/api/config", "/api/env", "/api/workspaces", "/api/workspaces/browse", "/api/git/status", "/api/artifacts",
			"/artifact/none.html", "/api/docs-asset/guide/images/board.png", "/api/terminal/ws",
			"/api/docs", "/api/docs/guide/automation", "/api/docs-search?q=automation", "/metrics",
		} {
			got := errorCode(mux, http.MethodGet, target)
			if target == "/api/terminal/ws" && got == "terminal_unsupported" && runtime.GOOS == "windows" {
				continue
			}
			if got != "" {
				t.Errorf("cloud mode %t: GET %s fails with the code %q", cloudMode, target, got)
			}
		}
	}
}
