// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// TestHostRoute_WhiteboardFailures reports a whiteboard that cannot be read or
// saved and a request body that cannot be read.
func TestHostRoute_WhiteboardFailures(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	put := func(body string) *httptest.ResponseRecorder {
		return callRoute(t, h.PutWhiteboard, http.MethodPut, "/api/whiteboard", body)
	}
	wantResponse(t, put(`{"elements":[]}`), http.StatusOK, "ok")
	wantResponse(t, callWithBrokenBody(h.PutWhiteboard, http.MethodPut, "/api/whiteboard", errors.New("connection reset")), http.StatusBadRequest, "invalid_body")
	wantResponse(t, callWithBrokenBody(h.PutWhiteboard, http.MethodPut, "/api/whiteboard", &http.MaxBytesError{Limit: 1}), http.StatusRequestEntityTooLarge, "body_too_large")
	get := callRoute(t, h.GetWhiteboard, http.MethodGet, "/api/whiteboard", "")
	wantResponse(t, get, http.StatusOK, `{"elements":[]}`)

	replaceWithDir(t, h.whiteboardFile())
	if rec := callRoute(t, h.GetWhiteboard, http.MethodGet, "/api/whiteboard", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("read status = %d, want 500", rec.Code)
	}
	if rec := put(`{}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("save status = %d, want 500", rec.Code)
	}
	replaceWithFile(t, filepath.Dir(h.whiteboardFile()))
	if rec := put(`{}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("save status without a folder = %d, want 500", rec.Code)
	}
}

// TestHostRoute_SystemPromptFailures refuses a broken body and reports an
// override that cannot be removed.
func TestHostRoute_SystemPromptFailures(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	names := decodeResponse[[]systemPromptResponse](t, callRoute(t, h.ListSystemPrompts, http.MethodGet, "/api/system-prompts", ""))
	name := names[0].Name
	wantResponse(t, callRoute(t, h.UpdateSystemPrompt, http.MethodPut, "/", "{", "name", name), http.StatusBadRequest, "invalid_body")

	replaceWithDir(t, filepath.Join(h.configDir, "prompts", name+".tmpl"))
	if rec := callRoute(t, h.DeleteSystemPrompt, http.MethodDelete, "/", "", "name", name); rec.Code != http.StatusInternalServerError {
		t.Errorf("delete status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// TestHostRoute_ArtifactFolders lists no artifact below hidden and dependency
// folders, and serves neither a folder nor a request without a path.
func TestHostRoute_ArtifactFolders(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	for _, path := range []string{"artifacts/a.html", "artifacts/.cache/b.html", "artifacts/node_modules/c.html", "artifacts/dir.html/d.html"} {
		writeTestSpec(t, ws, path, "<p>page</p>")
	}
	h := newStaticWorkspaceHandler(t, []string{ws})
	list := decodeResponse[struct {
		Artifacts []ArtifactInfo `json:"artifacts"`
	}](t, callRoute(t, h.ListArtifacts, http.MethodGet, "/api/artifacts", ""))
	got := map[string]bool{}
	for _, a := range list.Artifacts {
		got[a.Path] = true
	}
	if len(got) != 2 || !got["a.html"] || !got["dir.html/d.html"] {
		t.Errorf("listed %v, want a.html and dir.html/d.html", got)
	}
	for _, path := range []string{"", "dir.html"} {
		wantResponse(t, serveArtifact(t, h, path), http.StatusNotFound, "")
	}
}
