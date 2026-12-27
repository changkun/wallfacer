// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// TestTaskFromChat makes a task of a proposal of a chat. The same proposal is one task, also
// when it is asked for twice at once, and the agent of the chat learns how the task is.
func TestTaskFromChat(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "Here.")}, scriptedTurn{stdout: agentReply("s1", "Done.")})
	chat, _ := f.thread(t)
	f.sendAccepted(t, map[string]any{"message": "what is there to do?"})

	propose := func(proposal string) *store.Task {
		t.Helper()
		body := `{"title":"Reject an empty title","prompt":"See spec.go:12.","from_chat":{"chat":"` + chat + `","proposal":"` + proposal + `"}}`
		rec := callRoute(t, f.h.CreateTask, http.MethodPost, "/x", body)
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Errorf("a proposal is answered with %d %s", rec.Code, rec.Body)
		}
		var task store.Task
		if err := json.Unmarshal(rec.Body.Bytes(), &task, jsonopt.Read); err != nil {
			t.Error(err)
		}
		return &task
	}
	var pressed sync.WaitGroup
	for range 4 {
		pressed.Go(func() { propose("a1") })
	}
	pressed.Wait()
	first := propose("a1")
	if tasks := f.store.ListTasks(t.Context(), true); len(tasks) != 1 || *first.FromChat != (store.ChatOrigin{Chat: chat, Proposal: "a1"}) {
		t.Fatalf("a proposal became %d tasks, the last one from %+v", len(tasks), first.FromChat)
	}
	if propose("a2").ID == first.ID {
		t.Error("another proposal is the same task")
	}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	copied := t.TempDir()
	must(f.store.UpdateTaskWorktrees(t.Context(), first.ID, map[string]string{"/w/app": copied}, "task/x"))
	must(f.store.ForceUpdateTaskStatus(t.Context(), first.ID, store.TaskStatusWaiting))
	f.sendAccepted(t, map[string]any{"message": "how is it going?"})
	if prompt := f.agent.launches()[1].Prompt; !strings.Contains(prompt, `"Reject an empty title": waiting, works in `+copied) {
		t.Errorf("the agent does not learn how its task is: %q", prompt)
	}

	// The chat has them all, also one that is no longer on the board.
	must(f.store.SetTaskArchived(t.Context(), first.ID, true))
	rec := callRoute(t, f.h.ListTasks, http.MethodGet, "/x?chat="+chat, "")
	if body := rec.Body.String(); strings.Count(body, `"from_chat"`) != 2 || !strings.Contains(body, first.ID.String()) {
		t.Errorf("the tasks of the chat are %s", body)
	}
	wantResponse(t, callRoute(t, f.h.ListTasks, http.MethodGet, "/x?chat=none", ""), http.StatusOK, "[]")

	// One in the trash is made again.
	must(f.store.DeleteTask(t.Context(), first.ID, ""))
	if propose("a1").ID == first.ID {
		t.Error("a deleted task is the answer to its proposal")
	}
}

func TestTaskFromChat_Refused(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	chat, _ := f.thread(t)
	for _, from := range []string{`{"chat":"none","proposal":"a"}`, `{"chat":"` + chat + `","proposal":""}`, `{"chat":"` + chat + `","proposal":"` + strings.Repeat("a", 101) + `"}`} {
		wantResponse(t, callRoute(t, f.h.CreateTask, http.MethodPost, "/x", `{"prompt":"p","from_chat":`+from+`}`), http.StatusBadRequest, "task_chat_invalid")
	}
	if n := len(f.store.ListTasks(t.Context(), true)); n != 0 {
		t.Errorf("%d tasks were made", n)
	}
}
