// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestGetWhiteboard_MissingFile returns an empty 200 body when no scene has been
// saved yet.
func TestGetWhiteboard_MissingFile(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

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
	h := newTestHandler(t)

	req := httptest.NewRequest(http.MethodPut, "/api/whiteboard", strings.NewReader(""))
	w := httptest.NewRecorder()
	h.PutWhiteboard(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestWhiteboard_RoundTrip saves a scene and verifies a subsequent GET returns
// the exact same bytes.
func TestWhiteboard_RoundTrip(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	scene := `{"type":"excalidraw","elements":[{"id":"a"}],"appState":{}}`
	putReq := httptest.NewRequest(http.MethodPut, "/api/whiteboard", strings.NewReader(scene))
	putW := httptest.NewRecorder()
	h.PutWhiteboard(putW, putReq)

	if putW.Code != http.StatusOK {
		t.Fatalf("PUT: expected 200, got %d: %s", putW.Code, putW.Body.String())
	}

	// The scene is stored verbatim.
	saved, err := os.ReadFile(h.whiteboardFile())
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

// TestWhiteboard_EachWorkspaceHasItsOwn saves a drawing in each of two workspaces
// and reads both.
func TestWhiteboard_EachWorkspaceHasItsOwn(t *testing.T) {
	t.Parallel()
	first, m, _ := newTestHandlerWithRealWorkspaceManager(t)
	other, err := m.Create("", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	boards := []*Board{first, openTestBoard(t, first.Handler, other.ID)}
	drawing := func(b *Board) string { return `{"of":"` + b.id + `"}` }
	for _, b := range boards {
		wantResponse(t, callRoute(t, b.PutWhiteboard, http.MethodPut, "/api/whiteboard", drawing(b)), http.StatusOK, "")
	}
	for _, b := range boards {
		if got := callRoute(t, b.GetWhiteboard, http.MethodGet, "/api/whiteboard", "").Body.String(); got != drawing(b) {
			t.Errorf("the whiteboard is %s, want %s", got, drawing(b))
		}
	}
}
