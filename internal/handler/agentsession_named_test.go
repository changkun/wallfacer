// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// TestGetTask_ByTheBeginningOfItsID reads a task as a text names it, and changes none by that name.
func TestGetTask_ByTheBeginningOfItsID(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	id := seedTask(t, f.store, store.TaskStatusDone)
	ask := func(method, named string, serve http.HandlerFunc) int {
		return callRoute(t, serve, method, "/x", "", "id", named).Code
	}
	get := func(w http.ResponseWriter, r *http.Request) { WithTask((*Board).GetTask)(f.h, w, r) }
	wantResponse(t, callRoute(t, get, http.MethodGet, "/x", "", "id", id[:8]), http.StatusOK, id)
	if code := ask(http.MethodGet, "99999999", get); code != http.StatusNotFound {
		t.Errorf("an unknown task is answered with %d", code)
	}
	if code := ask(http.MethodDelete, id[:8], get); code != http.StatusBadRequest {
		t.Errorf("a change by the beginning of an ID is answered with %d", code)
	}
}
