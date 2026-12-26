// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestGetConfig_ReportsToposUnusableWithoutModelCredential asserts the config
// response the harness pickers read carries the same verdict and sentence.
func TestGetConfig_ReportsToposUnusableWithoutModelCredential(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

	w := httptest.NewRecorder()
	h.GetConfig(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Usable  map[string]bool   `json:"sandbox_usable"`
		Reasons map[string]string `json:"sandbox_reasons"`
	}
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if usable, present := resp.Usable["topos"]; !present || usable {
		t.Errorf("sandbox_usable.topos = %v (present %v), want false", usable, present)
	}
	if got := resp.Reasons["topos"]; !strings.HasPrefix(got, "Claude is not connected.") {
		t.Errorf("sandbox_reasons.topos = %q, want what is missing", got)
	}
}
