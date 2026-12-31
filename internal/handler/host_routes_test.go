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
	h, kept := newTestHandlerWithPrompts(t)
	names := decodeResponse[[]systemPromptResponse](t, callRoute(t, h.api.ListSystemPrompts, http.MethodGet, "/api/system-prompts", ""))
	name := names[0].Name
	wantResponse(t, callRoute(t, h.api.UpdateSystemPrompt, http.MethodPut, "/", "{", "name", name), http.StatusBadRequest, "invalid_body")

	replaceWithDir(t, filepath.Join(kept.PromptsDir(), name+".tmpl"))
	if rec := callRoute(t, h.api.DeleteSystemPrompt, http.MethodDelete, "/", "", "name", name); rec.Code != http.StatusInternalServerError {
		t.Errorf("delete status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}
