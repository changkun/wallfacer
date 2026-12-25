// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// TestOpenFolder_InvalidJSON verifies that OpenFolder returns a non-200 status
// when the request body is malformed JSON.
func TestOpenFolder_InvalidJSON(t *testing.T) {
	t.Parallel()
	mux := routes(edgeOver(t, t.TempDir()))
	req := httptest.NewRequest(http.MethodPost, workspacetest.Address+"/git/open-folder", strings.NewReader("{bad json"))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code == http.StatusOK {
		t.Errorf("expected non-200 for malformed JSON, got %d", w.Code)
	}
}

// TestOpenFolder_NotAllowedWorkspace verifies that OpenFolder returns 400 when
// the requested path is not a configured workspace.
func TestOpenFolder_NotAllowedWorkspace(t *testing.T) {
	t.Parallel()
	mux := routes(edgeOver(t, t.TempDir()))
	body := `{"path":"/tmp/not-a-registered-workspace"}`
	req := httptest.NewRequest(http.MethodPost, workspacetest.Address+"/git/open-folder", strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unregistered workspace, got %d", w.Code)
	}
}

// fileManagerLauncher returns the command OpenFolder runs on this platform. It
// skips the test on Windows, where the command is explorer.exe and a shell
// script on PATH cannot stand in for it.
func fileManagerLauncher(t *testing.T) string {
	t.Helper()
	switch runtime.GOOS {
	case "darwin":
		return "open"
	case "windows":
		t.Skip("OpenFolder runs explorer.exe on Windows, which a script on PATH cannot stand in for")
		return ""
	default:
		return "xdg-open"
	}
}

// TestOpenFolder_AllowedWorkspace verifies that OpenFolder hands a configured
// workspace to the platform's file manager launcher. PATH holds a stand-in
// launcher and nothing else, so the real one cannot run.
func TestOpenFolder_AllowedWorkspace(t *testing.T) {
	launcher := fileManagerLauncher(t)
	for _, field := range []string{"workspace", "path"} {
		t.Run(field, func(t *testing.T) {
			dir := t.TempDir()
			mux := routes(edgeOver(t, dir))
			bin := t.TempDir()
			marker := filepath.Join(bin, "called")
			script := "#!/bin/sh\necho \"$1\" > \"" + marker + "\"\n"
			if err := os.WriteFile(filepath.Join(bin, launcher), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)

			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, workspacetest.Address+"/git/open-folder", strings.NewReader(`{"`+field+`":"`+dir+`"}`)))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 for a configured workspace: %s", w.Code, w.Body.String())
			}
			got, err := os.ReadFile(marker)
			if err != nil {
				t.Fatalf("the launcher did not run: %v", err)
			}
			if strings.TrimSpace(string(got)) != dir {
				t.Errorf("the launcher got %q, want the workspace %q", strings.TrimSpace(string(got)), dir)
			}
		})
	}
}
