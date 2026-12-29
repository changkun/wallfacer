// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestAgentTurn_TellsOfWhatAMessageNames names tasks and a spec in the messages of a chat. The
// agent learns how each is and where, once for as long as nothing has changed.
func TestAgentTurn_TellsOfWhatAMessageNames(t *testing.T) {
	t.Parallel()
	folder := withSpecs(t, t.TempDir())
	writeSpecFile(t, folder, "export.md", "Export format")
	f := newTurnFixture(t, []string{folder}, scriptedTurn{stdout: agentReply("s1", "One.")}, scriptedTurn{stdout: agentReply("s1", "Two.")}, scriptedTurn{stdout: agentReply("s1", "Three.")})
	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Title: "Export the week", Prompt: "seed"})
	if err != nil {
		t.Fatal(err)
	}
	id, copied := task.ID.String(), t.TempDir()
	set := func(status store.TaskStatus) {
		t.Helper()
		if err := f.store.ForceUpdateTaskStatus(t.Context(), task.ID, status); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{"/w/app": copied}, "task/x"); err != nil {
		t.Fatal(err)
	}
	set(store.TaskStatusInProgress)

	text := "Is [the export](task:" + id[:8] + "), or [this](task:" + id + "), as [the spec](spec:specs/export.md) wants? Not [that](task:99999999) or [that](spec:../secret.md)."
	f.sendAccepted(t, map[string]any{"message": text})
	first := f.agent.launches()[0].Prompt
	working := `The task "Export the week" (` + id[:8] + `): in_progress, works in ` + copied + "."
	if strings.Count(first, working) != 1 || strings.Count(first, `The spec "Export format" is in the file specs/export.md.`) != 1 || !strings.Contains(first, text) {
		t.Errorf("the agent is told %q, want the task and the spec once each, and the message as it is", first)
	}
	for _, unknown := range []string{"99999999): ", "secret.md."} {
		if strings.Contains(first, unknown) {
			t.Errorf("the agent is told of %q, which nobody knows: %q", unknown, first)
		}
	}

	f.sendAccepted(t, map[string]any{"message": text})
	if second := f.agent.launches()[1].Prompt; strings.Contains(second, "The task ") || strings.Contains(second, "The spec ") {
		t.Errorf("the agent is told again what it knows: %q", second)
	}

	set(store.TaskStatusWaiting)
	f.sendAccepted(t, map[string]any{"message": text})
	if third := f.agent.launches()[2].Prompt; !strings.Contains(third, `(`+id[:8]+`): waiting, works in `) || strings.Contains(third, "The spec ") {
		t.Errorf("the agent is told %q, want only that the task waits by now", third)
	}
}

// TestAgentTurn_TellsNothingOfATaskOfOthers names the task of another person.
func TestAgentTurn_TellsNothingOfATaskOfOthers(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "One.")}, scriptedTurn{stdout: agentReply("s1", "Two.")})
	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Title: "A secret", Prompt: "seed", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	for i, person := range []string{"bob", "alice"} {
		rec := askAs(person, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"How is [it](task:`+task.ID.String()[:8]+`)?"}`)
		wantResponse(t, rec, http.StatusAccepted, `"accepted"`)
		waittest.For(t, testwait.Limit, func() bool { return f.session.BusyThreadID() == "" && f.session.LogReader("") == nil })
		if told := strings.Contains(f.agent.launches()[i].Prompt, "A secret"); told != (person == "alice") {
			t.Errorf("the agent of %s is told of the task of alice: %t", person, told)
		}
	}
}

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
