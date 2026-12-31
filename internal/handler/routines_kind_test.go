// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// TestPatchRoutineTask_RejectsStatusChange ensures the generic
// PATCH …/tasks/{id} refuses to mutate a routine card's lifecycle
// state. Users must go through …/routines instead (Schedule editing
// lives there, and cards are never meant to run themselves).
func TestPatchRoutineTask_RejectsStatusChange(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	routine, err := h.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:                 "pause me",
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 3600,
		RoutineEnabled:         true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	body := map[string]any{"status": string(store.TaskStatusInProgress)}
	bodyBytes, _ := json.Marshal(body, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+routine.ID.String(), strings.NewReader(string(bodyBytes)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.UpdateTask(rec, req, routine.ID)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}

	got, _ := h.Store.GetTask(ctx, routine.ID)
	if got.Status != store.TaskStatusBacklog {
		t.Fatalf("routine status drifted to %q", got.Status)
	}
}
