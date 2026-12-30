// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// newAlone is a chat in a project whose agents change the board by themselves.
func newAlone(t *testing.T) *asked {
	t.Helper()
	a := newAsked(t)
	if _, err := a.store.Projects().Change(project.First, project.Change{Alone: new(true)}); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Sessions().Rename(a.chat, "Plan the week"); err != nil {
		t.Fatal(err)
	}
	return a
}

// says returns what stands in the history of a task.
func (a *asked) says(id uuid.UUID) string {
	a.t.Helper()
	events, err := a.store.GetEvents(a.t.Context(), id)
	if err != nil {
		a.t.Fatal(err)
	}
	var all strings.Builder
	for _, e := range events {
		all.WriteString(string(e.Data) + "\n")
	}
	return all.String()
}

// TestChatChange_AloneOfATask has each change of a task done as soon as the answer is there, but
// for the one that throws work away. The task says that an agent did it.
func TestChatChange_AloneOfATask(t *testing.T) {
	t.Parallel()
	for kind, c := range changesOfTasks {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			a := newAlone(t)
			it := a.task("Export the week", c.status)
			other := a.task("Close the file", store.TaskStatusBacklog) // above it
			change := a.board(c.line(it, other))[0]
			if kind == "cancel" {
				if change.State != agentsession.ChangeOpen || c.done(a, it, other) {
					t.Fatalf("the work is thrown away without a press: %+v", change)
				}
				a.does(change.ID, "")
				if !c.done(a, it, other) {
					t.Error("a press does not cancel the task")
				}
				return
			}
			if change.State != agentsession.ChangeDone || !c.done(a, it, other) {
				t.Fatalf("the change is %+v, and the task %+v", change, a.now(it.ID))
			}
			if inbox := a.now(it.ID).Inbox; kind == "message" {
				if from := inbox[0].From; from.Chat != a.chat || from.Name != "Plan the week" {
					t.Errorf("the message is from %+v", from)
				}
			} else if said := a.says(it.ID); !strings.Contains(said, "The agent of the chat “Plan the week”") {
				t.Errorf("the task does not say that the agent of a chat did it: %s", said)
			}
			messages, runs := len(a.now(it.ID).Inbox), len(a.runner.RunCalls())
			a.changes()
			a.does(change.ID, "")
			if len(a.now(it.ID).Inbox) != messages || len(a.runner.RunCalls()) != runs {
				t.Error("it was done again when the answer was read again")
			}
			a.answers("Good.")
			if prompt := a.agent.launches()[1].Prompt; !strings.Contains(prompt, "- "+kind+" "+short(it)+": done\n") {
				t.Errorf("the agent does not hear that it is done: %q", prompt)
			}
		})
	}
}

// TestChatChange_AloneNewTasks makes the tasks of an answer in the order in which they can land,
// starts what is ready, and the rest when it is. The same proposal is not made again.
func TestChatChange_AloneNewTasks(t *testing.T) {
	t.Parallel()
	a := newAlone(t)
	const answer = "```task Export the week\nafter: Close the file\nAs CSV.\n```\n\n```task Close the file\nIt stays open.\n```"
	all := a.answers(answer)
	if len(all) != 2 || all[0].State != agentsession.ChangeDone || all[1].State != agentsession.ChangeDone || all[0].After[0].Task != all[1].Task {
		t.Fatalf("the changes are %+v", all)
	}
	second, first := a.now(uuid.MustParse(all[0].Task)), a.now(uuid.MustParse(all[1].Task))
	if first.Status != store.TaskStatusInProgress || !strings.Contains(a.says(first.ID), "The agent of the chat “Plan the week” created this task.") {
		t.Errorf("the first task is %s and says %s", first.Status, a.says(first.ID))
	}
	if second.Status != store.TaskStatusBacklog || second.StartsWhenReady != store.TriggerChat || !slices.Equal(second.DependsOn, []string{first.ID.String()}) {
		t.Errorf("the second task is %+v", second)
	}
	a.answers(answer)
	if n := len(a.store.ListTasks(t.Context(), true)); n != 2 {
		t.Errorf("the same answer has made %d tasks, want the 2 of before", n)
	}
	if err := a.store.ForceUpdateTaskStatus(t.Context(), first.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	a.h.tryAutoPromote(t.Context())
	if got := a.now(second.ID).Status; got != store.TaskStatusInProgress {
		t.Errorf("after the first one has landed, the second is %s", got)
	}
}

// TestChatChange_AloneRefused tells the agent and the person why something was not done. That is
// for good: nobody has decided about it.
func TestChatChange_AloneRefused(t *testing.T) {
	t.Parallel()
	a := newAlone(t)
	it := a.task("Export the week", store.TaskStatusInProgress)
	const why = "This task is no longer in the backlog."
	if c := a.board("start " + short(it))[0]; c.State != agentsession.ChangeRefused || c.Why != why {
		t.Errorf("the change is %+v", c)
	}
	a.answers("I see.")
	if prompt := a.agent.launches()[1].Prompt; !strings.Contains(prompt, "- start "+short(it)+": not done. "+why) {
		t.Errorf("the agent does not hear why: %q", prompt)
	}
}

// TestChatChange_AloneNever has nothing done without a press: where a rule of the organization
// lets nothing begin without a person, of an answer that was stopped, and in a chat about the
// prompt of a task, where a block can be a part of it.
func TestChatChange_AloneNever(t *testing.T) {
	t.Parallel()
	const answer = "```task Export the week\nAs CSV.\n```"
	for name, prepare := range map[string]func(t *testing.T, a *asked) (stdout string, sent map[string]any){
		"under a rule": func(t *testing.T, a *asked) (string, map[string]any) {
			book, err := rules.Open(t.TempDir(), func() []string { return []string{"computer"} })
			if err == nil {
				_, err = book.Take("computer", rules.Given{Organization: "Acme", Rules: rules.Rules{Repositories: []string{"github.com/acme/*"}, Alone: rules.AloneNothing}})
			}
			if err != nil {
				t.Fatal(err)
			}
			a.h.SetRules(book)
			return agentReply("s1", answer), nil
		},
		"stopped": func(_ *testing.T, a *asked) (string, map[string]any) {
			a.agent.turns = []scriptedTurn{{stdout: agentSays(answer), exitCode: -1, onLaunch: func() { a.session.Interrupt("") }}}
			return "", nil
		},
		"about a prompt": func(_ *testing.T, a *asked) (string, map[string]any) {
			return agentReply("s1", answer), map[string]any{"focused_task": a.task("Close the file", store.TaskStatusBacklog).ID.String()}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ws := t.TempDir()
			testrepo.Init(t, ws)
			testrepo.AtHost(t, ws, "git@github.com:acme/tally.git", false)
			f := newTurnFixture(t, []string{ws})
			chat, _ := f.thread(t)
			a := &asked{f, t, chat}
			if _, err := a.store.Projects().Change(project.First, project.Change{Alone: new(true)}); err != nil {
				t.Fatal(err)
			}
			stdout, sent := prepare(t, a)
			if stdout != "" {
				a.agent.turns = []scriptedTurn{{stdout: stdout}}
			}
			before := len(a.store.ListTasks(t.Context(), true))
			body := map[string]any{"message": "what is there to do?"}
			for k, v := range sent {
				body[k] = v
			}
			a.sendAccepted(t, body)
			var offered []agentsession.Change
			waittest.For(t, testwait.Limit, func() bool {
				for _, m := range a.messages(t) {
					offered = append(offered, m.Changes...)
				}
				return len(offered) > 0
			})
			if offered[0].State != agentsession.ChangeOpen || len(a.store.ListTasks(t.Context(), true)) != before {
				t.Fatalf("without a press the change is %+v", offered[0])
			}
			if got := a.does(offered[0].ID, "").Task; got.Title != "Export the week" {
				t.Errorf("a press makes the task %+v", got)
			}
		})
	}
}

// TestChatChange_AloneIsTold tells the agent what becomes of its changes, once and again when the
// person has chosen otherwise.
func TestChatChange_AloneIsTold(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	a.answers("One.")
	a.answers("Two.")
	if _, err := a.store.Projects().Change(project.First, project.Change{Alone: new(true)}); err != nil {
		t.Fatal(err)
	}
	a.answers("Three.")
	for i, want := range []string{"the person decides about each change", "", "are done when you have answered"} {
		prompt := a.agent.launches()[i].Prompt
		if want == "" && strings.Contains(prompt, "In this project, the") || !strings.Contains(prompt, want) {
			t.Errorf("message %d says %q, want %q in it", i+1, prompt, want)
		}
	}
	wantResponse(t, callRoute(t, a.h.ListProjects, http.MethodGet, "/x", ""), http.StatusOK, `"alone":true`)
}
