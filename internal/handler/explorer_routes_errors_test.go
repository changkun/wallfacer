// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// explorerURL is an explorer address for a path of a workspace.
func explorerURL(route, ws, path string) string {
	return "/api/explorer/" + route + "?" + url.Values{"workspace": {ws}, "path": {path}}.Encode()
}

// writeThroughExplorer saves a file with the explorer's write request.
func writeThroughExplorer(t *testing.T, h *Handler, ws, path, content string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"workspace": ws, "path": path, "content": content}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	return callRoute(t, h.ExplorerWriteFile, http.MethodPut, "/api/explorer/file", string(body))
}

// TestExplorerRoute_RefusedPaths lists the reads and writes the server refuses.
func TestExplorerRoute_RefusedPaths(t *testing.T) {
	t.Parallel()
	ws, outside := t.TempDir(), t.TempDir()
	h := newStaticWorkspaceHandler(t, []string{ws})
	get := func(fn http.HandlerFunc, route, path string) *httptest.ResponseRecorder {
		return callRoute(t, fn, http.MethodGet, explorerURL(route, ws, path), "")
	}
	wantResponse(t, get(h.ExplorerTree, "tree", outside), http.StatusBadRequest, "file_outside_workspace")
	wantResponse(t, get(h.ExplorerTree, "tree", filepath.Join(ws, "none")), http.StatusNotFound, "file_not_found")
	writeTestSpec(t, ws, "a.txt", "text")
	wantResponse(t, get(h.ExplorerTree, "tree", filepath.Join(ws, "a.txt")), http.StatusBadRequest, "file_not_folder")
	wantResponse(t, get(h.ExplorerFileStream, "file/stream", filepath.Join(outside, "a.md")), http.StatusBadRequest, "file_outside_workspace")

	wantResponse(t, callRoute(t, h.ExplorerWriteFile, http.MethodPut, "/api/explorer/file", "{"), http.StatusBadRequest, "invalid_body")
	wantResponse(t, writeThroughExplorer(t, h, ws, "", "x"), http.StatusBadRequest, "file_path_missing")
}

// TestExplorerRoute_FileWithoutPermission answers 500 for a file that cannot be
// opened and for a folder that cannot be written, and changes nothing.
func TestExplorerRoute_FileWithoutPermission(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	h := newStaticWorkspaceHandler(t, []string{ws})
	path := filepath.Join(ws, "a.txt")
	writeTestSpec(t, ws, "a.txt", "before")
	makeReadOnlyDir(t, ws)

	if rec := writeThroughExplorer(t, h, ws, path, "after"); rec.Code != http.StatusInternalServerError {
		t.Errorf("write status = %d, want 500", rec.Code)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "before" {
		t.Errorf("content = %q, want it unchanged", raw)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, callRoute(t, h.ExplorerReadFile, http.MethodGet, explorerURL("file", ws, path), ""),
		http.StatusInternalServerError, "file_unreadable")
}

// TestExplorerRoute_WriteIsCommitted saves a file of a git workspace. The save
// is one commit of that file alone, although another file is staged; with the
// index locked the file is saved and the commit is missing.
func TestExplorerRoute_WriteIsCommitted(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	h := newStaticWorkspaceHandler(t, []string{ws})
	writeTestSpec(t, ws, "staged.txt", "work in progress")
	runGit(t, ws, "add", "staged.txt")
	path := filepath.Join(ws, "notes.txt")

	wantResponse(t, writeThroughExplorer(t, h, ws, path, "one"), http.StatusOK, `"status":"ok"`)
	if got := gitOutput(t, ws, "show", "--name-only", "--format=", "HEAD"); got != "notes.txt" {
		t.Errorf("commit contains %q, want only the saved file", got)
	}
	head := gitOutput(t, ws, "rev-parse", "HEAD")

	lockGitIndex(t, ws)
	wantResponse(t, writeThroughExplorer(t, h, ws, path, "two"), http.StatusOK, `"status":"ok"`)
	if raw, _ := os.ReadFile(path); string(raw) != "two" {
		t.Errorf("content = %q, want the second save", raw)
	}
	if got := gitOutput(t, ws, "rev-parse", "HEAD"); got != head {
		t.Error("a commit was made although the index is locked")
	}
}

// TestExplorerRoute_TaskPromptsWhenEmpty returns an empty list for a board
// without tasks and 503 when there is no board.
func TestExplorerRoute_TaskPromptsWhenEmpty(t *testing.T) {
	t.Parallel()
	const target = "/api/explorer/task-prompts"
	rec := callRoute(t, newTestHandler(t).ExplorerTaskPrompts, http.MethodGet, target, "")
	wantResponse(t, rec, http.StatusOK, "[]")
	noStore := newDispatchFixtureWithStore(t, nil).h
	wantResponse(t, callRoute(t, noStore.ExplorerTaskPrompts, http.MethodGet, target, ""), http.StatusServiceUnavailable, "")
}

// TestExplorerRoute_StreamsEnd covers how both explorer streams end without a
// request to stop: the connection cannot stream, the client never reads, and
// the client leaves after a heartbeat.
func TestExplorerRoute_StreamsEnd(t *testing.T) {
	ws := t.TempDir()
	writeTestSpec(t, ws, "a.md", "# A\n")
	h := newStaticWorkspaceHandler(t, []string{ws})
	setKeepalive(t, 5*time.Millisecond)
	for name, s := range map[string]struct {
		fn     http.HandlerFunc
		target string
	}{
		"folders": {h.ExplorerStream, "/api/explorer/stream"},
		"file":    {h.ExplorerFileStream, explorerURL("file/stream", ws, filepath.Join(ws, "a.md"))},
	} {
		t.Run(name, func(t *testing.T) {
			w := newNonFlushingWriter()
			s.fn(w, httptest.NewRequest(http.MethodGet, s.target, nil))
			if w.code != http.StatusInternalServerError {
				t.Errorf("status without streaming = %d, want 500", w.code)
			}
			for _, after := range []string{"", "event: heartbeat"} {
				client := newDroppedClient(after)
				done, _ := startStream(t, s.fn, client, s.target)
				waitClosed(t, done)
				if !strings.Contains(client.text(), after) {
					t.Errorf("stream ended before %q was sent:\n%s", after, client.text())
				}
			}
		})
	}
}

// fileChangingClient changes the watched file at the moment it hears that the
// stream is connected.
type fileChangingClient struct {
	*syncSSERecorder
	change func()
}

func (c fileChangingClient) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "connected") {
		c.change()
	}
	return c.syncSSERecorder.Write(p)
}

// TestExplorerRoute_FileStreamMissesNoChange reports a change that comes as
// soon as the stream says that it is connected.
func TestExplorerRoute_FileStreamMissesNoChange(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	h := newStaticWorkspaceHandler(t, []string{ws})
	writeTestSpec(t, ws, "a.md", "before")
	client := fileChangingClient{newSyncSSERecorder(), func() { writeTestSpec(t, ws, "a.md", "changed since") }}
	startStream(t, h.ExplorerFileStream, client, explorerURL("file/stream", ws, filepath.Join(ws, "a.md")))
	if !waitForBody(client.syncSSERecorder, "event: changed\n", testwait.Limit) {
		t.Errorf("sent %q, want the change", client.body())
	}
}

// TestExplorerRoute_FileStreamEndsOnChange ends the stream when the change of
// the file can no longer be sent.
func TestExplorerRoute_FileStreamEndsOnChange(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a watched file cannot be replaced reliably on Windows")
	}
	ws := t.TempDir()
	path := filepath.Join(ws, "a.md")
	writeTestSpec(t, ws, "a.md", "# A\n")
	h := newStaticWorkspaceHandler(t, []string{ws})
	client := newDroppedClient("event: connected\ndata: {}\n\n")
	done, _ := startStream(t, h.ExplorerFileStream, client, explorerURL("file/stream", ws, path))
	waittest.For(t, testwait.Limit, func() bool { return strings.Contains(client.text(), "event: connected") })
	atomicWrite(t, path, "# A longer title\n")
	waitClosed(t, done)
	if strings.Contains(client.text(), "event: changed") {
		t.Errorf("the client got the change after it left:\n%s", client.text())
	}
}

// TestExplorerRoute_TaskPromptsOfOthers leaves out the tasks of another
// organization, as the board does.
func TestExplorerRoute_TaskPromptsOfOthers(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	if _, err := h.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "secret", Timeout: 5, OrgID: "org-a"}); err != nil {
		t.Fatal(err)
	}
	for org, want := range map[string]string{"org-a": "secret", "org-b": "[]"} {
		list := func(w http.ResponseWriter, r *http.Request) {
			h.ExplorerTaskPrompts(w, r.WithContext(auth.WithIdentity(r.Context(), &authkit.Identity{Sub: "someone", OrgID: org})))
		}
		wantResponse(t, callRoute(t, list, http.MethodGet, "/api/explorer/task-prompts", ""), http.StatusOK, want)
	}
}
