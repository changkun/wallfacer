// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// TestThreadRoute_NoFolder changes the chats of a workspace that has no folder
// left.
func TestThreadRoute_NoFolder(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, nil)
	const unavailable = "no_workspace"
	wantResponse(t, callRoute(t, h.CreateAgentSession, http.MethodPost, "/api/agent/sessions", "{}"), http.StatusServiceUnavailable, unavailable)
	wantResponse(t, callRoute(t, h.PatchAgentSession, http.MethodPatch, "/api/agent/sessions/x", `{"state":"archived"}`, "id", "x"), http.StatusServiceUnavailable, unavailable)
	wantResponse(t, callRoute(t, h.DeleteAgentSession, http.MethodDelete, "/api/agent/sessions/x", "", "id", "x"), http.StatusServiceUnavailable, unavailable)
}

// TestThreadRoute_ChatsNotOpened asks for the chats of a workspace whose chats
// cannot be opened. No answer looks as if there were none.
func TestThreadRoute_ChatsNotOpened(t *testing.T) {
	t.Parallel()
	folders, configDir := []string{t.TempDir()}, t.TempDir()
	chats := store.AgentSessionsRoot(configDir)
	if err := os.MkdirAll(chats, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chats, workspacetest.DataKey), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHandler(t, store.None(), &runnertest.MockRunner{}, configDir, folders, nil)
	const before = "8d2b6f0e-6c0f-4a51-9d0a-3f2f7f0f7f01"

	ofChat := "?thread=" + before
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"list":     callRoute(t, h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", ""),
		"create":   callRoute(t, h.CreateAgentSession, http.MethodPost, "/api/agent/sessions", "{}"),
		"rename":   callRoute(t, h.PatchAgentSession, http.MethodPatch, "/api/agent/sessions/"+before, `{"name":"New"}`, "id", before),
		"send":     callRoute(t, h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"hi"}`),
		"messages": callRoute(t, h.GetAgentMessages, http.MethodGet, "/api/agent/messages"+ofChat, ""),
		"clear":    callRoute(t, h.ClearAgentMessages, http.MethodDelete, "/api/agent/messages"+ofChat, ""),
		"undo":     callRoute(t, h.UndoPlanningRound, http.MethodPost, "/api/agent/undo"+ofChat, ""),
	} {
		t.Run(name, func(t *testing.T) { wantResponse(t, rec, http.StatusInternalServerError, "chats_not_opened") })
	}
}

// TestThreadRoute_RefusedRequests lists the thread requests that change nothing.
func TestThreadRoute_RefusedRequests(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	h, tm := f.h, f.session.Sessions()
	first := tm.ActiveID()
	archived, err := tm.Create("Old", "", agentsession.ResumeInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if err := tm.Archive(archived.ID); err != nil {
		t.Fatal(err)
	}
	before := tm.List(true)

	create := func(body string) *httptest.ResponseRecorder {
		return callRoute(t, h.CreateAgentSession, http.MethodPost, "/api/agent/sessions", body)
	}
	patch := func(id, body string) *httptest.ResponseRecorder {
		return callRoute(t, h.PatchAgentSession, http.MethodPatch, "/api/agent/sessions/"+id, body, "id", id)
	}
	cases := []struct {
		name string
		rec  *httptest.ResponseRecorder
		code int
		text string
	}{
		{"create from broken JSON", create("{"), http.StatusBadRequest, "invalid_body"},
		{"create for a malformed task id", create(`{"focused_task":"7"}`), http.StatusBadRequest, "invalid_id"},
		{"patch with broken JSON", patch(first, "{"), http.StatusBadRequest, "invalid_body"},
		{"rename to blanks", patch(first, `{"name":"  "}`), http.StatusBadRequest, "chat_name_missing"},
		{"rename an unknown thread", patch("nope", `{"name":"New"}`), http.StatusNotFound, "chat_not_found"},
		{"archive an unknown thread", patch("nope", `{"state":"archived"}`), http.StatusNotFound, "chat_not_found"},
		{"activate an archived thread", patch(archived.ID, `{"state":"active"}`), http.StatusConflict, "chat_archived"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wantResponse(t, tc.rec, tc.code, tc.text) })
	}
	if after := tm.List(true); !slices.Equal(after, before) {
		t.Errorf("threads changed from %+v to %+v", before, after)
	}
}

// TestThreadRoute_DamagedStorage damages the files behind the threads. A thread
// whose files cannot be read is listed as a spec thread, and a thread that
// cannot be created is an error.
func TestThreadRoute_DamagedStorage(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	tm := f.session.Sessions()
	badSession, _ := f.thread(t)
	if err := os.WriteFile(filepath.Join(f.dir, "threads", badSession, "session.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	noFolder, err := tm.Create("No folder", "", agentsession.ResumeInfo{})
	if err != nil {
		t.Fatal(err)
	}
	replaceWithFile(t, filepath.Join(f.dir, "threads", noFolder.ID))

	list := decodeResponse[struct {
		Threads []struct {
			Name   string `json:"name"`
			Mode   string `json:"mode"`
			TaskID string `json:"task_id"`
		} `json:"threads"`
	}](t, callRoute(t, f.h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", ""))
	if len(list.Threads) != 2 {
		t.Fatalf("listed %d threads, want both", len(list.Threads))
	}
	for _, th := range list.Threads {
		if th.Mode != "spec" || th.TaskID != "" {
			t.Errorf("thread %q listed as mode %q task %q, want a spec thread", th.Name, th.Mode, th.TaskID)
		}
	}

	replaceWithFile(t, filepath.Join(f.dir, "threads"))
	rec := callRoute(t, f.h.CreateAgentSession, http.MethodPost, "/api/agent/sessions", `{"name":"New"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("create without a threads folder = %d, want 500", rec.Code)
	}
	if n := len(tm.List(true)); n != 2 {
		t.Errorf("%d threads after the failed create, want 2", n)
	}
}
