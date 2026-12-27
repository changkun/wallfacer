// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/store"
)

// A reply in a chat about somebody else's task goes on when another person
// stops the agent or writes to it. No answer names the chat or the task.
func TestAgentSession_BusyForAnotherPerson(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	task, err := h.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "secret", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	session := agentsession.New(agentsession.Config{Folders: h.Folders, Fingerprint: "open", ConfigDir: t.TempDir()})
	h.agentSession = session
	hidden, err := session.Sessions().Create("a secret chat", "", agentsession.ResumeInfo{FocusedTask: task.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	open, err := session.Sessions().Create("a chat", "", agentsession.ResumeInfo{})
	if err != nil {
		t.Fatal(err)
	}
	turn, free := session.Begin(hidden.ID)
	if !free {
		t.Fatal("the agent is busy")
	}
	t.Cleanup(turn.End)

	send := `{"message":"x","thread":"` + open.ID + `"}`
	for _, ask := range []struct {
		fn                         http.HandlerFunc
		method, target, body, want string
	}{
		{h.StopAgentSession, http.MethodDelete, "/api/agent", "", `"chat_agent_elsewhere"`},
		{h.SendAgentMessage, http.MethodPost, "/api/agent/messages", send, `"waits"`},
		{h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", "", `"busy_thread_id":""`},
	} {
		got := askAs("bob", ask.fn, ask.method, ask.target, ask.body).Body.String()
		if !strings.Contains(got, ask.want) || strings.Contains(got, hidden.ID) || strings.Contains(got, task.ID.String()) || strings.Contains(got, "secret") {
			t.Errorf("%s %s answers %s, want %s", ask.method, ask.target, got, ask.want)
		}
	}
	if session.BusyThreadID() != hidden.ID {
		t.Error("the reply was stopped")
	}

	if got := askAs("alice", h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", "").Body.String(); !strings.Contains(got, `"busy_thread_id":"`+hidden.ID) {
		t.Errorf("the owner is not told which chat is busy: %s", got)
	}
	if got := askAs("alice", h.StopAgentSession, http.MethodDelete, "/api/agent", "").Body.String(); !strings.Contains(got, `"stopped":true`) {
		t.Errorf("the owner cannot stop the agent: %s", got)
	}
}
