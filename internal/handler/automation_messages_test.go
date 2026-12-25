// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store"
)

// newTalkingAPI starts a server whose tasks have room to talk to each other. rules
// are the fields of the workspace that a test is about.
func newTalkingAPI(t *testing.T, rules string) *api {
	t.Helper()
	a := newManagedAPI(t, t.TempDir())
	a.automate(t)
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"max_parallel":0}`), http.StatusOK, "")
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, rules), http.StatusOK, "")
	return a
}

// ask has the agent of one task ask another one.
func (a *api) ask(t *testing.T, from, to uuid.UUID) (question uuid.UUID) {
	t.Helper()
	question = uuid.New()
	must(t, a.s.Send(t.Context(), from, to, store.Message{ID: question, Text: "Is it Find now?", Asks: true}))
	return question
}

// passes returns when the messages that wait at this moment were looked at.
func (a *api) passes(t *testing.T) {
	t.Helper()
	witness := a.seed(t, store.TaskStatusWaiting, "s")
	a.ask(t, a.seed(t, store.TaskStatusCommitting, "s"), witness)
	waittest.For(t, waitLimit, func() bool { return a.status(t, witness) == store.TaskStatusInProgress })
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), witness, store.TaskStatusCancelled))
}

// What the agent of a task asks another one is read at once where nothing runs, and
// with the next turn elsewhere. Of a task that is over nobody reads it, and whoever
// asks is told what became of it instead.
func TestMessages_AQuestionInEveryState(t *testing.T) {
	t.Parallel()
	for status, told := range map[store.TaskStatus]string{
		store.TaskStatusBacklog:    "",
		store.TaskStatusInProgress: "",
		store.TaskStatusCommitting: "",
		store.TaskStatusWaiting:    "",
		store.TaskStatusDone:       "is done, and has changed nothing",
		store.TaskStatusFailed:     "has failed",
		store.TaskStatusCancelled:  "was cancelled",
	} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			a := newTalkingAPI(t, `{}`)
			asking, id := a.seed(t, store.TaskStatusWaiting, "asks"), a.seed(t, status, "sess-1")
			question := a.ask(t, asking, id)
			a.passes(t)

			run, started := a.r.run(id)
			if started != (status == store.TaskStatusWaiting) || started && run != (agentRun{"Is it Find now?", "sess-1"}) {
				t.Errorf("started %v with %+v", started, run)
			}
			if !started && a.status(t, id) != status {
				t.Errorf("the task is %s, want it to stay %s", a.status(t, id), status)
			}
			answer, answered := a.r.run(asking)
			if answered != (told != "") || !strings.Contains(answer.prompt, told) {
				t.Errorf("the task that asked was started %v with %q, want %q", answered, answer.prompt, told)
			}
			if open := a.task(t, asking).Asked; (len(open) == 0) != answered || !answered && open[0].ID != question {
				t.Errorf("open questions: %+v", open)
			}
		})
	}
}

// Whoever asks a task that ends before it has answered is told so, too.
func TestMessages_TheTaskThatWasAskedEnds(t *testing.T) {
	t.Parallel()
	a := newTalkingAPI(t, `{}`)
	asking, id := a.seed(t, store.TaskStatusWaiting, "asks"), a.seed(t, store.TaskStatusInProgress, "sess-1")
	a.ask(t, asking, id)
	wantReply(t, a.patch(id, `{"status":"cancelled"}`), http.StatusOK, "")
	waittest.For(t, waitLimit, func() bool { _, started := a.r.run(asking); return started })
	if run, _ := a.r.run(asking); !strings.Contains(run.prompt, "was cancelled") || !strings.Contains(run.prompt, "Is it Find now?") {
		t.Errorf("the task that asked was told %q", run.prompt)
	}
}

// Tasks that always ask each other stop after some turns until a person writes. The
// workspace says after how many.
func TestMessages_TurnsWithoutAPerson(t *testing.T) {
	t.Parallel()
	for body, limit := range map[string]int{`{}`: 5, `{"max_turns_alone":2}`: 2} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()
			a := newTalkingAPI(t, body)
			asking, id := a.seed(t, store.TaskStatusCommitting, "asks"), a.seed(t, store.TaskStatusWaiting, "sess-1")
			turn := func() {
				t.Helper()
				waittest.For(t, waitLimit, func() bool { return a.status(t, id) == store.TaskStatusInProgress })
				_, err := a.s.GiveMessages(t.Context(), id, 1)
				must(t, err)
				must(t, a.s.MessagesRead(t.Context(), id))
				_, err = a.s.EndTurn(t.Context(), id, limit)
				must(t, err)
			}
			for range limit {
				a.ask(t, asking, id)
				turn()
			}
			a.ask(t, asking, id)
			a.passes(t)
			if got := a.task(t, id); got.Status != store.TaskStatusWaiting || got.Alone != limit {
				t.Fatalf("status %s after %d turns, want it to wait for its person after %d", got.Status, got.Alone, limit)
			}
			wantReply(t, a.post(id, "/feedback", `{"message":"answer it"}`), http.StatusOK, "resumed")
			turn()
			a.ask(t, asking, id)
			turn()
		})
	}
}

// A question needs a free place, as a task of the backlog does, and has it as soon
// as another task ends.
func TestMessages_AQuestionWaitsForRoom(t *testing.T) {
	t.Parallel()
	a := newTalkingAPI(t, `{"max_parallel":1}`)
	busy, id := a.seed(t, store.TaskStatusInProgress, "s"), a.seed(t, store.TaskStatusWaiting, "sess-1")
	a.ask(t, busy, id)
	// What a person writes does not wait for a place, so this shows that a pass is over.
	spoken := a.seed(t, store.TaskStatusCommitting, "s")
	wantReply(t, a.post(spoken, "/feedback", `{"message":"also the docs"}`), http.StatusOK, "waits")
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), spoken, store.TaskStatusDone))
	waittest.For(t, waitLimit, func() bool { return a.status(t, spoken) == store.TaskStatusInProgress })
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Fatalf("status = %s while there is no room", got)
	}
	for _, over := range []uuid.UUID{spoken, busy} {
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), over, store.TaskStatusCancelled))
	}
	waittest.For(t, waitLimit, func() bool { return a.status(t, id) == store.TaskStatusInProgress })
}

// What a person wrote before the server stopped is read when the next one runs.
func TestMessages_WaitForTheNextServer(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusCommitting, "sess-1")
	wantReply(t, a.post(id, "/feedback", `{"message":"also the docs"}`), http.StatusOK, "waits")
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	next := a.restart(t)
	next.automate(t)
	waittest.For(t, waitLimit, func() bool { return slices.Contains(next.r.RunCalls(), id) })
	if run, _ := next.r.run(id); run != (agentRun{"also the docs", "sess-1"}) {
		t.Errorf("the agent was told %+v", run)
	}
}

// Work whose agent waits for an answer is not finished, so automation neither tests
// nor accepts it.
func TestAutomation_LeavesWorkThatWaitsForAnAnswer(t *testing.T) {
	t.Parallel()
	for _, watcher := range []string{"autotest", "autosubmit"} {
		t.Run(watcher, func(t *testing.T) {
			t.Parallel()
			repo, _ := newClone(t)
			a := newAPI(t)
			asks := a.seedWith(t, store.TaskStatusWaiting, "s", repo, addWorktree(t, repo, "task/asks"))
			finished := a.seedWith(t, store.TaskStatusWaiting, "s", repo, addWorktree(t, repo, "task/finished"))
			a.ask(t, asks, a.seed(t, store.TaskStatusBacklog, ""))
			a.switchOn(t, watcher)
			if got := a.status(t, finished); got == store.TaskStatusWaiting {
				t.Error("the finished work still waits")
			}
			if got := a.status(t, asks); got != store.TaskStatusWaiting {
				t.Errorf("status = %s, want the task to wait for its answer", got)
			}
		})
	}
}
