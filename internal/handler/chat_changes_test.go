// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// asked is a chat whose agent answers with changes of the board.
type asked struct {
	*turnFixture
	t    *testing.T
	chat string
}

func newAsked(t *testing.T) *asked {
	t.Helper()
	f := newTurnFixture(t, []string{t.TempDir()})
	chat, _ := f.thread(t)
	return &asked{f, t, chat}
}

// answers has the agent answer a message, and returns the changes of the answer as the console
// gets them.
func (a *asked) answers(text string) []agentsession.Change {
	a.t.Helper()
	a.agent.mu.Lock()
	a.agent.turns = append(a.agent.turns, scriptedTurn{stdout: agentReply("s1", text)})
	a.agent.mu.Unlock()
	a.sendAccepted(a.t, map[string]any{"message": "what is there to do?"})
	return a.changes()
}

// board has the agent answer with a block of changes.
func (a *asked) board(lines ...string) []agentsession.Change {
	a.t.Helper()
	return a.answers("Here.\n\n```board\n" + strings.Join(lines, "\n") + "\n```")
}

// changes returns those of the last answer.
func (a *asked) changes() []agentsession.Change {
	a.t.Helper()
	rec := callRoute(a.t, a.h.GetAgentMessages, http.MethodGet, "/x?thread="+a.chat, "")
	wantResponse(a.t, rec, http.StatusOK, "")
	all := decodeResponse[[]agentsession.Message](a.t, rec)
	return all[len(all)-1].Changes
}

func (a *asked) press(change, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return callRoute(a.t, a.h.DoChatChange, http.MethodPost, "/x", body, "id", a.chat, "change", change)
}

// does presses for a change that can be done.
func (a *asked) does(change, body string) chatChangeDone {
	a.t.Helper()
	rec := a.press(change, body)
	wantResponse(a.t, rec, http.StatusOK, `"change"`)
	return decodeResponse[chatChangeDone](a.t, rec)
}

// task makes a task that a person has written, in a status.
func (a *asked) task(title string, status store.TaskStatus) *store.Task {
	a.t.Helper()
	task, err := a.store.CreateTaskWithOptions(a.t.Context(), store.TaskCreateOptions{Title: title, Prompt: title + "."})
	if err == nil && status != store.TaskStatusBacklog {
		err = a.store.ForceUpdateTaskStatus(a.t.Context(), task.ID, status)
	}
	if err != nil {
		a.t.Fatal(err)
	}
	return task
}

func (a *asked) now(id uuid.UUID) *store.Task {
	a.t.Helper()
	task, err := a.store.GetTask(a.t.Context(), id)
	if err != nil {
		a.t.Fatal(err)
	}
	return task
}

func short(t *store.Task) string { return t.ID.String()[:8] }

// changesOfTasks are the lines that an agent writes about the task `it`, beside `other`, and what
// shows that each was done.
var changesOfTasks = map[string]struct {
	status store.TaskStatus // of the task before
	line   func(it, other *store.Task) string
	done   func(a *asked, it, other *store.Task) bool
}{
	"start": {store.TaskStatusBacklog,
		func(it, _ *store.Task) string { return "start " + short(it) },
		func(a *asked, it, _ *store.Task) bool {
			return a.now(it.ID).Status == store.TaskStatusInProgress && slices.Contains(a.runner.RunCalls(), it.ID)
		}},
	"message": {store.TaskStatusWaiting,
		func(it, _ *store.Task) string { return "message " + short(it) + ": Leave running entries out." },
		func(a *asked, it, _ *store.Task) bool {
			return slices.ContainsFunc(a.now(it.ID).Inbox, func(m store.Message) bool {
				return m.Text == "Leave running entries out." && m.From.Kind == store.FromPerson
			})
		}},
	"after": {store.TaskStatusBacklog,
		func(it, other *store.Task) string { return "after " + short(it) + ": " + short(other) },
		func(a *asked, it, other *store.Task) bool {
			return slices.Equal(a.now(it.ID).DependsOn, []string{other.ID.String()})
		}},
	"first": {store.TaskStatusBacklog,
		func(it, _ *store.Task) string { return "first " + short(it) },
		func(a *asked, it, other *store.Task) bool { return a.now(it.ID).Position < a.now(other.ID).Position }},
	"stop": {store.TaskStatusInProgress,
		func(it, _ *store.Task) string { return "stop " + short(it) },
		func(a *asked, it, _ *store.Task) bool {
			return a.now(it.ID).IsStopped() && slices.Contains(a.runner.KillCalls(), it.ID)
		}},
	"cancel": {store.TaskStatusWaiting,
		func(it, _ *store.Task) string { return "cancel " + short(it) },
		func(a *asked, it, _ *store.Task) bool { return a.now(it.ID).Status == store.TaskStatusCancelled }},
}

// TestChatChange_OfATask has a person press for each change of a task, and nothing happens before
// that. What was done is not done again.
func TestChatChange_OfATask(t *testing.T) {
	t.Parallel()
	for kind, c := range changesOfTasks {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			a := newAsked(t)
			it := a.task("Export the week", c.status)
			other := a.task("Close the file", store.TaskStatusBacklog) // above it
			all := a.board(c.line(it, other))
			if len(all) != 1 || string(all[0].Kind) != kind || all[0].State != agentsession.ChangeOpen || all[0].Task != it.ID.String() || all[0].Title != "Export the week" {
				t.Fatalf("the answer has the changes %+v", all)
			}
			if c.done(a, it, other) {
				t.Fatal("it is done before anybody has pressed")
			}
			if got := a.does(all[0].ID, ""); got.Change.State != agentsession.ChangeDone || got.Task.ID != it.ID {
				t.Errorf("the press is answered with %+v", got)
			}
			if !c.done(a, it, other) {
				t.Errorf("it is not done: %+v", a.now(it.ID))
			}
			if got := a.changes()[0]; got.State != agentsession.ChangeDone {
				t.Errorf("the message has it as %+v", got)
			}
			messages, runs := len(a.now(it.ID).Inbox), len(a.runner.RunCalls())
			a.does(all[0].ID, "")
			if len(a.now(it.ID).Inbox) != messages || len(a.runner.RunCalls()) != runs {
				t.Error("a second press has done it again")
			}
		})
	}
}

// TestChatChange_NewTask makes tasks of what an agent proposes, each once however often and by how
// many windows it is asked for. The agent of the chat learns how they are.
func TestChatChange_NewTask(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	const answer = "Two things.\n\n```task Reject an empty title\nSee spec.go:12.\n```\n\n```task Close the file\nafter: Reject an empty title\nSee file.go:3.\n```"
	all := a.answers(answer)
	if len(all) != 2 || all[0].Title != "Reject an empty title" || all[0].Text != "See spec.go:12." || all[0].Line != 2 || all[0].Lines != 3 || all[1].Line != 6 {
		t.Fatalf("the answer has the changes %+v", all)
	}
	wantResponse(t, a.press(all[1].ID, ""), http.StatusConflict, "chat_change_waits")

	var pressed sync.WaitGroup
	for range 4 {
		pressed.Go(func() { a.press(all[0].ID, `{"start":true}`) })
	}
	pressed.Wait()
	first := a.does(all[0].ID, "").Task
	if n := len(a.store.ListTasks(t.Context(), true)); n != 1 || first.Status != store.TaskStatusInProgress || *first.FromChat != (store.ChatOrigin{Chat: a.chat, Proposal: all[0].ID}) {
		t.Fatalf("a proposal became %d tasks, the last one %+v", n, first)
	}
	second := a.does(all[1].ID, "").Task
	if second.Status != store.TaskStatusBacklog || second.StartsWhenReady != "" || !slices.Equal(second.DependsOn, []string{first.ID.String()}) {
		t.Errorf("the second one is %+v", second)
	}
	if all = a.changes(); all[0].State != agentsession.ChangeDone || all[0].Task != first.ID.String() || all[1].After[0].Task != first.ID.String() {
		t.Errorf("the message has the changes %+v", all)
	}

	copied := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.store.UpdateTaskWorktrees(t.Context(), first.ID, map[string]string{"/w/app": copied}, "task/x"))
	must(a.store.ForceUpdateTaskStatus(t.Context(), first.ID, store.TaskStatusWaiting))

	// The same proposal in another answer is the same task.
	if all = a.answers(answer); all[0].State != agentsession.ChangeDone || all[0].Task != first.ID.String() {
		t.Errorf("proposed again, it is %+v", all[0])
	}
	if prompt := a.agent.launches()[1].Prompt; !strings.Contains(prompt, "Reject an empty title") || !strings.Contains(prompt, "waiting, works in "+copied) {
		t.Errorf("the agent does not learn how its task is: %q", prompt)
	}

	// The chat has them all, also one that is no longer on the board.
	must(a.store.SetTaskArchived(t.Context(), first.ID, true))
	rec := callRoute(t, a.h.ListTasks, http.MethodGet, "/x?chat="+a.chat, "")
	if body := rec.Body.String(); strings.Count(body, `"from_chat"`) != 2 || !strings.Contains(body, first.ID.String()) {
		t.Errorf("the tasks of the chat are %s", body)
	}
	wantResponse(t, callRoute(t, a.h.ListTasks, http.MethodGet, "/x?chat=none", ""), http.StatusOK, "[]")

	// One in the trash is made again.
	must(a.store.DeleteTask(t.Context(), first.ID, ""))
	if again := a.does(all[0].ID, "").Task; again.ID == first.ID {
		t.Error("a deleted task is the answer to its proposal")
	}
}

// TestChatChange_StartsWhenReady starts a new task that waits for another one when that has
// landed, and not before.
func TestChatChange_StartsWhenReady(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	before := a.task("Close the file", store.TaskStatusWaiting)
	all := a.answers("```task Export the week\nafter: " + short(before) + "\nAs CSV.\n```")
	made := a.does(all[0].ID, `{"start":true}`).Task
	if made.Status != store.TaskStatusBacklog || made.StartsWhenReady != store.TriggerUser || !slices.Equal(made.DependsOn, []string{before.ID.String()}) {
		t.Fatalf("the task is %+v", made)
	}
	if err := a.store.ForceUpdateTaskStatus(t.Context(), before.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	a.h.tryAutoPromote(t.Context())
	if got := a.now(made.ID); got.Status != store.TaskStatusInProgress {
		t.Errorf("after the first one has landed, the task is %s", got.Status)
	}
}

// TestChatChange_Refused lists what cannot be done. The change says why, no press does it, and
// the agent hears it with the next message, once.
func TestChatChange_Refused(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	reports, err := a.store.Projects().Create("Reports", "")
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := a.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Title: "Of another project", Prompt: "p", Project: reports.ID})
	if err != nil {
		t.Fatal(err)
	}
	routine, err := a.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "each hour", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600})
	if err != nil {
		t.Fatal(err)
	}
	it := a.task("Export the week", store.TaskStatusBacklog)
	why := map[string]string{
		"start " + short(elsewhere):                    "There is no task " + short(elsewhere) + " in this project.",
		"after " + short(it) + ": " + short(elsewhere): "There is no task " + short(elsewhere) + " in this project.",
		"start 00000000":                               "There is no task 00000000 in this project.",
		"cancel " + short(routine):                     short(routine) + " is a routine, which only a person changes.",
		// Never by an agent, whoever presses.
		"merge " + short(it):   "“merge " + short(it) + "” is none of start, message, after, first, stop and cancel.",
		"release 1.2.0":        "“release 1.2.0” is none of start, message, after, first, stop and cancel.",
		"delete " + short(it):  "“delete " + short(it) + "” is none of start, message, after, first, stop and cancel.",
		"archive " + short(it): "“archive " + short(it) + "” is none of start, message, after, first, stop and cancel.",
		"set model: any":       "“set model: any” is none of start, message, after, first, stop and cancel.",
	}
	lines := slices.Sorted(maps.Keys(why))
	before := a.store.ListTasks(t.Context(), true)
	all := a.board(lines...)
	if len(all) != len(lines) {
		t.Fatalf("%d lines are %d changes", len(lines), len(all))
	}
	for i, line := range lines {
		if all[i].State != agentsession.ChangeRefused || all[i].Why != why[line] {
			t.Errorf("%q is %q because %q, want %q", line, all[i].State, all[i].Why, why[line])
		}
		rec := a.press(all[i].ID, "")
		wantResponse(t, rec, http.StatusConflict, "chat_change_refused")
		wantResponse(t, rec, http.StatusConflict, `"why":"`)
	}
	for _, was := range before {
		if now := a.now(was.ID); now.Status != was.Status || len(now.DependsOn) != 0 || now.Archived {
			t.Errorf("%q has changed to %+v", was.Label(), now)
		}
	}
	a.answers("I see.")
	a.answers("Yes.")
	told := a.agent.launches()
	if !strings.Contains(told[1].Prompt, "- start 00000000: not done. There is no task 00000000 in this project.\n") {
		t.Errorf("the agent does not hear why: %q", told[1].Prompt)
	}
	if strings.Contains(told[2].Prompt, "not done") {
		t.Errorf("the agent hears it twice: %q", told[2].Prompt)
	}
}

// TestChatChange_NotNow asks for something that is not possible at the moment. That is no answer
// for good: the person can press again.
func TestChatChange_NotNow(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	it := a.task("Export the week", store.TaskStatusInProgress)
	change := a.board("start " + short(it))[0]
	wantResponse(t, a.press(change.ID, ""), http.StatusConflict, "task_started")
	if err := a.store.ForceUpdateTaskStatus(t.Context(), it.ID, store.TaskStatusBacklog); err != nil {
		t.Fatal(err)
	}
	a.does(change.ID, "")

	wantResponse(t, a.press("none", ""), http.StatusNotFound, "chat_change_not_found")
	a.chat = "none"
	wantResponse(t, a.press(change.ID, ""), http.StatusNotFound, "chat_not_found")
}

// TestChatChange_FromBefore reads an answer that was stored before the server did so. A task that
// was made of it then is still the one of its proposal.
func TestChatChange_FromBefore(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	_, chat := a.thread(t)
	old := agentsession.Message{Role: "assistant", Content: "```task Reject an empty title\nIt is accepted in `spec.go:12`.\n```", Timestamp: time.Now().UTC()}
	if err := chat.AppendMessage(old); err != nil {
		t.Fatal(err)
	}
	change := a.changes()[0]
	if change.State != agentsession.ChangeOpen || change.ID != "08ba9365b16fd00d" { // which the console gave it
		t.Fatalf("the message has the change %+v", change)
	}
	made, err := a.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", FromChat: &store.ChatOrigin{Chat: a.chat, Proposal: change.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if change = a.changes()[0]; change.State != agentsession.ChangeDone || change.Task != made.ID.String() {
		t.Errorf("after its task was made, the change is %+v", change)
	}
}

// TestChatChange_OfTheirProject makes a task in the project of the chat, and in the first one when
// that is closed.
func TestChatChange_OfTheirProject(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	projects := a.store.Projects()
	reports, err := projects.Create("Reports", "")
	if err == nil {
		err = a.session.Sessions().MoveToProject(a.chat, reports.ID)
	}
	if err != nil {
		t.Fatal(err)
	}
	all := a.answers("```task One\nA.\n```\n\n```task Two\nB.\n```")
	if in := a.does(all[0].ID, "").Task.Project; in != reports.ID {
		t.Errorf("the task of a chat is in %q", in)
	}
	if _, err := projects.Change(reports.ID, project.Change{Closed: new(true)}); err != nil {
		t.Fatal(err)
	}
	if in := a.does(all[1].ID, "").Task.Project; in != project.First {
		t.Errorf("the task of a chat in a closed project is in %q", in)
	}
}

// TestChatChange_InWhoseName makes a task in the name of who presses and, when the agent does it by
// itself, of who has sent the message, also when that has waited for the answer to another person.
func TestChatChange_InWhoseName(t *testing.T) {
	t.Parallel()
	as := func(who string, route http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			route(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: who})))
		}
	}
	a := newAsked(t)
	change := a.answers("```task Close the file\nIt stays open.\n```")[0]
	wantResponse(t, callRoute(t, as("alice", a.h.DoChatChange), http.MethodPost, "/x", "", "id", a.chat, "change", change.ID), http.StatusOK, `"created_by":"alice"`)

	b := newAlone(t)
	writes, waits := make(chan struct{}), make(chan struct{})
	goOn := sync.OnceFunc(func() { close(waits) })
	t.Cleanup(goOn)
	b.agent.turns = []scriptedTurn{
		{stdout: agentReply("s1", "One moment."), onLaunch: func() { close(writes); <-waits }},
		{stdout: agentReply("s1", "```task Close the file\nIt stays open.\n```")},
	}
	says := func(who, want string) {
		wantResponse(t, callRoute(t, as(who, b.h.SendAgentMessage), http.MethodPost, "/x", `{"message":"what is there to do?"}`), http.StatusAccepted, want)
	}
	says("alice", "accepted")
	testwait.Closed(t, writes)
	says("bob", "waits")
	goOn()
	testwait.For(t, func() bool { return len(b.store.ListTasks(t.Context(), true)) == 1 })
	if made := b.store.ListTasks(t.Context(), true)[0]; made.CreatedBy != "bob" {
		t.Errorf("a task that the agent made for bob is in the name of %q", made.CreatedBy)
	}
}

// TestChatChange_KnowsTheBoard has the agent find the tasks of its project in a file, which is as
// new as the message, and those of the chat in what it is told.
func TestChatChange_KnowsTheBoard(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	_, chat := a.thread(t)
	var board []string
	reads := func() {
		data, err := os.ReadFile(chat.Board())
		if err != nil {
			t.Error(err)
		}
		board = append(board, string(data))
	}
	a.agent.turns = []scriptedTurn{{stdout: agentReply("s1", "```task Close the file\nIt stays open.\n```"), onLaunch: reads}, {stdout: agentReply("s1", "Yes."), onLaunch: reads}}
	reports, err := a.store.Projects().Create("Reports", "")
	if err != nil {
		t.Fatal(err)
	}
	a.sendAccepted(t, map[string]any{"message": "what is there to do?"})
	made := a.does(a.changes()[0].ID, "").Task
	if err := a.session.Sessions().MoveToProject(a.chat, reports.ID); err != nil {
		t.Fatal(err)
	}
	a.sendAccepted(t, map[string]any{"message": "is it done?"})
	if want := []string{`{"project":"` + project.First + `"}`, `{"project":"` + reports.ID + `"}`}; !slices.Equal(board, want) {
		t.Errorf("the agent reads the boards %q, want %q", board, want)
	}
	first, second := a.agent.launches()[0].Prompt, a.agent.launches()[1].Prompt
	if !strings.Contains(first, chat.Board()) || strings.Contains(second, chat.Board()) {
		t.Errorf("the agent is told where the board is: %t with the first message, %t with the second", strings.Contains(first, chat.Board()), strings.Contains(second, chat.Board()))
	}
	if !strings.Contains(second, "- "+short(made)+` "Close the file": backlog`) {
		t.Errorf("the agent does not learn of the task: %q", second)
	}
}

// TestChatChange_Cleared forgets what became of the changes when a chat is emptied.
func TestChatChange_Cleared(t *testing.T) {
	t.Parallel()
	a := newAsked(t)
	a.board("start 00000000")
	_, chat := a.thread(t)
	if err := chat.Clear(); err != nil {
		t.Fatal(err)
	}
	a.answers("Hello.")
	if prompt := a.agent.launches()[1].Prompt; strings.Contains(prompt, "not done") {
		t.Errorf("the agent of an emptied chat hears of a change of before: %q", prompt)
	}
}
