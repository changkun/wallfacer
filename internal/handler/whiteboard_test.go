// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/whiteboard"
)

func getDrawing(t *testing.T, b *Board, id string) *httptest.ResponseRecorder {
	t.Helper()
	return callRoute(t, b.GetDrawing, http.MethodGet, "/", "", "id", id)
}

func saveDrawing(t *testing.T, b *Board, id, scene, startedFrom string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(scene))
	req.SetPathValue("id", id)
	req.Header.Set("If-Match", startedFrom)
	rec := httptest.NewRecorder()
	b.SaveDrawing(rec, req)
	return rec
}

func TestDrawing_IsKeptAsItCame(t *testing.T) {
	t.Parallel()
	b := newTestHandler(t)
	if first := getDrawing(t, b, whiteboard.First); first.Code != http.StatusOK || first.Body.Len() != 0 {
		t.Fatalf("a new whiteboard answers %d %q, want nothing", first.Code, first.Body)
	}
	const scene = `{"type":"excalidraw", "elements":[{"id":"a"}],"appState":{}}`
	wantResponse(t, saveDrawing(t, b, whiteboard.First, scene, ""), http.StatusOK, "ok")
	got := getDrawing(t, b, whiteboard.First)
	if got.Body.String() != scene || got.Header().Get("Content-Type") != "application/json" {
		t.Errorf("the drawing is %q of %q, want it as it came", got.Body, got.Header().Get("Content-Type"))
	}
	wantResponse(t, saveDrawing(t, b, whiteboard.First, "", ""), http.StatusBadRequest, "drawing_empty")
}

// Two windows have opened the same empty drawing. The second save is refused until its window
// has loaded what the first one drew.
func TestDrawing_InTwoWindows(t *testing.T) {
	t.Parallel()
	b := newTestHandler(t)
	opened := getDrawing(t, b, whiteboard.First).Header().Get("ETag")
	first := saveDrawing(t, b, whiteboard.First, `{"elements":["diamond"]}`, opened)
	wantResponse(t, first, http.StatusOK, "")
	wantResponse(t, saveDrawing(t, b, whiteboard.First, `{"elements":["ellipse"]}`, opened), http.StatusConflict, "drawing_changed")

	now := getDrawing(t, b, whiteboard.First)
	wantResponse(t, now, http.StatusOK, "diamond")
	if now.Header().Get("ETag") != first.Header().Get("ETag") {
		t.Error("a save and the read after it answer different versions")
	}
	wantResponse(t, saveDrawing(t, b, whiteboard.First, `{"elements":["diamond","ellipse"]}`, now.Header().Get("ETag")), http.StatusOK, "")
}

// A window that cannot bring both together saves its own version beside the other.
func TestDrawing_BesideAnother(t *testing.T) {
	t.Parallel()
	b := newTestHandler(t)
	wantResponse(t, saveDrawing(t, b, whiteboard.First, `{"elements":["diamond"]}`, ""), http.StatusOK, "")
	beside := func(id, scene string) *httptest.ResponseRecorder {
		return callRoute(t, b.SaveDrawingBeside, http.MethodPost, "/", scene, "id", id)
	}
	made := beside(whiteboard.First, `{"elements":["ellipse"]}`)
	wantResponse(t, made, http.StatusCreated, `"Drawing 1 2"`)
	var d whiteboard.Drawing
	if err := json.Unmarshal(made.Body.Bytes(), &d, jsonopt.Read); err != nil || d.Beside != whiteboard.First {
		t.Fatalf("the answer is %s (%v)", made.Body, err)
	}
	wantResponse(t, getDrawing(t, b, d.ID), http.StatusOK, "ellipse")
	wantResponse(t, getDrawing(t, b, whiteboard.First), http.StatusOK, "diamond")
	// What was drawn after that goes into the same one.
	more := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"elements":["ellipse","text"]}`))
	more.SetPathValue("id", whiteboard.First)
	more.Header.Set("If-Match", getDrawing(t, b, d.ID).Header().Get("ETag"))
	rec := httptest.NewRecorder()
	b.SaveDrawingBeside(rec, more)
	wantResponse(t, rec, http.StatusCreated, `"Drawing 1 2"`)
	wantResponse(t, getDrawing(t, b, d.ID), http.StatusOK, "text")
	wantResponse(t, beside(whiteboard.First, "{}"), http.StatusCreated, `"Drawing 1 3"`)

	wantResponse(t, beside("other", "{}"), http.StatusNotFound, "drawing_not_found")
	wantResponse(t, beside(whiteboard.First, ""), http.StatusBadRequest, "drawing_empty")
}

func TestDrawings_OfAWorkspace(t *testing.T) {
	t.Parallel()
	first, m, _ := newTestHandlerWithRealWorkspaceManager(t)
	ws, err := m.Create("", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := openTestBoard(t, first.Handler, ws.ID)

	made := callRoute(t, first.CreateDrawing, http.MethodPost, "/", `{"name":"The parts"}`)
	wantResponse(t, made, http.StatusCreated, "The parts")
	var d whiteboard.Drawing
	if err := json.Unmarshal(made.Body.Bytes(), &d, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, saveDrawing(t, first, d.ID, `{"of":"first"}`, ""), http.StatusOK, "")
	wantResponse(t, callRoute(t, first.RenameDrawing, http.MethodPatch, "/", `{"name":"Parts"}`, "id", d.ID), http.StatusOK, `"Parts"`)
	wantResponse(t, callRoute(t, first.ListDrawings, http.MethodGet, "/", ""), http.StatusOK, `"Parts"`)

	wantResponse(t, getDrawing(t, other, d.ID), http.StatusNotFound, "drawing_not_found")
	wantResponse(t, callRoute(t, first.DeleteDrawing, http.MethodDelete, "/", "", "id", d.ID), http.StatusNoContent, "")
	for _, gone := range []*httptest.ResponseRecorder{
		getDrawing(t, first, d.ID), saveDrawing(t, first, d.ID, "{}", ""),
		callRoute(t, first.DeleteDrawing, http.MethodDelete, "/", "", "id", d.ID),
		callRoute(t, first.RenameDrawing, http.MethodPatch, "/", `{"name":"Parts"}`, "id", d.ID),
	} {
		wantResponse(t, gone, http.StatusNotFound, "drawing_not_found")
	}
}

func TestDrawing_ThatCannotBeKept(t *testing.T) {
	t.Parallel()
	b := newTestHandler(t)
	save := func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("id", whiteboard.First)
		b.SaveDrawing(w, r)
	}
	wantResponse(t, callWithBrokenBody(save, http.MethodPut, "/", errors.New("connection reset")), http.StatusBadRequest, "invalid_body")
	wantResponse(t, callWithBrokenBody(save, http.MethodPut, "/", &http.MaxBytesError{Limit: 1}), http.StatusRequestEntityTooLarge, "body_too_large")
	wantResponse(t, callRoute(t, b.CreateDrawing, http.MethodPost, "/", `{"name":"a\nb"}`), http.StatusUnprocessableEntity, "drawing_name")
	for _, h := range []http.HandlerFunc{b.CreateDrawing, b.RenameDrawing} {
		wantResponse(t, callRoute(t, h, http.MethodPost, "/", "{", "id", whiteboard.First), http.StatusBadRequest, "")
	}

	wantResponse(t, saveDrawing(t, b, whiteboard.First, "{}", ""), http.StatusOK, "")
	file, err := b.drawings().File(whiteboard.First)
	if err != nil {
		t.Fatal(err)
	}
	replaceWithDir(t, file)
	wantResponse(t, getDrawing(t, b, whiteboard.First), http.StatusInternalServerError, "drawings_unreadable")
	wantResponse(t, saveDrawing(t, b, whiteboard.First, "{}", ""), http.StatusInternalServerError, "drawing_not_saved")

	replaceWithFile(t, filepath.Dir(filepath.Dir(file)))
	wantResponse(t, callRoute(t, b.ListDrawings, http.MethodGet, "/", ""), http.StatusInternalServerError, "drawings_unreadable")
	wantResponse(t, getDrawing(t, b, whiteboard.First), http.StatusInternalServerError, "drawings_unreadable")
	wantResponse(t, saveDrawing(t, b, whiteboard.First, "{}", ""), http.StatusInternalServerError, "drawing_not_saved")
	wantResponse(t, callRoute(t, b.CreateDrawing, http.MethodPost, "/", "{}"), http.StatusInternalServerError, "drawing_not_saved")
	wantResponse(t, callRoute(t, b.RenameDrawing, http.MethodPatch, "/", `{"name":"A"}`, "id", whiteboard.First), http.StatusInternalServerError, "drawing_not_saved")
	wantResponse(t, callRoute(t, b.DeleteDrawing, http.MethodDelete, "/", "", "id", whiteboard.First), http.StatusInternalServerError, "drawing_not_deleted")
}
