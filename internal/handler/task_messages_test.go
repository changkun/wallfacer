// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// What a person says reaches the agent in every state of a task that was not
// cancelled: it starts a turn where nothing runs, and waits for the next one
// elsewhere.
func TestMessages_InEveryState(t *testing.T) {
	t.Parallel()
	for status, answer := range map[store.TaskStatus]string{
		store.TaskStatusBacklog:    "waits",
		store.TaskStatusInProgress: "waits",
		store.TaskStatusCommitting: "waits",
		store.TaskStatusWaiting:    "resumed",
		store.TaskStatusFailed:     "resumed",
		store.TaskStatusDone:       "resumed",
	} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			id := a.seed(t, status, "sess-1")
			wantReply(t, a.post(id, "/feedback", `{"message":"also the docs"}`), http.StatusOK, answer)

			task := a.task(t, id)
			if len(task.Inbox) != 1 || task.Inbox[0].Text != "also the docs" || task.Inbox[0].From.Kind != store.FromPerson {
				t.Errorf("the task holds %+v, want the message", task.Inbox)
			}
			run, started := a.r.run(id)
			if started != (answer == "resumed") {
				t.Fatalf("started = %v for the answer %q", started, answer)
			}
			if started && (task.Status != store.TaskStatusInProgress || run != agentRun{"also the docs", "sess-1"}) {
				t.Errorf("the task is %s and its agent was told %+v", task.Status, run)
			}
			if !started && task.Status != status {
				t.Errorf("the task is %s, want it to stay %s", task.Status, status)
			}
		})
	}
}

// A message can be taken back until the agent has it, and its turn can be ended
// so that it has it sooner.
func TestMessages_TakenBackOrReadNow(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusInProgress, "sess-1")
	wantReply(t, a.post(id, "/feedback", `{"message":"never mind"}`), http.StatusOK, "waits")
	message := taskPath(id) + "/messages/" + a.task(t, id).Inbox[0].ID.String()
	wantReply(t, a.do(http.MethodDelete, message, ""), http.StatusOK, "ok")
	if left := a.task(t, id).Inbox; len(left) != 0 {
		t.Errorf("%d messages left, want none", len(left))
	}
	wantReply(t, a.do(http.MethodDelete, message, ""), http.StatusConflict, `"code":"task_message_gone"`)
	wantReply(t, a.do(http.MethodDelete, taskPath(id)+"/messages/x", ""), http.StatusBadRequest, `"code":"invalid_id"`)

	wantReply(t, a.post(id, "/feedback", `{"message":"stop, that is the wrong file"}`), http.StatusOK, "waits")
	wantReply(t, a.post(id, "/stop", ""), http.StatusOK, "stopping")
	if got := a.r.KillCalls(); len(got) != 1 || got[0] != id {
		t.Errorf("stopped %v, want the agent of the task", got)
	}
}

// A person can stop a task for good: what is said to it waits until they go on with it.
func TestMessages_AStoppedTaskWaitsForItsPerson(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusInProgress, "sess-1")
	wantReply(t, a.post(id, "/feedback", `{"message":"also the docs"}`), http.StatusOK, "waits")
	wantReply(t, a.post(id, "/stop", `{"wait":true}`), http.StatusOK, "stopping")
	if got := a.r.KillCalls(); len(got) != 1 || got[0] != id {
		t.Errorf("stopped %v, want the agent of the task", got)
	}
	if next, err := a.s.EndTurn(t.Context(), id, 5); next != store.TaskStatusWaiting || err != nil {
		t.Fatalf("the task is %q after the turn, %v, want it to wait", next, err)
	}
	a.switchOn(t, "autosubmit")
	if task := a.task(t, id); task.Status != store.TaskStatusWaiting || task.FailureCategory != store.FailureCategoryStopped || len(task.Inbox) != 1 {
		t.Errorf("the task is %s, category %q, with %d messages, want it to stand still", task.Status, task.FailureCategory, len(task.Inbox))
	}
	wantReply(t, a.post(id, "/stop", `{"wait":true}`), http.StatusConflict, `"code":"task_not_running"`)
	wantReply(t, a.post(id, "/resume", ""), http.StatusOK, "resumed")
	if task := a.task(t, id); task.Status != store.TaskStatusInProgress || task.FailureCategory != "" {
		t.Errorf("the task is %s, category %q after Resume", task.Status, task.FailureCategory)
	}
}

// A failed test is told to the agent up to three times. A reply of automation
// does not count as one of a person, which begins the count again.
func TestMessages_AutomationGivesUpOnATestThatKeepsFailing(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	rounds := 0
	for ; rounds < 5; rounds++ {
		a.failTests(t, id, "signs are not read", 1)
		a.switchOn(t, "autoimplement")
		if a.status(t, id) == store.TaskStatusWaiting {
			break
		}
	}
	if rounds != 2 {
		t.Errorf("automation went on %d times, want it to stop at the third failure in a row", rounds)
	}
	wantReply(t, a.post(id, "/feedback", `{"message":"read them from the left"}`), http.StatusOK, "resumed")
	if n := a.task(t, id).TestFailCount; n != 0 {
		t.Errorf("%d failures are counted after a person wrote", n)
	}
}
