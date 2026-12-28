// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"path/filepath"
	"testing"
)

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
