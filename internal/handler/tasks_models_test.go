// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// A task takes only a model that agents can run on this computer, and says what is missing
// for another one. Without a choice it can always be written: the settings decide when it
// starts.
func TestATaskTakesOnlyAModelThatIsReady(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	task, err := h.Store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "build a thing"})
	if err != nil {
		t.Fatal(err)
	}
	change := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.UpdateTask(w, httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(body)), task.ID)
		return w
	}
	const model, older, activity = `{"model":"gpt-5"}`, `{"sandbox":"codex"}`, `{"sandbox_by_activity":{"implementation":"codex"}}`
	for _, body := range []string{model, older, activity} {
		if w := change(body); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "OpenAI is not connected.") {
			t.Errorf("%s: %d %s, want what is missing", body, w.Code, w.Body)
		}
	}
	for _, body := range []string{`{"model":""}`, `{"model":"opus"}`} {
		if w := change(body); w.Code != http.StatusOK {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}

	w := httptest.NewRecorder()
	h.api.UpdateEnvConfig(w, httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(`{"openai_api_key":"sk-test"}`)))
	if w.Code != http.StatusNoContent {
		t.Fatalf("a key: %d %s", w.Code, w.Body)
	}
	for _, body := range []string{model, older, activity} {
		if w := change(body); w.Code != http.StatusOK {
			t.Errorf("%s: %d %s, want it with a key", body, w.Code, w.Body)
		}
	}
}
