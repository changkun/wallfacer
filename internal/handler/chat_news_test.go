// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// aNewsTime is enough for the agent of a chat to hear of what has just happened.
const aNewsTime = 2 * time.Minute

// hears runs a test on a chat whose agent has answered once, and hears of its tasks from then on.
// The clock is not the real one.
func hears(t *testing.T, test func(t *testing.T, a *asked)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newAsked(t)
		a.answers("Hello.")
		a.h.StartAutomation(t.Context())
		test(t, a)
	})
}

// hers makes a task that comes from the chat, in a status.
func (a *asked) hers(title string, status store.TaskStatus) uuid.UUID {
	a.t.Helper()
	task, err := a.store.CreateTaskWithOptions(a.t.Context(), store.TaskCreateOptions{
		Title: title, Prompt: title + ".", FromChat: &store.ChatOrigin{Chat: a.chat, Proposal: title},
	})
	if err != nil {
		a.t.Fatal(err)
	}
	if status != store.TaskStatusBacklog {
		a.becomes(task.ID, status)
	}
	return task.ID
}

func (a *asked) becomes(id uuid.UUID, status store.TaskStatus) {
	a.t.Helper()
	if err := a.store.ForceUpdateTaskStatus(a.t.Context(), id, status); err != nil {
		a.t.Fatal(err)
	}
}

// willSay has the agent answer what it is asked next.
func (a *asked) willSay(texts ...string) {
	a.agent.mu.Lock()
	defer a.agent.mu.Unlock()
	for _, text := range texts {
		a.agent.turns = append(a.agent.turns, scriptedTurn{stdout: agentReply("s1", text)})
	}
}

// reads is what the console does when the chat is on the screen.
func (a *asked) reads() {
	a.t.Helper()
	wantResponse(a.t, callRoute(a.t, a.h.PatchAgentSession, http.MethodPatch, "/x", `{"state":"read"}`, "id", a.chat), http.StatusOK, `"id"`)
}

// wantTurns checks how often the agent has been asked, after the time that news takes.
func (a *asked) wantTurns(what string, want int) {
	a.t.Helper()
	time.Sleep(aNewsTime)
	synctest.Wait()
	if got := len(a.agent.launches()); got != want {
		a.t.Fatalf("%s, the agent was asked %d times, want %d", what, got, want)
	}
}

// news returns the tasks that the last answer is about, each with its state.
func (a *asked) news() (all []string) {
	a.t.Helper()
	messages := a.messages(a.t)
	for _, n := range messages[max(0, len(messages)-2)].News {
		all = append(all, n.Title+" "+string(n.State))
	}
	return all
}

// TestChatNews_OneTurn has tasks that end within a minute be one turn, which only reads, and
// whose answer stands below a line with those tasks.
func TestChatNews_OneTurn(t *testing.T) {
	hears(t, func(t *testing.T, a *asked) {
		a.willSay("One waits for a decision.")
		waits := a.hers("Export the week", store.TaskStatusWaiting)
		if err := a.store.UpdateTaskResult(t.Context(), waits, "With or without running entries?", "s9", "end_turn", 2); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Second)
		a.hers("Close the file", store.TaskStatusFailed)
		a.wantTurns("after two tasks have stopped", 2)

		asked := a.agent.launches()[1]
		if asked.Permission != harness.PermissionReadOnly || asked.SessionID != "s1" {
			t.Errorf("the agent is asked with permission %v in session %q", asked.Permission, asked.SessionID)
		}
		for _, want := range []string{"Nobody has written.", waits.String()[:8] + " “Export the week” goes no further: Waiting for you", "> With or without running entries?", "“Close the file” goes no further: The task failed"} {
			if !strings.Contains(asked.Prompt, want) {
				t.Errorf("the prompt has no %q: %s", want, asked.Prompt)
			}
		}
		if got, want := a.news(), []string{"Export the week waits", "Close the file failed"}; !slices.Equal(got, want) {
			t.Errorf("the line above the answer names %q, want %q", got, want)
		}
		if last := a.messages(t)[3]; last.Role != "assistant" || last.Content != "One waits for a decision." {
			t.Errorf("the answer is %+v", last)
		}
		wantResponse(t, callRoute(t, a.h.ListAgentSessions, http.MethodGet, "/x", ""), http.StatusOK, `"unread":true`)
		a.reads()
		time.Sleep(2 * time.Hour)
		a.wantTurns("when nothing more has become of them", 2)
	})
}

// TestChatNews_Landed waits with what has landed until nothing of the chat is still to come. A
// task that nobody has started is not to come.
func TestChatNews_Landed(t *testing.T) {
	hears(t, func(t *testing.T, a *asked) {
		a.willSay("All of it has landed.")
		a.hers("Name the file", store.TaskStatusBacklog)
		first := a.hers("Export the week", store.TaskStatusInProgress)
		time.Sleep(time.Second)
		second := a.hers("Close the file", store.TaskStatusInProgress)
		a.becomes(first, store.TaskStatusDone)
		a.wantTurns("while one is at work", 1)
		a.becomes(second, store.TaskStatusDone)
		a.wantTurns("after the last one has landed", 2)
		if got, want := a.news(), []string{"Export the week landed", "Close the file landed"}; !slices.Equal(got, want) {
			t.Errorf("the line above the answer names %q, want %q", got, want)
		}
	})
}

// TestChatNews_SoonGone tells nothing of a task that goes on within the minute.
func TestChatNews_SoonGone(t *testing.T) {
	hears(t, func(_ *testing.T, a *asked) {
		task := a.hers("Export the week", store.TaskStatusWaiting)
		time.Sleep(40 * time.Second)
		a.becomes(task, store.TaskStatusInProgress)
		a.wantTurns("after the person had the task go on", 1)
	})
}

// TestChatNews_Limit ends after as many turns in a row as a task may take without its person, until
// the person writes.
func TestChatNews_Limit(t *testing.T) {
	hears(t, func(t *testing.T, a *asked) {
		for i := range 5 {
			a.willSay("One more waits.")
			a.hers(fmt.Sprint("Task ", i), store.TaskStatusWaiting)
			a.wantTurns("for a new task", i+2)
			a.reads()
		}
		a.hers("Export the week", store.TaskStatusWaiting)
		time.Sleep(3 * time.Hour)
		a.wantTurns("after five turns without the person", 6)
		a.answers("I see.")
		if prompt := a.agent.launches()[6].Prompt; !strings.Contains(prompt, `"Export the week": waiting`) {
			t.Errorf("the agent does not hear of the task with the message: %s", prompt)
		}
		a.willSay("It waits.")
		a.hers("Close the file", store.TaskStatusWaiting)
		a.wantTurns("after a message of the person", 8)
		if got, want := a.news(), []string{"Close the file waits"}; !slices.Equal(got, want) {
			t.Errorf("the line above the answer names %q, want %q", got, want)
		}
	})
}

// TestChatNews_Unread keeps news back while nobody has read what the agent said of the last one,
// and for an hour at most.
func TestChatNews_Unread(t *testing.T) {
	hears(t, func(_ *testing.T, a *asked) {
		a.willSay("One waits.", "Two wait.", "Three wait.")
		a.hers("Export the week", store.TaskStatusWaiting)
		a.wantTurns("for the first task", 2)
		a.hers("Close the file", store.TaskStatusWaiting)
		a.wantTurns("while the answer is unread", 2)
		a.reads()
		a.wantTurns("after it was read", 3)
		a.hers("Name the file", store.TaskStatusWaiting)
		a.wantTurns("while the next one is unread", 3)
		time.Sleep(time.Hour)
		a.wantTurns("an hour later", 4)
	})
}

// TestChatNews_Restart tells of what has ended just before the server did.
func TestChatNews_Restart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newAsked(t)
		a.answers("Hello.")
		a.hers("Export the week", store.TaskStatusWaiting)
		a.willSay("It waits.")
		b := newHandlerAsking(t, a.store, a.runner, a.configDir, a.h.Folders(), a.agent)
		b.StartAutomation(t.Context())
		a.wantTurns("after the start", 2)
	})
}

// sendsDuring has the person send a message to a chat while the agent answers.
func (a *asked) sendsDuring(chat string) scriptedTurn {
	return scriptedTurn{stdout: agentReply("s1", "Too late."), onLaunch: func() {
		wantResponse(a.t, callRoute(a.t, a.h.SendAgentMessage, http.MethodPost, "/x", `{"thread":"`+chat+`","message":"What is left?"}`), http.StatusAccepted, `"accepted"`)
	}}
}

// TestChatNews_GivesWay has the agent answer a person at once. The answer to a message in the same
// chat is one to the news as well; otherwise the news comes again below the line that is there.
func TestChatNews_GivesWay(t *testing.T) {
	for name, test := range map[string]struct {
		same  bool
		turns int
		says  []string // the chat, after the first message and its answer
	}{
		"in the same chat": {same: true, turns: 3, says: []string{"system", "user", "assistant Nothing."}},
		"in another chat":  {turns: 4, says: []string{"system", "assistant It waits."}},
	} {
		t.Run(name, func(t *testing.T) {
			hears(t, func(t *testing.T, a *asked) {
				chat := a.chat
				if !test.same {
					other, err := a.session.Sessions().Create("", "", agentsession.ResumeInfo{})
					if err != nil {
						t.Fatal(err)
					}
					chat = other.ID
				}
				a.agent.turns = []scriptedTurn{a.sendsDuring(chat)}
				a.willSay("Nothing.", "It waits.")
				a.hers("Export the week", store.TaskStatusWaiting)
				a.wantTurns("after a message has come between", test.turns)
				var says []string
				for _, m := range a.messages(t)[2:] {
					if m.Role == "assistant" {
						m.Role += " " + m.Content
					}
					says = append(says, m.Role)
				}
				if !slices.Equal(says, test.says) {
					t.Errorf("the chat has %q, want %q", says, test.says)
				}
			})
		})
	}
}

// TestChatNews_Stopped does not begin again what the person has stopped.
func TestChatNews_Stopped(t *testing.T) {
	hears(t, func(_ *testing.T, a *asked) {
		a.agent.turns = []scriptedTurn{{stdout: agentSays("The"), exitCode: -1, onLaunch: func() { a.session.Interrupt("") }}}
		a.hers("Export the week", store.TaskStatusWaiting)
		a.wantTurns("after the person has stopped the answer", 2)
		a.reads()
		a.wantTurns("later", 2)
	})
}

// TestChatNews_Never has no turn where nobody would read it or nothing may begin without a person.
func TestChatNews_Never(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, a *asked){
		"in an archived chat": func(t *testing.T, a *asked) {
			if err := a.session.Sessions().Archive(a.chat); err != nil {
				t.Fatal(err)
			}
		},
		"in a closed project": func(t *testing.T, a *asked) {
			made, err := a.store.Projects().Create("Export", "")
			if err == nil {
				err = a.session.Sessions().MoveToProject(a.chat, made.ID)
			}
			if err == nil {
				_, err = a.store.Projects().Change(made.ID, project.Change{Closed: new(true)})
			}
			if err != nil {
				t.Fatal(err)
			}
		},
		"under a rule": func(t *testing.T, a *asked) {
			folder := a.h.Folders()[0]
			testrepo.Init(t, folder)
			testrepo.AtHost(t, folder, "git@github.com:acme/tally.git", false)
			book, err := rules.Open(t.TempDir(), func() []string { return []string{"computer"} }, a.h.RepositoryOf)
			if err == nil {
				_, err = book.Take("computer", rules.Given{Organization: "Acme", Rules: rules.Rules{Repositories: []string{"github.com/acme/*"}, Alone: rules.AloneNothing}})
			}
			if err != nil {
				t.Fatal(err)
			}
			a.h.SetRules(book)
		},
		"in a chat of before": func(t *testing.T, a *asked) {
			_, conversation := a.thread(t)
			session, err := conversation.LoadSession()
			if err == nil {
				session.Heard = nil
				err = conversation.SaveSession(session)
			}
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				a := newAsked(t)
				a.answers("Hello.")
				prepare(t, a)
				a.h.StartAutomation(t.Context())
				a.hers("Export the week", store.TaskStatusWaiting)
				a.wantTurns(name, 1)
			})
		})
	}
}

// TestChatNews_AtTheTask leaves a person alone who has written to the task itself, unless the agent
// of the chat did it for them.
func TestChatNews_AtTheTask(t *testing.T) {
	for name, test := range map[string]struct {
		from  store.Sender
		turns int
	}{
		"the person":            {store.Sender{Kind: store.FromPerson}, 1},
		"the agent of the chat": {store.Sender{Kind: store.FromPerson, Chat: "c1"}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			hears(t, func(t *testing.T, a *asked) {
				a.willSay("It waits.")
				task := a.hers("Export the week", store.TaskStatusInProgress)
				if err := a.store.InsertEvent(t.Context(), task, store.EventTypeMessage, store.Message{ID: uuid.New(), From: test.from, Text: "Go on."}); err != nil {
					t.Fatal(err)
				}
				a.becomes(task, store.TaskStatusWaiting)
				a.wantTurns("after a word of "+name, test.turns)
			})
		})
	}
}
