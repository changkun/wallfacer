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
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// muxWithoutFolder returns the routes of a server that has sign-in and a
// workspace of which only the history is left.
func muxWithoutFolder(t *testing.T, cloudMode bool) *http.ServeMux {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	h := newHandler(t, workspacetest.One(t, dir, s), r, dir)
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

// TestBuildMux_WithoutFolderOrAccount asks for what needs an account or a
// folder on a server that has neither, and for what needs none. The sign-in is
// asked for before the folder.
func TestBuildMux_WithoutFolderOrAccount(t *testing.T) {
	needs := map[string]string{
		"ListSpecComments": "sign_in_required", "SubmitSpecComment": "sign_in_required", "StreamSpecComments": "sign_in_required",
		"CreateTask": "no_workspace", "BatchCreateTasks": "no_workspace", "CreateRoutine": "no_workspace", "TriggerRoutine": "no_workspace",
		"SubmitFeedback": "no_workspace", "ResumeTask": "no_workspace", "SyncTask": "no_workspace", "TestTask": "no_workspace", "ReviewTask": "no_workspace",
	}
	fill := strings.NewReplacer(apicontract.InWorkspace, inWorkspace, "{id}", "8d2b6f0e-6c0f-4a51-9d0a-3f2f7f0f7f01")
	for _, cloudMode := range []bool{false, true} {
		mux := muxWithoutFolder(t, cloudMode)
		for _, route := range apicontract.Routes {
			want, needed := needs[route.Name]
			if !needed {
				continue
			}
			if cloudMode && route.Name == "SubmitFeedback" {
				want = "sign_in_required"
			}
			if got := errorCode(mux, route.Method, fill.Replace(route.Pattern)); got != want {
				t.Errorf("cloud mode %t: %s fails with the code %q, want %q", cloudMode, route.Name, got, want)
			}
		}
		for _, target := range []string{
			inWorkspace + "/tasks", inWorkspace + "/routines", inWorkspace + "/usage", "/api/config", "/api/env", "/api/workspaces", inWorkspace + "/git/status", inWorkspace + "/artifacts",
			"/artifact/none/none.html", "/api/docs-asset/guide/images/board.png", inWorkspace + "/terminal/ws",
			"/api/docs", "/api/docs/guide/automation", "/api/docs-search?q=automation", "/metrics",
		} {
			got := errorCode(mux, http.MethodGet, target)
			if target == inWorkspace+"/terminal/ws" && got == "terminal_unsupported" && runtime.GOOS == "windows" {
				continue
			}
			if got != "" {
				t.Errorf("cloud mode %t: GET %s fails with the code %q", cloudMode, target, got)
			}
		}
	}
}
