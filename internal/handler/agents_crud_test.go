// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func postAgentJSON(t *testing.T, h *Board, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPost, "/api/agents", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.api.CreateAgent(rec, req)
	return rec
}

func TestCreateAgent_RejectsBuiltinShadow(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	rec := postAgentJSON(t, h, map[string]any{
		"slug":  "impl",
		"title": "Shadow",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateAgent_BuiltinReturns409(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	body, _ := json.Marshal(map[string]any{"title": "tampered"}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPut, "/api/agents/impl", bytes.NewReader(body))
	req.SetPathValue("slug", "impl")
	rec := httptest.NewRecorder()
	h.api.UpdateAgent(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}

func TestDeleteAgent_BuiltinReturns409(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/agents/impl", nil)
	req.SetPathValue("slug", "impl")
	rec := httptest.NewRecorder()
	h.api.DeleteAgent(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}
