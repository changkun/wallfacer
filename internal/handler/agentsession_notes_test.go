// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/store"
)

// TestChat_KnowsTheNotes checks what the agent of a chat is told of the notes, in one
// about specs and in one about a task: where they are, as soon as there is one, and
// nothing once the workspace keeps them to its people.
func TestChat_KnowsTheNotes(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	task, err := c.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "a parser"})
	if err != nil {
		t.Fatal(err)
	}
	chats := []string{
		c.chat("A", agentsession.ResumeInfo{}),
		c.chat("B", agentsession.ResumeInfo{FocusedTask: task.ID.String()}),
	}
	asked := 0
	tells := func(when string, want bool) {
		t.Helper()
		for _, chat := range chats {
			c.send(chat, "hello", "accepted")
			asked++
			answer := c.answers(asked, "hello")
			answer.end()
			c.free()
			if got := strings.Contains(answer.prompt, "index.md"); got != want {
				t.Errorf("%s the agent is told %q", when, answer.prompt)
			}
		}
	}
	tells("without a note", false)
	if _, err := c.h.Notes().Create(notes.New{Title: "Plan"}); err != nil {
		t.Fatal(err)
	}
	tells("with a note", true)

	rec := callRoute(t, c.h.UpdateWorkspace, http.MethodPut, "/x", `{"notes_hidden":true}`, "id", c.h.id)
	wantResponse(t, rec, http.StatusOK, `"notes_hidden":true`)
	tells("in a workspace that keeps its notes to itself", false)
	rec = callRoute(t, c.h.UpdateWorkspace, http.MethodPut, "/x", `{"name":"A"}`, "id", c.h.id)
	wantResponse(t, rec, http.StatusOK, `"notes_hidden":true`)
}
