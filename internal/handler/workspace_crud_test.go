// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/workspace"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestWorkspaceCRUDLifecycle creates, lists, opens, changes and deletes a
// workspace through the HTTP handlers.
func TestWorkspaceCRUDLifecycle(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	ws2 := t.TempDir()

	// Create.
	body, _ := json.Marshal(map[string]any{"name": "proj", "folders": []string{ws}}, jsonopt.Write)
	rec := httptest.NewRecorder()
	h.CreateWorkspace(rec, httptest.NewRequest(http.MethodPost, "/api/workspaces", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d: %s", rec.Code, rec.Body.String())
	}
	var created workspaceDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &created, jsonopt.Read); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.ID == "" || created.Name != "proj" || created.Org != "local" || created.OpenedAt != "" {
		t.Fatalf("unexpected created workspace: %+v", created)
	}

	// List contains it.
	lrec := httptest.NewRecorder()
	h.ListWorkspaces(lrec, httptest.NewRequest(http.MethodGet, "/api/workspaces", nil))
	var list struct {
		Workspaces []workspaceDTO `json:"workspaces"`
	}
	if err := json.Unmarshal(lrec.Body.Bytes(), &list, jsonopt.Read); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Workspaces) == 0 {
		t.Fatal("list returned no workspaces")
	}

	// Open it; the answer is its state, and it comes first in the list from now on.
	arec := httptest.NewRecorder()
	areq := httptest.NewRequest(http.MethodPost, "/api/workspaces/"+created.ID+"/open", nil)
	areq.SetPathValue("id", created.ID)
	h.OpenWorkspace(arec, areq)
	if arec.Code != http.StatusOK {
		t.Fatalf("open: got %d: %s", arec.Code, arec.Body.String())
	}
	if got := decodeResponse[workspaceState](t, arec).Workspace; got.ID != created.ID || got.OpenedAt == "" {
		t.Fatalf("opened %+v, want %q", got, created.ID)
	}

	// Edit folders (add ws2). Identity preserved.
	ubody, _ := json.Marshal(map[string]any{"folders": []string{ws, ws2}}, jsonopt.Write)
	urec := httptest.NewRecorder()
	ureq := httptest.NewRequest(http.MethodPut, "/api/workspaces/"+created.ID, bytes.NewReader(ubody))
	ureq.SetPathValue("id", created.ID)
	h.UpdateWorkspace(urec, ureq)
	if urec.Code != http.StatusOK {
		t.Fatalf("update: got %d: %s", urec.Code, urec.Body.String())
	}
	var updated workspaceDTO
	_ = json.Unmarshal(urec.Body.Bytes(), &updated, jsonopt.Read)
	if updated.ID != created.ID || len(updated.Folders) != 2 {
		t.Fatalf("update did not preserve identity: %+v", updated)
	}

	drec := httptest.NewRecorder()
	dreq := httptest.NewRequest(http.MethodDelete, "/api/workspaces/"+created.ID, nil)
	dreq.SetPathValue("id", created.ID)
	h.DeleteWorkspace(drec, dreq)
	if drec.Code != http.StatusOK {
		t.Fatalf("delete: got %d, want 200: %s", drec.Code, drec.Body.String())
	}
	// The workspace is gone from the registry.
	lrec2 := httptest.NewRecorder()
	h.ListWorkspaces(lrec2, httptest.NewRequest(http.MethodGet, "/api/workspaces", nil))
	var list2 struct {
		Workspaces []workspaceDTO `json:"workspaces"`
	}
	_ = json.Unmarshal(lrec2.Body.Bytes(), &list2, jsonopt.Read)
	for _, ws := range list2.Workspaces {
		if ws.ID == created.ID {
			t.Fatal("deleted workspace still listed")
		}
	}
}

// TestWorkspaceUpdate_Limits verifies per-workspace parallel overrides:
// a present field is applied, an absent field is left unchanged, and a present
// null clears the override.
func TestWorkspaceUpdate_Limits(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	body, _ := json.Marshal(map[string]any{"name": "A", "folders": []string{ws}}, jsonopt.Write)
	rec := httptest.NewRecorder()
	h.CreateWorkspace(rec, httptest.NewRequest(http.MethodPost, "/api/workspaces", bytes.NewReader(body)))
	var created workspaceDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &created, jsonopt.Read)

	put := func(payload string) workspaceDTO {
		r := httptest.NewRequest(http.MethodPut, "/api/workspaces/"+created.ID, bytes.NewReader([]byte(payload)))
		r.SetPathValue("id", created.ID)
		w := httptest.NewRecorder()
		h.UpdateWorkspace(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("update %s: %d %s", payload, w.Code, w.Body.String())
		}
		var dto workspaceDTO
		_ = json.Unmarshal(w.Body.Bytes(), &dto, jsonopt.Read)
		return dto
	}

	// Set max_parallel=2.
	d := put(`{"max_parallel":2}`)
	if d.MaxParallel == nil || *d.MaxParallel != 2 || d.MaxTestParallel != nil {
		t.Fatalf("after set max_parallel: %+v", d)
	}
	// Set max_test_parallel=1, max_parallel absent -> unchanged (still 2).
	d = put(`{"max_test_parallel":1}`)
	if d.MaxParallel == nil || *d.MaxParallel != 2 || d.MaxTestParallel == nil || *d.MaxTestParallel != 1 {
		t.Fatalf("absent field should be preserved: %+v", d)
	}
	// Clear max_parallel via null; max_test_parallel untouched.
	d = put(`{"max_parallel":null}`)
	if d.MaxParallel != nil || d.MaxTestParallel == nil || *d.MaxTestParallel != 1 {
		t.Fatalf("null should clear only max_parallel: %+v", d)
	}

	// The limit that counts is told as well, because the default is the server's.
	for _, tc := range []struct {
		body string
		want int
	}{{`{}`, 5}, {`{"max_turns_alone":2}`, 2}, {`{"max_turns_alone":0}`, 0}, {`{"max_turns_alone":null}`, 5}} {
		if d = put(tc.body); d.TurnsAlone != tc.want || (d.MaxTurnsAlone == nil) != (tc.want == 5) {
			t.Errorf("after %s: own limit %v, limit %d, want %d", tc.body, d.MaxTurnsAlone, d.TurnsAlone, tc.want)
		}
	}
}

// TestWorkspaceUpdate_UnusableLimit verifies that a limit that is not a whole
// number of at least 0 is refused, and that the request changes nothing then.
func TestWorkspaceUpdate_UnusableLimit(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	created, err := h.workspace.Create("A", []string{ws}, nil)
	if err != nil {
		t.Fatal(err)
	}
	two := 2
	if _, err := h.workspace.Update(created.ID, func(ws *workspace.Workspace) error { ws.MaxParallel, ws.MaxTestParallel = &two, &two; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"max_parallel", "max_test_parallel", "max_turns_alone"} {
		for _, value := range []string{"2.5", "-3", `"4"`, "true"} {
			r := httptest.NewRequest(http.MethodPut, "/api/workspaces/"+created.ID, strings.NewReader(`{"name":"B","`+field+`":`+value+`}`))
			r.SetPathValue("id", created.ID)
			w := httptest.NewRecorder()
			h.UpdateWorkspace(w, r)
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"field":"`+field+`"`) {
				t.Errorf("%s = %s: %d %s, want 422 that names the field", field, value, w.Code, w.Body)
			}
		}
	}
	got, _, err := h.workspace.WorkspaceByID(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "A" || got.MaxParallel == nil || *got.MaxParallel != 2 || got.MaxTestParallel == nil || *got.MaxTestParallel != 2 {
		t.Errorf("workspace = %+v, want it as it was", got)
	}
}

// TestWorkspaceUpdate_VisibilityIsolation verifies that a signed-in caller
// who cannot see an org-stamped workspace gets 404 (not found, no leak) on a
// mutation, while the owning org caller passes the guard.
func TestWorkspaceUpdate_VisibilityIsolation(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	const id = "ws-fixed-1"
	if err := workspace.SaveGroups(h.configDir, []workspace.Workspace{
		{ID: id, Folders: []string{ws}, DataKey: "deadbeefdeadbeef", CreatedBy: "owner", OrgID: "org-a"},
	}); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	rename, _ := json.Marshal(map[string]any{"name": "x"}, jsonopt.Write)

	// Personal caller (different principal) cannot see it: 404.
	preq := httptest.NewRequest(http.MethodPut, "/api/workspaces/"+id, bytes.NewReader(rename))
	preq = preq.WithContext(auth.WithIdentity(preq.Context(), &auth.Identity{Sub: "u", OrgID: ""}))
	preq.SetPathValue("id", id)
	prec := httptest.NewRecorder()
	h.UpdateWorkspace(prec, preq)
	if prec.Code != http.StatusNotFound {
		t.Fatalf("personal caller: got %d, want 404", prec.Code)
	}

	// Owning org caller passes the guard.
	oreq := httptest.NewRequest(http.MethodPut, "/api/workspaces/"+id, bytes.NewReader(rename))
	oreq = oreq.WithContext(auth.WithIdentity(oreq.Context(), &auth.Identity{Sub: "owner", OrgID: "org-a"}))
	oreq.SetPathValue("id", id)
	orec := httptest.NewRecorder()
	h.UpdateWorkspace(orec, oreq)
	if orec.Code != http.StatusOK {
		t.Fatalf("owner caller: got %d, want 200: %s", orec.Code, orec.Body.String())
	}
}

// changeWorkspace sends a change of a workspace and returns the answer.
func changeWorkspace(b *Board, id, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPut, "/api/workspaces/"+id, strings.NewReader(body))
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	b.UpdateWorkspace(w, r)
	return w
}

func TestWorkspaceUpdate_IsSavedAsAWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	created, err := h.workspace.Create("A", []string{ws}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"name":"B","folders":["/not/there"]}`,
		`{"name":"B","max_parallel":3,"folders":[]}`,
	} {
		if w := changeWorkspace(h, created.ID, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", body, w.Code, w.Body)
		}
	}
	got, _, err := h.workspace.WorkspaceByID(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "A" || got.MaxParallel != nil || !slices.Equal(got.Folders, []string{ws}) {
		t.Errorf("the workspace changed: %+v", got)
	}
}
