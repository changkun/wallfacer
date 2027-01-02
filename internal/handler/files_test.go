// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// newTestHandlerWithTwoWorkspaces creates a Handler with two separate temp-dir
// workspaces so that multi-workspace behavior can be exercised.
func newTestHandlerWithTwoWorkspaces(t *testing.T) (*Board, string, string) {
	t.Helper()
	ws1 := t.TempDir()
	ws2 := t.TempDir()
	configDir := t.TempDir()

	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		WorktreesDir: t.TempDir(),
		EnvFile:      envPath,
		Workspaces:   []string{ws1, ws2},
	})
	t.Cleanup(r.Shutdown)
	h := newHandler(t, s, r, configDir, []string{ws1, ws2}, nil)
	return h, ws1, ws2
}

// TestGetFiles_FolderThatIsALink lists the files behind a link, which a person can have chosen as the
// folder of a workspace.
func TestGetFiles_FolderThatIsALink(t *testing.T) {
	t.Parallel()
	h, folder, _ := newTestHandlerWithTwoWorkspaces(t)
	if err := os.WriteFile(filepath.Join(folder, "main.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "app")
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if got := h.FilesIn(link, 9); len(got) != 1 || got[0] != "app/main.go" {
		t.Errorf("the folder has %q", got)
	}
}

// TestGetFiles_MaxCapEnforcedAcrossWorkspaces verifies that when the combined
// file count across workspaces exceeds constants.MaxFileListSize the response is capped.
func TestGetFiles_MaxCapEnforcedAcrossWorkspaces(t *testing.T) {
	t.Parallel()
	h, ws1, ws2 := newTestHandlerWithTwoWorkspaces(t)

	// Fill each workspace with more than half of constants.MaxFileListSize files.
	half := constants.MaxFileListSize/2 + 100
	for i := range half {
		name := filepath.Join(ws1, fmt.Sprintf("f%d.go", i))
		if err := os.WriteFile(name, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range half {
		name := filepath.Join(ws2, fmt.Sprintf("f%d.go", i))
		if err := os.WriteFile(name, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	files, ok := resp["files"].([]any)
	if !ok {
		t.Fatalf("expected files array, got %v", resp["files"])
	}
	if len(files) > constants.MaxFileListSize {
		t.Errorf("expected at most %d files, got %d", constants.MaxFileListSize, len(files))
	}
}

// TestGetFiles_PathsPrefixedByBasename verifies that files from multiple
// workspaces are each prefixed with their own workspace basename.
func TestGetFiles_PathsPrefixedByBasename(t *testing.T) {
	t.Parallel()
	h, ws1, ws2 := newTestHandlerWithTwoWorkspaces(t)

	_ = os.WriteFile(filepath.Join(ws1, "a.go"), []byte("a"), 0644)

	_ = os.WriteFile(filepath.Join(ws2, "b.go"), []byte("b"), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	files, _ := resp["files"].([]any)

	base1 := filepath.Base(ws1)
	base2 := filepath.Base(ws2)

	var sawBase1, sawBase2 bool
	for _, f := range files {
		s := f.(string)
		if strings.HasPrefix(s, base1+"/") {
			sawBase1 = true
		}
		if strings.HasPrefix(s, base2+"/") {
			sawBase2 = true
		}
	}
	if !sawBase1 {
		t.Errorf("expected files from workspace1 (%s/), got: %v", base1, files)
	}
	if !sawBase2 {
		t.Errorf("expected files from workspace2 (%s/), got: %v", base2, files)
	}
}
