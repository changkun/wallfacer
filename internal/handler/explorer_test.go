// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/wait"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

func TestExplorerTree_Basic(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Create dirs and files in the workspace.
	for _, d := range []string{"Beta", "alpha"} {
		if err := os.Mkdir(filepath.Join(ws, d), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"zebra.txt", "apple.txt"} {
		if err := os.WriteFile(filepath.Join(ws, f), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/tree?path="+ws+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerTree(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []explorerEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatal(err)
	}

	// Expect dirs first (case-insensitive: alpha, Beta), then files (apple.txt, zebra.txt).
	want := []string{"alpha", "Beta", "apple.txt", "zebra.txt"}
	if len(entries) != len(want) {
		t.Fatalf("expected %d entries, got %d: %+v", len(want), len(entries), entries)
	}
	for i, name := range want {
		if entries[i].Name != name {
			t.Errorf("entry[%d]: expected %q, got %q", i, name, entries[i].Name)
		}
	}

	// Verify types.
	if entries[0].Type != "dir" || entries[1].Type != "dir" {
		t.Error("first two entries should be dirs")
	}
	if entries[2].Type != "file" || entries[3].Type != "file" {
		t.Error("last two entries should be files")
	}

	// Files should have size > 0.
	if entries[2].Size == 0 {
		t.Error("file entry should have non-zero size")
	}
	// Dirs should omit size (zero value).
	if entries[0].Size != 0 {
		t.Error("dir entry should have zero size")
	}
}

func TestExplorerTree_HiddenEntries(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	if err := os.Mkdir(filepath.Join(ws, ".hidden"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/tree?path="+ws+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerTree(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []explorerEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatal(err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries (hidden dir + hidden file), got %d", len(entries))
	}
	if entries[0].Name != ".hidden" || entries[0].Type != "dir" {
		t.Errorf("expected .hidden dir, got %+v", entries[0])
	}
	if entries[1].Name != ".gitignore" || entries[1].Type != "file" {
		t.Errorf("expected .gitignore file, got %+v", entries[1])
	}
}

func TestExplorerTree_MissingParams(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	tests := []struct {
		name string
		url  string
	}{
		{"missing both", "/api/explorer/tree"},
		{"missing path", "/api/explorer/tree?workspace=" + ws},
		{"missing workspace", "/api/explorer/tree?path=" + ws},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			w := httptest.NewRecorder()
			h.ExplorerTree(w, req)
			if w.Code != http.StatusBadRequest {
				t.Errorf("expected 400, got %d", w.Code)
			}
		})
	}
}

func TestExplorerTree_WorkspaceNotConfigured(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)

	bogus := t.TempDir()
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/tree?path="+bogus+"&workspace="+bogus, nil)
	w := httptest.NewRecorder()
	h.ExplorerTree(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestIsWithinWorkspace_Valid(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	sub := filepath.Join(ws, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}

	got, err := isWithinWorkspace(sub, ws)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The resolved path should end with /sub.
	if filepath.Base(got) != "sub" {
		t.Errorf("expected resolved path ending in 'sub', got %q", got)
	}
}

func TestIsWithinWorkspace_TraversalAttack(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	// Create a sibling directory to traverse into.
	sibling := t.TempDir()

	// Construct a path that tries to escape via ..
	attack := filepath.Join(ws, "..", filepath.Base(sibling))
	_, err := isWithinWorkspace(attack, ws)
	if err == nil {
		t.Error("expected error for traversal attack, got nil")
	}
}

func TestIsWithinWorkspace_SymlinkEscape(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	outside := t.TempDir()

	// Create a symlink inside ws that points outside.
	link := filepath.Join(ws, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	_, err := isWithinWorkspace(link, ws)
	if err == nil {
		t.Error("expected error for symlink escape, got nil")
	}
}

func TestIsWithinWorkspace_ExactWorkspaceRoot(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()

	got, err := isWithinWorkspace(ws, ws)
	if err != nil {
		t.Fatalf("workspace root should be allowed, got error: %v", err)
	}
	if got == "" {
		t.Error("expected non-empty resolved path")
	}
}

// --- ExplorerReadFile tests ---

func TestExplorerReadFile_TextFile(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	content := "hello world\nline two\n"
	fp := filepath.Join(ws, "readme.txt")
	if err := os.WriteFile(fp, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+fp+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("expected text/plain content type, got %q", ct)
	}
	if w.Body.String() != content {
		t.Errorf("expected %q, got %q", content, w.Body.String())
	}
	if sz := w.Header().Get("X-File-Size"); sz == "" {
		t.Error("expected X-File-Size header")
	}
	if w.Header().Get("X-File-Binary") != "" {
		t.Error("text file should not have X-File-Binary header")
	}
}

func TestExplorerReadFile_BinaryFile(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Create a file with null bytes (binary).
	data := []byte("ELF\x00\x01\x02\x03")
	fp := filepath.Join(ws, "binary.bin")
	if err := os.WriteFile(fp, data, 0644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+fp+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-File-Binary") != "true" {
		t.Error("expected X-File-Binary: true header")
	}

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if resp["binary"] != true {
		t.Errorf("expected binary=true, got %v", resp["binary"])
	}
	if resp["size"] == nil {
		t.Error("expected size field in response")
	}
}

func TestExplorerReadFile_LargeFile(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Create a file larger than the limit.
	fp := filepath.Join(ws, "huge.txt")
	size := constants.ExplorerMaxFileSize + 1
	if err := os.WriteFile(fp, make([]byte, size), 0644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+fp+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", w.Code, w.Body.String())
	}

	got := decodeFailure(t, w)
	if got.Code != "file_too_large" || got.Details["size"] != float64(size) || got.Details["max"] != float64(constants.ExplorerMaxFileSize) {
		t.Errorf("answer = %+v, want file_too_large with both sizes", got)
	}
}

func TestExplorerReadFile_NotFound(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	fp := filepath.Join(ws, "nonexistent.txt")
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+fp+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestExplorerReadFile_Directory(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	dir := filepath.Join(ws, "subdir")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+dir+"&workspace="+ws, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
	if got := decodeFailure(t, w).Code; got != "file_is_folder" {
		t.Errorf("code = %q, want file_is_folder", got)
	}
}

func TestExplorerReadFile_OutsideWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)

	// Use a path outside the configured workspace.
	outside := t.TempDir()
	fp := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(fp, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}

	// The workspace param must be a configured one, but the path escapes it.
	// Since 'outside' is not a configured workspace, this will fail at
	// workspace validation.
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+fp+"&workspace="+outside, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestExplorerReadFile_MissingParams(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	tests := []struct {
		name string
		url  string
	}{
		{"missing both", "/api/explorer/file"},
		{"missing path", "/api/explorer/file?workspace=" + ws},
		{"missing workspace", "/api/explorer/file?path=/tmp/x"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			w := httptest.NewRecorder()
			h.ExplorerReadFile(w, req)
			if w.Code != http.StatusBadRequest {
				t.Errorf("expected 400, got %d", w.Code)
			}
		})
	}
}

// --- ExplorerWriteFile tests ---

func newWriteFileRequest(t *testing.T, path, workspace, content string) *http.Request {
	t.Helper()
	body := `{"path":` + jsonString(path) + `,"workspace":` + jsonString(workspace) + `,"content":` + jsonString(content) + `}`
	return httptest.NewRequest(http.MethodPut, "/api/explorer/file", strings.NewReader(body))
}

func jsonString(s string) string {
	b, _ := json.Marshal(s, jsonopt.Write)
	return string(b)
}

func TestExplorerWriteFile_Success(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	fp := filepath.Join(ws, "hello.txt")
	// Create the file first so isWithinWorkspace can resolve it.
	if err := os.WriteFile(fp, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}

	content := "new content\nline two\n"
	req := newWriteFileRequest(t, fp, ws, content)
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if resp["status"] != "ok" {
		t.Errorf("expected status=ok, got %v", resp["status"])
	}
	if int(resp["size"].(float64)) != len(content) {
		t.Errorf("expected size=%d, got %v", len(content), resp["size"])
	}

	// Read back and verify.
	got, err := os.ReadFile(fp)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("file content mismatch: got %q, want %q", got, content)
	}
}

func TestExplorerWriteFile_AtomicWrite(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	fp := filepath.Join(ws, "atomic.txt")
	original := "original content"
	if err := os.WriteFile(fp, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	// Write new content; after the call the file should contain the new
	// content completely (no partial writes visible).
	newContent := "replaced atomically"
	req := newWriteFileRequest(t, fp, ws, newContent)
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	got, err := os.ReadFile(fp)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != newContent {
		t.Errorf("expected %q, got %q", newContent, got)
	}

	// Verify no leftover temp files in the directory.
	entries, err := os.ReadDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".wallfacer-write-") {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
}

func TestExplorerWriteFile_GitPathRejection(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	gitDir := filepath.Join(ws, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(gitDir, "config")
	if err := os.WriteFile(gitFile, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	paths := []string{
		filepath.Join(ws, ".git/config"),
		filepath.Join(ws, ".git"),
	}

	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			req := newWriteFileRequest(t, p, ws, "hacked")
			w := httptest.NewRecorder()
			h.ExplorerWriteFile(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("expected 400 for git path %q, got %d: %s", p, w.Code, w.Body.String())
			}
		})
	}
}

func TestExplorerWriteFile_GitPathSymlinkRejection(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	gitDir := filepath.Join(ws, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(gitDir, "config")
	if err := os.WriteFile(gitFile, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, "meta")
	if err := os.Symlink(gitDir, link); err != nil {
		t.Fatal(err)
	}

	req := newWriteFileRequest(t, filepath.Join(link, "config"), ws, "hacked")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for .git symlink write, got %d: %s", w.Code, w.Body.String())
	}
	got, err := os.ReadFile(gitFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf(".git file was modified through symlink: %q", got)
	}
}

func TestExplorerWriteFile_OutsideWorkspace(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	outside := t.TempDir()
	fp := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(fp, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}

	req := newWriteFileRequest(t, fp, ws, "overwrite attempt")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestExplorerWriteFile_NewFileViaSymlinkRejected verifies that writing a new
// (not-yet-existing) file through an in-workspace symlink that points outside
// the workspace is rejected. Before the fix the new-file fallback did a textual
// prefix check only and followed the symlink, landing the write outside.
func TestExplorerWriteFile_NewFileViaSymlinkRejected(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	outside := t.TempDir()
	// An in-workspace symlink pointing outside the workspace.
	link := filepath.Join(ws, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(link, "pwned.txt") // resolves to outside/pwned.txt
	req := newWriteFileRequest(t, target, ws, "owned")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for symlink escape, got %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(outside, "pwned.txt")); err == nil {
		t.Fatal("write escaped the workspace via symlink")
	}
}

// TestExplorerWriteFile_NewFileInWorkspace verifies the new-file fallback still
// allows writing a not-yet-existing file whose parent is within the workspace.
func TestExplorerWriteFile_NewFileInWorkspace(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	fp := filepath.Join(ws, "brand-new.txt")
	req := newWriteFileRequest(t, fp, ws, "hello")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for new in-workspace file, got %d: %s", w.Code, w.Body.String())
	}
	got, err := os.ReadFile(fp)
	if err != nil || string(got) != "hello" {
		t.Fatalf("new file not written correctly: %q err=%v", got, err)
	}
}

func TestExplorerWriteFile_TooLarge(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	fp := filepath.Join(ws, "big.txt")
	if err := os.WriteFile(fp, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	// Content exceeding 2 MB.
	bigContent := strings.Repeat("x", maxFileWriteSize+1)
	req := newWriteFileRequest(t, fp, ws, bigContent)
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413, got %d: %s", w.Code, w.Body.String())
	}
}

func TestExplorerWriteFile_WorkspaceNotConfigured(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)

	bogus := t.TempDir()
	fp := filepath.Join(bogus, "file.txt")
	if err := os.WriteFile(fp, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	req := newWriteFileRequest(t, fp, bogus, "content")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
	if got := decodeFailure(t, w).Code; got != "folder_not_in_workspace" {
		t.Errorf("code = %q, want folder_not_in_workspace", got)
	}
}

func TestExplorerWriteFile_CreateParentDirs(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Parent directory "nonexistent" does not exist.
	fp := filepath.Join(ws, "nonexistent", "file.txt")

	req := newWriteFileRequest(t, fp, ws, "content")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing parent dir, got %d: %s", w.Code, w.Body.String())
	}
	if got := decodeFailure(t, w).Code; got != "file_folder_missing" {
		t.Errorf("code = %q, want file_folder_missing", got)
	}
}

func TestExplorerStream_SendsRefreshOnChange(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Use a short-lived context so the SSE handler exits quickly.
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/stream", nil).WithContext(ctx)
	w := newSyncResponseWriter()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ExplorerStream(w, req)
	}()

	// Wait for the connected event.
	deadline := time.After(testwait.Limit)
	for {
		select {
		case <-deadline:
			cancel()
			testwait.Closed(t, done)
			t.Fatal("timed out waiting for connected event")
		default:
		}
		if strings.Contains(w.bodyString(), "event: connected") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Create a file to trigger a change.
	if err := os.WriteFile(filepath.Join(ws, "newfile.txt"), []byte("hello"), 0644); err != nil {
		cancel()
		testwait.Closed(t, done)
		t.Fatal(err)
	}

	// Wait for a refresh event (poll interval is 3s).
	deadline = time.After(testwait.Limit)
	for {
		select {
		case <-deadline:
			cancel()
			testwait.Closed(t, done)
			t.Fatal("timed out waiting for refresh event")
		default:
		}
		if strings.Contains(w.bodyString(), "event: refresh") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	cancel()
	testwait.Closed(t, done)

	// Verify the refresh event contains workspace info.
	body := w.bodyString()
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "paths") {
			var payload struct {
				Paths []string `json:"paths"`
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload, jsonopt.Read); err != nil {
				t.Fatalf("failed to parse refresh data: %v", err)
			}
			if len(payload.Paths) == 0 {
				t.Error("expected at least one path in refresh event")
			}
			return
		}
	}
	t.Error("refresh event data not found in response body")
}

// TestExplorerStream_DetectsDeepChangeInExpandedDir verifies that a change two
// levels below the workspace root, inside a directory the client reports as
// expanded via "paths", triggers a refresh. Fingerprinting only the workspace
// roots misses it (the root listing is unaffected), so this fails without the
// expanded-paths fingerprinting.
func TestExplorerStream_DetectsDeepChangeInExpandedDir(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	deepDir := filepath.Join(ws, "a", "b")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/stream?paths="+url.QueryEscape(deepDir), nil).WithContext(ctx)
	w := newSyncResponseWriter()

	done := make(chan struct{})
	go func() { defer close(done); h.ExplorerStream(w, req) }()

	deadline := time.After(testwait.Limit)
	for !strings.Contains(w.bodyString(), "event: connected") {
		select {
		case <-deadline:
			cancel()
			testwait.Closed(t, done)
			t.Fatal("timed out waiting for connected event")
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Change a file two levels below the root, inside the expanded dir. The root
	// listing is unaffected (ws/a's mtime does not change), so only fingerprinting
	// the expanded dir can detect this.
	if err := os.WriteFile(filepath.Join(deepDir, "deep.txt"), []byte("x"), 0o644); err != nil {
		cancel()
		testwait.Closed(t, done)
		t.Fatal(err)
	}

	deadline = time.After(testwait.Limit)
	for !strings.Contains(w.bodyString(), "event: refresh") {
		select {
		case <-deadline:
			cancel()
			testwait.Closed(t, done)
			t.Fatal("timed out waiting for refresh event for deep change")
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	testwait.Closed(t, done)
}

// TestExplorerStream_HiddenWorkspaceNoLeak verifies that in cloud mode a session
// whose principal cannot see the active org-stamped workspace receives no refresh
// events naming that workspace. ExplorerStream must fingerprint visibleWorkspaces,
// not currentWorkspaces; before the fix the hidden workspace was fingerprinted and
// its changes leaked via "refresh" events.
func TestExplorerStream_HiddenWorkspaceNoLeak(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	h.SetCloudMode(true)
	if err := workspace.SaveGroups(h.configDir, []workspace.Workspace{
		{Folders: []string{ws}, CreatedBy: "owner", OrgID: "org-a"},
	}); err != nil {
		t.Fatal(err)
	}

	// Personal caller (OrgID "") cannot see the org-a workspace.
	ctx, cancel := context.WithCancel(auth.WithIdentity(context.Background(), &authkit.Identity{Sub: "u", OrgID: ""}))
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/stream", nil).WithContext(ctx)
	w := newSyncResponseWriter()

	done := make(chan struct{})
	go func() { defer close(done); h.ExplorerStream(w, req) }()

	// Wait for the connected event.
	deadline := time.After(testwait.Limit)
	for !strings.Contains(w.bodyString(), "event: connected") {
		select {
		case <-deadline:
			cancel()
			testwait.Closed(t, done)
			t.Fatal("timed out waiting for connected event")
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Mutate the hidden workspace, then wait past the 3s poll interval.
	if err := os.WriteFile(filepath.Join(ws, "leak.txt"), []byte("secret"), 0644); err != nil {
		cancel()
		testwait.Closed(t, done)
		t.Fatal(err)
	}
	time.Sleep(4 * time.Second)
	cancel()
	testwait.Closed(t, done)

	if strings.Contains(w.bodyString(), "event: refresh") {
		t.Errorf("hidden workspace leaked a refresh event:\n%s", w.bodyString())
	}
}

func TestExplorerStream_NoRefreshWhenUnchanged(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/stream", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ExplorerStream(w, req)
	}()

	// Wait for connected event + one poll cycle (3s).
	time.Sleep(4 * time.Second)
	cancel()
	testwait.Closed(t, done)

	body := w.Body.String()
	if strings.Contains(body, "event: refresh") {
		t.Error("expected no refresh event when workspace is unchanged")
	}
	if !strings.Contains(body, "event: connected") {
		t.Error("expected connected event")
	}
}

// --- ExplorerTaskPrompts tests ---

func TestTaskPromptsEndpoint_DefaultBacklog(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	ctx := t.Context()

	// Create one backlog task and one waiting task.
	backlog, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "backlog task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "waiting task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(ctx, waiting.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(ctx, waiting.ID, store.TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/task-prompts", nil)
	w := httptest.NewRecorder()
	h.ExplorerTaskPrompts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []taskPromptEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Default returns only backlog.
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d: %+v", len(entries), entries)
	}
	if entries[0].TaskID != backlog.ID.String() {
		t.Errorf("expected backlog task %s, got %s", backlog.ID, entries[0].TaskID)
	}
	if entries[0].Status != "backlog" {
		t.Errorf("expected status backlog, got %s", entries[0].Status)
	}
}

func TestTaskPromptsEndpoint_WithWaiting(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	ctx := t.Context()

	_, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "backlog task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "waiting task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(ctx, waiting.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(ctx, waiting.ID, store.TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/task-prompts?status=backlog,waiting", nil)
	w := httptest.NewRecorder()
	h.ExplorerTaskPrompts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []taskPromptEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}
	statuses := make(map[string]bool)
	for _, e := range entries {
		statuses[e.Status] = true
	}
	if !statuses["backlog"] || !statuses["waiting"] {
		t.Errorf("expected both backlog and waiting, got statuses: %v", statuses)
	}
}

func TestTaskPromptsEndpoint_RejectsFailed(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)

	for _, badStatus := range []string{"failed", "done", "cancelled", "in_progress", "committing"} {
		req := httptest.NewRequest(http.MethodGet, "/api/explorer/task-prompts?status="+badStatus, nil)
		w := httptest.NewRecorder()
		h.ExplorerTaskPrompts(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("status=%s: expected 422, got %d: %s", badStatus, w.Code, w.Body.String())
		}
	}
}

func TestTaskPromptsEndpoint_ExcludesArchivedAndTombstoned(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	ctx := t.Context()

	visible, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "visible backlog", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}

	// Create and soft-delete a task (tombstoned).
	tombstoned, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "tombstoned task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().DeleteTask(ctx, tombstoned.ID, "test"); err != nil {
		t.Fatal(err)
	}

	// Archived tasks: only done/cancelled can be archived, so create a done task and archive it.
	// (Backlog tasks cannot be archived per the API contract, but the store allows it.)
	archived, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "archived done", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(ctx, archived.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(ctx, archived.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	if err := h.currentStore().SetTaskArchived(ctx, archived.ID, true); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/task-prompts", nil)
	w := httptest.NewRecorder()
	h.ExplorerTaskPrompts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []taskPromptEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry (only visible backlog), got %d: %+v", len(entries), entries)
	}
	if entries[0].TaskID != visible.ID.String() {
		t.Errorf("expected visible task %s, got %s", visible.ID, entries[0].TaskID)
	}
}

// --- ExplorerFileStream tests ---

// syncSSERecorder is a race-free http.ResponseWriter+Flusher for SSE handler
// tests. Unlike httptest.ResponseRecorder it guards the body buffer with a
// mutex so a test goroutine can poll body() while the handler goroutine writes.
type syncSSERecorder struct {
	mu  sync.Mutex
	buf bytes.Buffer
	hdr http.Header
}

func newSyncSSERecorder() *syncSSERecorder {
	return &syncSSERecorder{hdr: http.Header{}}
}

func (s *syncSSERecorder) Header() http.Header { return s.hdr }
func (s *syncSSERecorder) WriteHeader(int)     {}
func (s *syncSSERecorder) Flush()              {}

func (s *syncSSERecorder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncSSERecorder) body() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// waitForBody polls rec until substr appears or timeout elapses.
func waitForBody(rec *syncSSERecorder, substr string, timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return wait.Until(ctx, waittest.Interval, func(context.Context) (bool, error) {
		return strings.Contains(rec.body(), substr), nil
	}) == nil
}

// atomicWrite replaces path's contents via temp file + rename, the way editors
// and ExplorerWriteFile do. A bare in-place write has different fsnotify
// semantics across platforms, so tests must exercise the real path.
func atomicWrite(t *testing.T, path, content string) {
	t.Helper()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

func TestFileFingerprint_ChangesOnWrite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fp := filepath.Join(dir, "spec.md")

	if got := fileFingerprint(fp); got != "" {
		t.Errorf("missing file: expected empty fingerprint, got %q", got)
	}

	if err := os.WriteFile(fp, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}
	first := fileFingerprint(fp)
	if first == "" {
		t.Fatal("existing file: expected non-empty fingerprint")
	}

	atomicWrite(t, fp, "v2-different-length")
	second := fileFingerprint(fp)
	if second == "" {
		t.Fatal("rewritten file: expected non-empty fingerprint")
	}
	if first == second {
		t.Errorf("fingerprint did not change after write: %q", first)
	}

	if err := os.Remove(fp); err != nil {
		t.Fatal(err)
	}
	if got := fileFingerprint(fp); got != "" {
		t.Errorf("removed file: expected empty fingerprint, got %q", got)
	}
}

func TestExplorerFileStream_BadParams(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	cases := []struct {
		name string
		url  string
		want int
	}{
		{"missing params", "/api/explorer/file/stream", http.StatusBadRequest},
		{"workspace not configured", "/api/explorer/file/stream?path=/bogus/x.md&workspace=/bogus", http.StatusBadRequest},
		{"file not found", "/api/explorer/file/stream?path=" + filepath.Join(ws, "nope.md") + "&workspace=" + ws, http.StatusNotFound},
		{"is a directory", "/api/explorer/file/stream?path=" + ws + "&workspace=" + ws, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			w := httptest.NewRecorder()
			h.ExplorerFileStream(w, req)
			if w.Code != tc.want {
				t.Errorf("expected %d, got %d: %s", tc.want, w.Code, w.Body.String())
			}
		})
	}
}

func TestExplorerFileStream_ConnectedEvent(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	fp := filepath.Join(ws, "spec.md")
	if err := os.WriteFile(fp, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}

	reqCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file/stream?path="+fp+"&workspace="+ws, nil).WithContext(reqCtx)
	rec := newSyncSSERecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ExplorerFileStream(rec, req)
	}()

	if !waitForBody(rec, "event: connected", testwait.Limit) {
		cancel()
		testwait.Closed(t, done)
		t.Fatalf("expected 'event: connected', got:\n%s", rec.body())
	}
	cancel()
	testwait.Closed(t, done)

	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("expected text/event-stream content type, got %q", ct)
	}
}

// TestExplorerFileStream_EmitsChangedOnWrite is the end-to-end check: an atomic
// rewrite of the watched file yields a "changed" event. fsnotify catches it
// sub-second; the fallback poll ticker guarantees it within
// explorerPollInterval, so the test is deterministic on every platform.
func TestExplorerFileStream_EmitsChangedOnWrite(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	fp := filepath.Join(ws, "spec.md")
	if err := os.WriteFile(fp, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}

	reqCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file/stream?path="+fp+"&workspace="+ws, nil).WithContext(reqCtx)
	rec := newSyncSSERecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ExplorerFileStream(rec, req)
	}()

	// Wait for connect so the watcher is attached and the baseline captured.
	if !waitForBody(rec, "event: connected", testwait.Limit) {
		cancel()
		testwait.Closed(t, done)
		t.Fatalf("stream never connected, got:\n%s", rec.body())
	}

	atomicWrite(t, fp, "v2-changed-contents")

	// Generous timeout: > explorerPollInterval to cover the ticker fallback
	// on platforms/filesystems where fsnotify misses the event.
	if !waitForBody(rec, "event: changed", explorerPollInterval+testwait.Limit) {
		cancel()
		testwait.Closed(t, done)
		t.Fatalf("expected 'event: changed' after write, got:\n%s", rec.body())
	}
	cancel()
	testwait.Closed(t, done)
}

// TestTaskPromptsEndpoint_TitleTruncationPreservesUTF8 verifies the prompt
// fallback title is cut on a rune boundary. Byte-index truncation of a CJK
// prompt lands mid-sequence, and json.Marshal replaces the broken tail with
// U+FFFD before it reaches the client.
func TestTaskPromptsEndpoint_TitleTruncationPreservesUTF8(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	ctx := t.Context()

	// 30 x U+6C49 is 90 bytes; an 80-byte cut falls inside the 27th rune.
	prompt := strings.Repeat("汉", 30)
	if _, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: prompt, Timeout: 15}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/task-prompts", nil)
	w := httptest.NewRecorder()
	h.ExplorerTaskPrompts(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []taskPromptEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	title := entries[0].Title
	if strings.ContainsRune(title, '�') {
		t.Fatalf("title contains replacement char, byte truncation split a rune: %q", title)
	}
	// 30 runes is within the 80-rune budget, so nothing is trimmed.
	if title != prompt {
		t.Errorf("expected untouched title, got %q", title)
	}
}

// TestTaskPromptsEndpoint_TitleTruncatesAtRuneBudget verifies the fallback
// title is capped at 80 runes plus the ellipsis, not 80 bytes.
func TestTaskPromptsEndpoint_TitleTruncatesAtRuneBudget(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	ctx := t.Context()

	prompt := strings.Repeat("汉", 200)
	if _, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: prompt, Timeout: 15}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/explorer/task-prompts", nil)
	w := httptest.NewRecorder()
	h.ExplorerTaskPrompts(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var entries []taskPromptEntry
	if err := json.UnmarshalRead(w.Body, &entries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	title := entries[0].Title
	if strings.ContainsRune(title, '\uFFFD') {
		t.Fatalf("title contains replacement char: %q", title)
	}
	if want := strings.Repeat("汉", 80) + "…"; title != want {
		t.Errorf("expected 80 runes plus ellipsis, got %q", title)
	}
}

// symlinkedWorkspace returns a workspace path that is a symlink to a real
// directory, the shape macOS gives every t.TempDir under /tmp.
func symlinkedWorkspace(t *testing.T) (link, target string) {
	t.Helper()
	target = t.TempDir()
	link = filepath.Join(t.TempDir(), "ws")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not supported on this platform")
	}
	return link, target
}

func TestIsWithinWorkspace_MissingFileInsideAccepted(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	fp := filepath.Join(ws, "new", "file.txt")
	got, err := isWithinWorkspace(fp, ws)
	if err != nil {
		t.Fatalf("not-yet-existing file under the workspace rejected: %v", err)
	}
	if got != fp {
		t.Errorf("resolved = %q, want %q", got, fp)
	}
}

func TestIsWithinWorkspace_MissingFileViaSymlinkRejected(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(ws, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks not supported on this platform")
	}
	if _, err := isWithinWorkspace(filepath.Join(link, "new.txt"), ws); err == nil {
		t.Fatal("not-yet-existing file behind an escaping symlink accepted")
	}
}

func TestIsWithinWorkspace_SymlinkedRoot(t *testing.T) {
	t.Parallel()
	link, target := symlinkedWorkspace(t)
	sub := filepath.Join(target, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// The workspace is configured through the link; the request names the
	// real path, and vice versa. Both are the same directory.
	if _, err := isWithinWorkspace(sub, link); err != nil {
		t.Errorf("real path under linked workspace rejected: %v", err)
	}
	if _, err := isWithinWorkspace(filepath.Join(link, "sub"), target); err != nil {
		t.Errorf("linked path under real workspace rejected: %v", err)
	}
	if _, err := isWithinWorkspace(filepath.Join(target, "missing.txt"), link); err != nil {
		t.Errorf("missing real path under linked workspace rejected: %v", err)
	}
}

// TestExplorerReadFile_MissingFileInSymlinkedWorkspace pins the fix for the
// lexical fallback: a missing file named by its real path, in a workspace
// configured through a symlink, is "not found" (404), not "outside the
// workspace" (400).
func TestExplorerReadFile_MissingFileInSymlinkedWorkspace(t *testing.T) {
	t.Parallel()
	link, target := symlinkedWorkspace(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, link)

	fp := filepath.Join(target, "nonexistent.txt")
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?path="+fp+"&workspace="+link, nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

// TestExplorerWriteFile_NewFileInSymlinkedWorkspace: a new file named by its
// real path lands in a workspace configured through a symlink.
func TestExplorerWriteFile_NewFileInSymlinkedWorkspace(t *testing.T) {
	t.Parallel()
	link, target := symlinkedWorkspace(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, link)

	fp := filepath.Join(target, "brand-new.txt")
	req := newWriteFileRequest(t, fp, link, "hello")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got, err := os.ReadFile(fp); err != nil || string(got) != "hello" {
		t.Fatalf("new file not written: %q err=%v", got, err)
	}
}

func TestExplorerWriteFile_NewGitFileViaSymlinkRejected(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	gitDir := filepath.Join(ws, ".git")
	if err := os.MkdirAll(filepath.Join(gitDir, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(ws, "meta")
	if err := os.Symlink(gitDir, alias); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(alias, "hooks", "new-hook")
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, newWriteFileRequest(t, target, ws, "must not enter git metadata"))
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400: %s", w.Code, w.Body.String())
	}
	if _, err := os.Lstat(filepath.Join(gitDir, "hooks", "new-hook")); !os.IsNotExist(err) {
		t.Errorf("new Git metadata file was created: %v", err)
	}
}

func TestExplorerReadFile_SymlinkParentTraversalRejected(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("outside secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, "link")
	if err := os.Symlink(filepath.Join(outside, "sub"), link); err != nil {
		t.Fatal(err)
	}
	target := link + "/../secret"
	query := url.Values{"workspace": {ws}, "path": {target}}
	req := httptest.NewRequest(http.MethodGet, "/api/explorer/file?"+query.Encode(), nil)
	w := httptest.NewRecorder()
	h.ExplorerReadFile(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "outside secret") {
		t.Error("response exposed an outside file")
	}
}

func TestExplorerWriteFile_NewFileResolvesParentBeforeTraversal(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	if err := os.MkdirAll(filepath.Join(ws, "real", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, "alias")
	if err := os.Symlink(filepath.Join(ws, "real", "sub"), link); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ExplorerWriteFile(w, newWriteFileRequest(t, link+"/../new.txt", ws, "saved"))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	if got, err := os.ReadFile(filepath.Join(ws, "real", "new.txt")); err != nil || string(got) != "saved" {
		t.Errorf("actual destination = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(ws, "new.txt")); !os.IsNotExist(err) {
		t.Errorf("write used the lexically cleaned path: %v", err)
	}
}

func TestIsWithinWorkspace_UnresolvableSymlinkRejected(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	target := filepath.Join(ws, "loop")
	if err := os.Symlink("loop", target); err != nil {
		t.Fatal(err)
	}
	if resolved, err := isWithinWorkspace(target, ws); err == nil || resolved != "" {
		t.Fatalf("symlink loop accepted: %q, %v", resolved, err)
	}
}
