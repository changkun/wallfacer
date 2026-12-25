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
)

// TestThreadRoute_NoAgentSession answers every thread request without an agent
// session: the list is empty, everything else is unavailable.
func TestThreadRoute_NoAgentSession(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	list := decodeResponse[map[string]any](t, callRoute(t, h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", ""))
	if threads, ok := list["threads"].([]any); !ok || len(threads) != 0 {
		t.Errorf("threads = %v, want an empty list", list["threads"])
	}

	const unavailable = "no_workspace"
	wantResponse(t, callRoute(t, h.CreateAgentSession, http.MethodPost, "/api/agent/sessions", "{}"), http.StatusServiceUnavailable, unavailable)
	wantResponse(t, callRoute(t, h.PatchAgentSession, http.MethodPatch, "/api/agent/sessions/x", `{"state":"archived"}`, "id", "x"), http.StatusServiceUnavailable, unavailable)
	wantResponse(t, callRoute(t, h.DeleteAgentSession, http.MethodDelete, "/api/agent/sessions/x", "", "id", "x"), http.StatusServiceUnavailable, unavailable)
}

// TestThreadRoute_ChatsNotOpened switches to a workspace whose chats cannot be
// opened. No request reaches the chats of the workspace before it, and none
// looks as if there were no chats.
func TestThreadRoute_ChatsNotOpened(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, nil)
	before, conversation := f.thread(t)
	if err := conversation.AppendMessage(agentsession.Message{Role: "user", Content: "of the first workspace"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.dir), "damaged"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.session.UpdateWorkspaces(nil, "damaged")

	ofChat := "?thread=" + before
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"list":     callRoute(t, f.h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", ""),
		"create":   callRoute(t, f.h.CreateAgentSession, http.MethodPost, "/api/agent/sessions", "{}"),
		"rename":   callRoute(t, f.h.PatchAgentSession, http.MethodPatch, "/api/agent/sessions/"+before, `{"name":"New"}`, "id", before),
		"send":     callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"hi"}`),
		"messages": callRoute(t, f.h.GetAgentMessages, http.MethodGet, "/api/agent/messages"+ofChat, ""),
		"clear":    callRoute(t, f.h.ClearAgentMessages, http.MethodDelete, "/api/agent/messages"+ofChat, ""),
		"undo":     callRoute(t, f.h.UndoPlanningRound, http.MethodPost, "/api/agent/undo"+ofChat, ""),
	} {
		t.Run(name, func(t *testing.T) { wantResponse(t, rec, http.StatusInternalServerError, "chats_not_opened") })
	}
	if kept, err := conversation.Messages(); err != nil || len(kept) != 1 {
		t.Errorf("the chat of the first workspace holds %v, %v, want its one message", kept, err)
	}
}

// TestThreadRoute_RefusedRequests lists the thread requests that change nothing.
func TestThreadRoute_RefusedRequests(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, nil)
	h, tm := f.h, f.session.Sessions()
	first := tm.ActiveID()
	archived, err := tm.Create("Old", agentsession.ResumeInfo{})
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
	f := newTurnFixture(t, nil)
	tm := f.session.Sessions()
	badSession, _ := f.thread(t)
	if err := os.WriteFile(filepath.Join(f.dir, "threads", badSession, "session.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	noFolder, err := tm.Create("No folder", agentsession.ResumeInfo{})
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
