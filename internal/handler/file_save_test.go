// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

// save sends a write that starts from a version of the file.
func save(t *testing.T, fn http.HandlerFunc, body, startedFrom string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	if startedFrom != "" {
		req.Header.Set("If-Match", startedFrom)
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

// TestSaveFile_VersionsOfAnExplorerFile saves twice from versions that the
// server answered. A save from a version that an agent has replaced since is
// refused, and one that names no version is not.
func TestSaveFile_VersionsOfAnExplorerFile(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	h := newStaticWorkspaceHandler(t, []string{ws})
	path := filepath.Join(ws, "run.sh")
	if err := os.WriteFile(path, []byte("one"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := func(content string) string {
		raw, err := json.Marshal(map[string]string{"workspace": ws, "path": path, "content": content}, jsonopt.Write)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	read := callRoute(t, h.ExplorerReadFile, http.MethodGet, explorerURL("file", ws, path), "")
	wantResponse(t, read, http.StatusOK, "one")

	saved := save(t, h.ExplorerWriteFile, body("two"), read.Header().Get("ETag"))
	wantResponse(t, saved, http.StatusOK, "")
	saved = save(t, h.ExplorerWriteFile, body("three"), saved.Header().Get("ETag"))
	wantResponse(t, saved, http.StatusOK, "")
	// Windows does not know which files can be run.
	if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o755) {
		t.Errorf("file = %v (%v), want it executable as before", info, err)
	}

	writeTestSpec(t, ws, "run.sh", "the agent's")
	wantResponse(t, save(t, h.ExplorerWriteFile, body("four"), saved.Header().Get("ETag")), http.StatusConflict, "file_changed")
	if got := readTestFile(t, ws, "run.sh"); got != "the agent's" {
		t.Errorf("content = %q, want the agent's", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, save(t, h.ExplorerWriteFile, body("four"), saved.Header().Get("ETag")), http.StatusConflict, "file_changed")
	wantResponse(t, save(t, h.ExplorerWriteFile, body("four"), ""), http.StatusOK, "")
}

// TestSaveFile_ExactText reads files whose text looks like something else, and
// refuses to replace a file that is not text.
func TestSaveFile_ExactText(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	h := newStaticWorkspaceHandler(t, []string{ws})
	for name, content := range map[string]string{
		"number.json":  `{"id": 12345678901234567890, "list": [1.0]}`,
		"content.json": `{"content": "only this", "other": [1]}`,
		"empty.txt":    "",
	} {
		writeTestSpec(t, ws, name, content)
		rec := callRoute(t, h.ExplorerReadFile, http.MethodGet, explorerURL("file", ws, filepath.Join(ws, name)), "")
		if rec.Code != http.StatusOK || rec.Body.String() != content || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
			t.Errorf("%s = %d %q as %q, want its text", name, rec.Code, rec.Body, rec.Header().Get("Content-Type"))
		}
	}
	for name, content := range map[string]string{"bytes.bin": "a\x00b", "latin1.txt": "caf\xe9"} {
		writeTestSpec(t, ws, name, content)
		wantResponse(t, writeThroughExplorer(t, h, ws, filepath.Join(ws, name), "text"), http.StatusConflict, "file_not_text")
		if got := readTestFile(t, ws, name); got != content {
			t.Errorf("%s = %q after the refused save", name, got)
		}
	}
}

// TestSaveFile_ArchivedSpec saves the archived spec that a read of its old path
// shows, and makes no second copy at the old path.
func TestSaveFile_ArchivedSpec(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	h := newStaticWorkspaceHandler(t, []string{ws})
	writeTestSpec(t, ws, "specs/.archive/local/a.md", specInStatus(spec.StatusArchived))
	wantResponse(t, writeThroughExplorer(t, h, ws, filepath.Join(ws, "specs", "local", "a.md"), testSpecDrafted), http.StatusOK, "")
	if got := readTestFile(t, ws, "specs/.archive/local/a.md"); got != testSpecDrafted {
		t.Errorf("archived spec = %q, want the saved text", got)
	}
	if _, err := os.Stat(filepath.Join(ws, "specs", "local", "a.md")); err == nil {
		t.Error("the save made a second spec at the old path")
	}
}

// TestSaveFile_TwoWhiteboardTabs draws in two tabs that opened the same empty
// board. The second save is refused until the tab has loaded the first drawing.
func TestSaveFile_TwoWhiteboardTabs(t *testing.T) {
	t.Parallel()
	h, _ := newWhiteboardHandler(t)
	get := func() *httptest.ResponseRecorder {
		return callRoute(t, h.GetWhiteboard, http.MethodGet, "/api/whiteboard", "")
	}
	opened := get().Header().Get("ETag")

	first := save(t, h.PutWhiteboard, `{"elements":["diamond"]}`, opened)
	wantResponse(t, first, http.StatusOK, "")
	wantResponse(t, save(t, h.PutWhiteboard, `{"elements":["ellipse"]}`, opened), http.StatusConflict, "whiteboard_changed")

	now := get()
	wantResponse(t, now, http.StatusOK, "diamond")
	if now.Header().Get("ETag") != first.Header().Get("ETag") {
		t.Error("a save and the read after it answer different versions")
	}
	wantResponse(t, save(t, h.PutWhiteboard, `{"elements":["diamond","ellipse"]}`, now.Header().Get("ETag")), http.StatusOK, "")
}
