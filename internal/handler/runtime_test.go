// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestGetRuntimeStatus_ValidJSON verifies the response is valid JSON with
// the required top-level keys.
func TestGetRuntimeStatus_ValidJSON(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/debug/runtime", nil)
	w := httptest.NewRecorder()
	h.api.GetRuntimeStatus(w, req)

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}

	requiredKeys := []string{"goroutines", "go_goroutine_count", "go_heap_alloc_bytes", "task_states", "active_containers", "timestamp"}
	for _, key := range requiredKeys {
		if _, ok := resp[key]; !ok {
			t.Errorf("expected key %q in response, not found; keys: %v", key, resp)
		}
	}
}

// TestGetRuntimeStatus_GoroutinesIsSlice verifies goroutines is a JSON array.
func TestGetRuntimeStatus_GoroutinesIsSlice(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/debug/runtime", nil)
	w := httptest.NewRecorder()
	h.api.GetRuntimeStatus(w, req)

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if _, ok := resp["goroutines"].([]any); !ok {
		t.Errorf("expected goroutines to be a JSON array, got %T: %v", resp["goroutines"], resp["goroutines"])
	}
}

// The list names what the handlers have started themselves, next to the work of
// the runner.
func TestGetRuntimeStatus_NamesTheHandlersOwnWork(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	release := make(chan struct{})
	h.GoBackground("own-work", func() { <-release })
	defer close(release)

	w := httptest.NewRecorder()
	h.api.GetRuntimeStatus(w, httptest.NewRequest(http.MethodGet, "/api/debug/runtime", nil))

	var resp runtimeStatusResponse
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(resp.Goroutines, "own-work") {
		t.Errorf("goroutines = %q, want own-work among them", resp.Goroutines)
	}
}
