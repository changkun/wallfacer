// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newWhiteboardHandler returns a handler with an open workspace, and the folder
// that its drawing is kept in.
func newWhiteboardHandler(t *testing.T) (*Handler, string) {
	t.Helper()
	h := newStaticWorkspaceHandler(t, []string{t.TempDir()})
	return h, h.currentStore().DataDir()
}

// TestGetWhiteboard_NoWorkspace returns 503 when no workspace is configured
// (empty ScopedDataDir).
func TestGetWhiteboard_NoWorkspace(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/whiteboard", nil)
	w := httptest.NewRecorder()
	h.GetWhiteboard(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", w.Code, w.Body.String())
	}
}

// TestPutWhiteboard_NoWorkspace returns 503 when no workspace is configured.
func TestPutWhiteboard_NoWorkspace(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	req := httptest.NewRequest(http.MethodPut, "/api/whiteboard", strings.NewReader(`{"elements":[]}`))
	w := httptest.NewRecorder()
	h.PutWhiteboard(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGetWhiteboard_MissingFile returns an empty 200 body when no scene has been
// saved yet.
func TestGetWhiteboard_MissingFile(t *testing.T) {
	t.Parallel()
	h, _ := newWhiteboardHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/whiteboard", nil)
	w := httptest.NewRecorder()
	h.GetWhiteboard(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Errorf("expected empty body, got %q", w.Body.String())
	}
}

// TestPutWhiteboard_EmptyBody returns 400 so a malformed save cannot clobber an
// existing scene.
func TestPutWhiteboard_EmptyBody(t *testing.T) {
	t.Parallel()
	h, _ := newWhiteboardHandler(t)

	req := httptest.NewRequest(http.MethodPut, "/api/whiteboard", strings.NewReader(""))
	w := httptest.NewRecorder()
	h.PutWhiteboard(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestWhiteboard_RoundTrip saves a scene and verifies a subsequent GET returns
// the exact same bytes, and that the file lands in the scoped data dir.
func TestWhiteboard_RoundTrip(t *testing.T) {
	t.Parallel()
	h, dir := newWhiteboardHandler(t)

	scene := `{"type":"excalidraw","elements":[{"id":"a"}],"appState":{}}`
	putReq := httptest.NewRequest(http.MethodPut, "/api/whiteboard", strings.NewReader(scene))
	putW := httptest.NewRecorder()
	h.PutWhiteboard(putW, putReq)

	if putW.Code != http.StatusOK {
		t.Fatalf("PUT: expected 200, got %d: %s", putW.Code, putW.Body.String())
	}

	// The scene is persisted at <ScopedDataDir>/whiteboard.json verbatim.
	saved, err := os.ReadFile(filepath.Join(dir, "whiteboard.json"))
	if err != nil {
		t.Fatalf("read saved scene: %v", err)
	}
	if string(saved) != scene {
		t.Errorf("saved scene mismatch:\n got %q\nwant %q", saved, scene)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/whiteboard", nil)
	getW := httptest.NewRecorder()
	h.GetWhiteboard(getW, getReq)

	if getW.Code != http.StatusOK {
		t.Fatalf("GET: expected 200, got %d", getW.Code)
	}
	if getW.Body.String() != scene {
		t.Errorf("GET returned %q, want %q", getW.Body.String(), scene)
	}
	if ct := getW.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

// TestWhiteboard_IsTheOneOfTheOpenWorkspace saves a drawing in each of two
// workspaces as soon as it is open, then goes back and forth and asks for the
// drawing at once each time.
func TestWhiteboard_IsTheOneOfTheOpenWorkspace(t *testing.T) {
	t.Parallel()
	h, m, first := newTestHandlerWithRealWorkspaceManager(t)
	folders := []string{first, t.TempDir()}
	open := func(folder string) {
		t.Helper()
		if _, err := m.Switch([]string{folder}); err != nil {
			t.Fatal(err)
		}
	}
	drawing := func(folder string) string {
		return `{"of":"` + filepath.Base(filepath.Dir(folder)) + filepath.Base(folder) + `"}`
	}
	for _, folder := range folders {
		open(folder)
		wantResponse(t, callRoute(t, h.PutWhiteboard, http.MethodPut, "/api/whiteboard", drawing(folder)), http.StatusOK, "")
	}
	for i := range 40 {
		folder := folders[i%2]
		open(folder)
		if got := callRoute(t, h.GetWhiteboard, http.MethodGet, "/api/whiteboard", "").Body.String(); got != drawing(folder) {
			t.Fatalf("after switch %d the whiteboard is %s, want %s", i, got, drawing(folder))
		}
	}
}
