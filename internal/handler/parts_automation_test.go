// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func (a *api) reaches(t *testing.T, id uuid.UUID, status store.TaskStatus) {
	t.Helper()
	testwait.For(t, func() bool { return a.status(t, id) == status })
}

func (a *api) ends(t *testing.T, id uuid.UUID, status store.TaskStatus) {
	t.Helper()
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, status))
}

// The parts of a task begin when nothing holds them, whatever the switch for the backlog says, and
// the agent that has split it goes on when none of them does.
func TestParts_BeginAndCallTheirLead(t *testing.T) {
	t.Parallel()
	a := newTalkingAPI(t, `{}`)
	lead := a.seed(t, store.TaskStatusInProgress, "lead")
	first := a.seedPart(t, lead, "first", store.TaskStatusBacklog)
	second := a.seedPart(t, lead, "second", store.TaskStatusBacklog)
	last := a.seedPart(t, lead, "last", store.TaskStatusBacklog, first, second)
	a.reaches(t, first, store.TaskStatusInProgress)
	a.reaches(t, second, store.TaskStatusInProgress)
	a.ends(t, lead, store.TaskStatusWaiting)
	a.ends(t, first, store.TaskStatusDone)
	a.passes(t)
	if a.status(t, last) != store.TaskStatusBacklog || a.status(t, lead) != store.TaskStatusWaiting {
		t.Errorf("last is %s and its lead %s, although second works", a.status(t, last), a.status(t, lead))
	}
	a.ends(t, second, store.TaskStatusDone)
	a.reaches(t, last, store.TaskStatusInProgress)
	a.ends(t, last, store.TaskStatusDone)
	testwait.For(t, func() bool { _, ran := a.r.run(lead); return ran })
	if run, _ := a.r.run(lead); run.session != "lead" || !strings.Contains(run.prompt, "- first is done.\n- second is done.\n- last is done.") {
		t.Errorf("the lead goes on with %+v, want what has become of its parts", run)
	}
}

// A part whose failure passes begins again by itself.
func TestParts_AreTriedAgain(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	lead := a.seed(t, store.TaskStatusWaiting, "lead")
	part := a.seedPart(t, lead, "part", store.TaskStatusInProgress)
	a.automate(t)
	must(t, a.s.SetTaskFailureCategory(t.Context(), part, store.FailureCategoryContainerCrash))
	a.ends(t, part, store.TaskStatusFailed)
	a.reaches(t, part, store.TaskStatusInProgress)
	if got := a.task(t, part); got.AutoRetryCount != 1 || a.status(t, lead) != store.TaskStatusWaiting {
		t.Errorf("the part was tried again %d times, and its lead is %s", got.AutoRetryCount, a.status(t, lead))
	}
}

// With one place, what has begun goes on before new work: the lead that is asked, then a part, then
// the backlog.
func TestParts_ComeBeforeTheBacklog(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	lead := a.seed(t, store.TaskStatusWaiting, "lead")
	task := a.seed(t, store.TaskStatusBacklog, "")
	asks := a.seedPart(t, lead, "asks", store.TaskStatusWaiting)
	part := a.seedPart(t, lead, "part", store.TaskStatusBacklog)
	question := a.ask(t, asks, lead)
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"max_parallel":1}`), http.StatusOK, "")
	wantReply(t, a.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, `"autoimplement":true`)
	a.automate(t)

	order := []uuid.UUID{lead, asks, part, task}
	for i, id := range order {
		a.reaches(t, id, store.TaskStatusInProgress)
		for _, later := range order[i+1:] {
			if a.status(t, later) == store.TaskStatusInProgress {
				t.Errorf("%d and a later one work at the same time", i)
			}
		}
		switch id {
		case lead:
			must(t, a.s.Send(t.Context(), lead, asks, store.Message{ID: uuid.New(), Answers: question, Text: "Yes."}))
			_, err := a.s.GiveMessages(t.Context(), lead, 2)
			must(t, err)
			a.ends(t, id, store.TaskStatusWaiting)
		case asks, part:
			a.ends(t, id, store.TaskStatusDone)
			if id == part { // the lead is called again before the task begins
				a.reaches(t, lead, store.TaskStatusInProgress)
				a.ends(t, lead, store.TaskStatusDone)
			}
		}
	}
}

// A part can end while the same pass still looks for work. Its lead has not gone on in this pass,
// because what another task has written to it is no reason to, and is called by the end of the part.
func TestParts_ThatEndAtOnceComeBeforeTheBacklogToo(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	lead := a.seed(t, store.TaskStatusWaiting, "lead")
	task := a.seed(t, store.TaskStatusBacklog, "")
	part := a.seedPart(t, lead, "part", store.TaskStatusBacklog)
	must(t, a.s.Send(t.Context(), a.seed(t, store.TaskStatusCommitting, "s"), lead, store.Message{ID: uuid.New(), Text: "I change pace.py too."}))
	a.r.onRun = func(id uuid.UUID) {
		if id == part {
			a.ends(t, id, store.TaskStatusDone)
		}
	}
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"max_parallel":1}`), http.StatusOK, "")
	a.switchOn(t, "autoimplement") // is one pass, and nothing else looks for work
	if is := a.status(t, part); is != store.TaskStatusDone {
		t.Fatalf("the part is %s", is)
	}
	if is := a.status(t, task); is != store.TaskStatusBacklog {
		t.Errorf("the task of the backlog is %s and has taken the place of the lead", is)
	}
	a.switchOn(t, "autoimplement")
	if is := a.status(t, lead); is != store.TaskStatusInProgress {
		t.Errorf("the lead is %s", is)
	}
}

// Where nothing starts without a person, no part does.
func TestParts_UnderARuleAgainstStarts(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newManagedAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{Alone: rules.AloneNothing})
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"max_parallel":0}`), http.StatusOK, "")
	lead := a.seed(t, store.TaskStatusWaiting, "lead")
	part := a.seedPart(t, lead, "part", store.TaskStatusBacklog)
	a.automate(t)
	for range 2 { // the second is looked at after all that the first pass has found
		witness := a.seed(t, store.TaskStatusWaiting, "s")
		_, err := a.s.Post(t.Context(), witness, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "go on"})
		must(t, err)
		a.reaches(t, witness, store.TaskStatusInProgress)
	}
	if got := a.status(t, part); got != store.TaskStatusBacklog {
		t.Errorf("the part is %s", got)
	}
	a.says(t, rules.Rules{Alone: rules.AloneStart})
	a.passes(t)
	a.reaches(t, part, store.TaskStatusInProgress)
}

// Work that has open parts is not accepted by itself, although its agent has ended its turn.
func TestSubmit_ATaskWithParts(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newManagedAPI(t, repo)
	lead := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/lead"))
	part := a.seedPart(t, lead, "part", store.TaskStatusCancelled)
	open := a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, addWorktree(t, repo, "task/open"))
	a.seedPart(t, open, "part", store.TaskStatusInProgress)
	a.switchOn(t, "autosubmit")
	if a.status(t, lead) != store.TaskStatusCommitting || a.status(t, open) != store.TaskStatusWaiting {
		t.Errorf("the task whose part is %s is %s, and that with an open one %s", a.status(t, part), a.status(t, lead), a.status(t, open))
	}
}

// The person is not told of a task that waits for its parts, and is when they get no further.
func TestNeeds_ATaskWithParts(t *testing.T) {
	const parser = "add a parser"
	for name, test := range map[string]struct {
		part store.TaskStatus
		why  string
	}{
		"works":  {store.TaskStatusInProgress, ""},
		"queued": {store.TaskStatusBacklog, ""},
		"stands": {store.TaskStatusWaiting, "A part of the task is not finished. Send it a message to continue"},
	} {
		t.Run(name, func(t *testing.T) {
			waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
				lead := a.seed(t, store.TaskStatusInProgress, "lead")
				part := a.seedPart(t, lead, "part", store.TaskStatusBacklog)
				if test.part != store.TaskStatusBacklog {
					time.Sleep(aMoment) // it has begun by itself
					a.ends(t, part, test.part)
				}
				_, err := a.s.GiveMessages(t.Context(), lead, 2)
				must(t, err)
				a.ends(t, lead, store.TaskStatusWaiting)
				if test.why != "" { // it is called once more, and does nothing about it
					time.Sleep(aMoment)
					_, err := a.s.GiveMessages(t.Context(), lead, 3)
					must(t, err)
					a.ends(t, lead, store.TaskStatusWaiting)
				}
				time.Sleep(aMoment)
				if test.why == "" {
					wantTold(t, told())
					return
				}
				wantTold(t, told(), notice.Notice{Title: parser, Text: test.why + " · parser", Path: "/board?task=" + lead.String(), Workspace: a.ws, Waits: true})
			})
		})
	}
}
