// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// To archive a task or to restore one is all that such a request does, whatever
// else it asks for. The settings in it are checked all the same.
func TestTaskChange_ArchiveAndRestoreStandAlone(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "sess-1")
	const more = `,"status":"backlog","prompt":"other","tags":["late"]}`
	untouched := func(archived bool) {
		t.Helper()
		if got := a.task(t, id); got.Archived != archived || got.Status != store.TaskStatusDone || got.Prompt != "add a parser" || len(got.Tags) != 0 {
			t.Errorf("task = archived %v, %s, %q, tags %v; want archived %v and the rest as it was", got.Archived, got.Status, got.Prompt, got.Tags, archived)
		}
	}
	wantReply(t, a.patch(id, `{"archived":true,"budget":{"minutes":-1}}`), http.StatusUnprocessableEntity, "task_setting_out_of_range")
	untouched(false)
	wantReply(t, a.patch(id, `{"archived":true`+more), http.StatusOK, `"archived":true`)
	untouched(true)
	must(t, a.s.DeleteTask(t.Context(), id, ""))
	wantReply(t, a.patch(id, `{"deleted":false,"archived":false`+more), http.StatusOK, `"archived":true`)
	untouched(true)
}

// The zero time is no time to start at.
func TestTaskChange_ZeroTimeClearsTheSchedule(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	wantReply(t, a.patch(id, `{"scheduled_at":"2099-01-01T00:00:00Z"}`), http.StatusOK, `"scheduled_at":"2099-01-01T00:00:00Z"`)
	wantReply(t, a.patch(id, `{"scheduled_at":"0001-01-01T00:00:00Z"}`), http.StatusOK, "")
	if at := a.task(t, id).ScheduledAt; at != nil {
		t.Errorf("scheduled at %v, want no schedule", at)
	}
}

// chatAbout makes a chat about the task and returns its id, and a function that
// tells whether it is archived.
func chatAbout(t *testing.T, a *api, task uuid.UUID) (id string, archived func() bool) {
	t.Helper()
	type chat struct {
		ID       string `json:"id"`
		Archived bool   `json:"archived"`
	}
	rec := a.do(http.MethodPost, "/agent/sessions", `{"name":"about the task","focused_task":"`+task.String()+`"}`)
	wantReply(t, rec, http.StatusCreated, "")
	id = decode[chat](t, rec).ID
	return id, func() bool {
		t.Helper()
		list := decode[struct {
			Threads []chat `json:"threads"`
		}](t, a.do(http.MethodGet, "/agent/sessions?includeArchived=true", "")).Threads
		at := slices.IndexFunc(list, func(c chat) bool { return c.ID == id })
		if at < 0 {
			t.Fatalf("the chat about the task is gone: %+v", list)
		}
		return list[at].Archived
	}
}

// A chat about a task is archived when the task leaves the statuses in which
// its prompt can still be discussed, and goes on when the task is retried.
func TestTaskChange_ChatsFollowTheStatus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		from, to store.TaskStatus
		archived bool
	}{
		{store.TaskStatusBacklog, store.TaskStatusInProgress, true},
		{store.TaskStatusWaiting, store.TaskStatusBacklog, false},
		{store.TaskStatusFailed, store.TaskStatusBacklog, false},
	} {
		t.Run(string(tc.from+" to "+tc.to), func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			id := a.seed(t, tc.from, "sess-1")
			_, archived := chatAbout(t, a, id)
			wantReply(t, a.patch(id, `{"status":"`+string(tc.to)+`"}`), http.StatusOK, `"status":"`+string(tc.to)+`"`)
			if got := archived(); got != tc.archived {
				t.Errorf("the chat is archived: %v, want %v", got, tc.archived)
			}
		})
	}
}

// The chats about a deleted task come back from the archive with it.
func TestTaskChange_RestoreBringsTheChatsBack(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "sess-1")
	_, archived := chatAbout(t, a, id)
	wantReply(t, a.do(http.MethodDelete, taskPath(id), ""), http.StatusNoContent, "")
	if !archived() {
		t.Error("the chat about a deleted task is not archived")
	}
	wantReply(t, a.patch(id, `{"deleted":false}`), http.StatusOK, id.String())
	if archived() {
		t.Error("the chat is still archived although the task is back")
	}
}

// busyAgent is a backend whose agent runs until done is closed.
type busyAgent struct {
	executor.Backend
	started, done chan struct{}
}

func (b busyAgent) Launch(context.Context, executor.Spec) (executor.Handle, error) {
	close(b.started)
	<-b.done
	return nil, errors.New("the agent has ended")
}

// While a chat writes the prompt of a task, the task can be cancelled but not
// moved. A request that would not move it is told so, and not to wait.
func TestTaskChange_BusyChatHoldsTheTask(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	agent := busyAgent{started: make(chan struct{}), done: make(chan struct{})}
	a.r.Backend = agent
	defer close(agent.done)
	chat, _ := chatAbout(t, a, id)
	wantReply(t, a.do(http.MethodPost, "/agent/messages", toJSON(t, map[string]any{"message": "shorter", "thread": chat, "focused_task": id})), http.StatusAccepted, "")
	testwait.Closed(t, agent.started)
	wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusConflict, `"details":{"thread_id":"`+chat+`"}`)
	wantReply(t, a.patch(id, `{"status":"backlog"}`), http.StatusConflict, `"code":"task_status_not_allowed"`)
	wantReply(t, a.patch(id, `{"status":"cancelled"}`), http.StatusOK, `"status":"cancelled"`)
}

// A task that cannot leave the trash stays there.
func TestTaskChange_FailedRestoreKeepsTheTaskInTheTrash(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	must(t, a.s.DeleteTask(t.Context(), id, ""))
	// A folder that is not empty cannot be removed as the file it stands for.
	tombstone := filepath.Join(a.s.DataDir(), id.String(), "tombstone.json")
	must(t, os.Remove(tombstone))
	must(t, os.MkdirAll(filepath.Join(tombstone, "in-the-way"), 0o750))
	wantReply(t, a.patch(id, `{"deleted":false}`), http.StatusInternalServerError, `"code":"task_not_saved"`)
	if len(a.s.DeletedTasks(t.Context(), nil)) != 1 {
		t.Error("the task is not in the trash any more")
	}
}

// A task that is deleted while it changes cannot be answered with.
func TestTaskChange_DeletedMeanwhile(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusInProgress, "")
	a.r.onStop = func(id uuid.UUID) { must(t, a.s.DeleteTask(t.Context(), id, "")) }
	wantReply(t, a.patch(id, `{"status":"cancelled"}`), http.StatusInternalServerError, `"code":"task_not_saved"`)
}

// A request whose status is refused changes nothing else either.
func TestTaskChange_RefusedAsAWhole(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	for status, code := range map[string]string{"done": "task_status_not_allowed", "in_progress": "task_start_needs_action"} {
		wantReply(t, a.patch(id, `{"status":"`+status+`","tags":["new"],"position":7}`), http.StatusConflict, `"code":"`+code+`"`)
		if task := a.task(t, id); len(task.Tags) != 0 || task.Position == 7 {
			t.Errorf("the refused change to %s stored tags %v and position %d", status, task.Tags, task.Position)
		}
	}
}

// A request can change a task and start it. The agent gets the task as changed.
func TestTaskChange_StartsAsChanged(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "sess-1")
	wantReply(t, a.patch(id, `{"status":"in_progress","prompt":"add a lexer","fresh_start":true}`), http.StatusOK, `"status":"in_progress"`)
	if run, _ := a.r.run(id); run != (agentRun{prompt: "add a lexer"}) {
		t.Errorf("the agent was asked %q in session %q, want the new prompt in a new session", run.prompt, run.session)
	}
}

// A task that is over runs again in one request.
func TestTaskChange_RunsAgain(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusFailed, "sess-1")
	wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusOK, `"status":"in_progress"`)
	if run, ok := a.r.run(id); !ok || run.session != "sess-1" {
		t.Errorf("run = %+v (%v), want one that goes on with the session", run, ok)
	}
}

// A move starts no agent for a task that waits, also not for one that is still marked as being
// tested: nobody would work on it.
func TestTaskChange_StoppedTestNeedsAnAction(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	must(t, a.s.UpdateTaskTestRun(t.Context(), id, true, ""))
	started := a.r.started()
	wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusConflict, `"code":"task_start_needs_action"`)
	if a.r.started() != started || a.status(t, id) != store.TaskStatusWaiting {
		t.Errorf("status = %s with %d more agents, want it to wait", a.status(t, id), a.r.started()-started)
	}
}

// The time a task waits for its user is over when the user retries it.
func TestTaskChange_RetryEndsTheWaiting(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	must(t, a.s.InsertEvent(t.Context(), id, store.EventTypeSpanStart, store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"}))
	wantReply(t, a.patch(id, `{"status":"backlog"}`), http.StatusOK, `"status":"backlog"`)
	spans := decode[struct {
		Spans []store.SpanResult `json:"spans"`
	}](t, a.get(id, "/spans")).Spans
	if len(spans) != 1 || spans[0].EndedAt.IsZero() {
		t.Errorf("spans = %+v, want the waiting with its end", spans)
	}
}
