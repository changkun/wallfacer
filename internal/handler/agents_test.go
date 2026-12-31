// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestListAgents_ReturnsBuiltins asserts every built-in role shows up
// with a non-empty slug and title, and that the one that does a task
// may change files.
func TestListAgents_ReturnsBuiltins(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	req := httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	w := httptest.NewRecorder()
	h.api.ListAgents(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got []AgentResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != len(agents.BuiltinAgents) {
		t.Fatalf("len = %d, want %d", len(got), len(agents.BuiltinAgents))
	}

	bySlug := map[string]AgentResponse{}
	for _, a := range got {
		if a.Slug == "" {
			t.Errorf("empty slug in response")
		}
		if a.Title == "" {
			t.Errorf("%s: empty title", a.Slug)
		}
		if !a.Builtin {
			t.Errorf("%s: expected builtin=true", a.Slug)
		}
		if a.PromptTmpl != "" {
			t.Errorf("%s: ListAgents must omit prompt_tmpl", a.Slug)
		}
		bySlug[a.Slug] = a
	}
	if impl := bySlug[agents.Implementation.Slug]; !slices.Contains(impl.Capabilities, agents.CapWorkspaceWrite) || impl.EveryTask {
		t.Errorf("%+v, want one that changes files and can be in a workflow", impl)
	}
}

// TestGetAgent_ReturnsPromptBody checks that the single-agent endpoint
// populates the prompt template body for a role that owns one.
func TestGetAgent_ReturnsPromptBody(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	req := httptest.NewRequest(http.MethodGet, "/api/agents/title", nil)
	req.SetPathValue("slug", "title")
	w := httptest.NewRecorder()
	h.api.GetAgent(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var got AgentResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Slug != "title" {
		t.Errorf("slug = %q, want title", got.Slug)
	}
	if got.PromptTmpl == "" {
		t.Error("prompt_tmpl is empty; expected the rendered title template")
	}
}

// TestGetAgent_ImplementationHasNoPromptBody confirms roles without a
// standalone template (implementation) return an empty prompt_tmpl.
func TestGetAgent_ImplementationHasNoPromptBody(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	req := httptest.NewRequest(http.MethodGet, "/api/agents/impl", nil)
	req.SetPathValue("slug", "impl")
	w := httptest.NewRecorder()
	h.api.GetAgent(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got AgentResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.PromptTmpl != "" {
		t.Errorf("prompt_tmpl = %q, want empty", got.PromptTmpl)
	}
}
