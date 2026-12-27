// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// neighbours are two tasks of one store. The mailbox is that of the first one.
type neighbours struct {
	*mailbox
	other uuid.UUID
}

func newNeighbours(t *testing.T, one, other store.TaskStatus) *neighbours {
	t.Helper()
	b := newMailbox(t, one)
	task, err := b.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "rename the store", Timeout: 5})
	must(t, err, b.ForceUpdateTaskStatus(t.Context(), task.ID, other))
	return &neighbours{b, task.ID}
}

func (n *neighbours) at(id uuid.UUID) *store.Task {
	n.t.Helper()
	task, err := n.GetTask(n.t.Context(), id)
	must(n.t, err)
	return task
}

// ask has the first task ask the other one, and returns the question.
func (n *neighbours) ask(text string) store.Message {
	n.t.Helper()
	m := store.Message{ID: uuid.New(), Text: text, Asks: true}
	must(n.t, n.Send(n.t.Context(), n.id, n.other, m))
	return m
}

// events returns the events of a task that have the given kind.
func (n *neighbours) events(id uuid.UUID, kind store.EventType) (data []string) {
	n.t.Helper()
	all, err := n.GetEvents(n.t.Context(), id)
	must(n.t, err)
	for _, e := range all {
		if e.EventType == kind {
			data = append(data, string(e.Data))
		}
	}
	return data
}

// A question is open until its answer comes, and keeps the task that asks from
// landing. The answer has it go on.
func TestSend_QuestionAndAnswer(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusWaiting)
	question := n.ask("Do you still rename Store.Get?")

	n.restart()
	asked := n.at(n.other)
	if !asked.IsAsked(5) || asked.Inbox[0].From.Task != n.id || !asked.Inbox[0].Aside {
		t.Fatalf("the asked task has %+v and is asked: %v", asked.Inbox, asked.IsAsked(5))
	}
	if next, err := n.EndTurn(t.Context(), n.id, 5); next != store.TaskStatusWaiting || err != nil {
		t.Fatalf("EndTurn = %q, %v, want the task to wait for the answer", next, err)
	}
	if open := n.task().Asked; len(open) != 1 || open[0].Task != n.other || open[0].Name == "" {
		t.Fatalf("open questions = %+v, want the one to the other task", open)
	}

	must(t, n.Send(t.Context(), n.other, n.id, store.Message{ID: uuid.New(), Text: "Yes, to Find.", Answers: question.ID}))
	got := n.task()
	if len(got.Asked) != 0 || !got.IsAsked(5) || got.Inbox[0].Aside {
		t.Errorf("open questions %v, messages %+v, want the answer to have the task go on", got.Asked, got.Inbox)
	}
	for id, want := range map[uuid.UUID]string{n.id: "Do you still rename", n.other: "Yes, to Find."} {
		if sent := n.events(id, store.EventTypeLetter); len(sent) != 1 || !strings.Contains(sent[0], want) {
			t.Errorf("the timeline of the sender has the letters %v, want %q", sent, want)
		}
	}
}

// A letter that is sent again after a server that stopped is there once.
func TestSend_Again(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusInProgress)
	m := n.ask("Do you still rename Store.Get?")
	n.restart()
	must(t, n.Send(t.Context(), n.id, n.other, m))
	if got := n.at(n.other).Inbox; len(got) != 1 {
		t.Errorf("messages = %+v, want one", got)
	}
	if open := n.task().Asked; len(open) != 1 {
		t.Errorf("open questions = %+v, want one", open)
	}
}

// A task that is over reads nothing. The sender is told what became of it, and a
// question is not open any more.
func TestSend_ToATaskThatIsOver(t *testing.T) {
	for status, want := range map[store.TaskStatus]string{
		store.TaskStatusDone:      `"rename the store" (%s) is merged, as commit abc123 in repo.`,
		store.TaskStatusFailed:    `"rename the store" (%s) has failed.`,
		store.TaskStatusCancelled: `"rename the store" (%s) was cancelled`,
	} {
		t.Run(string(status), func(t *testing.T) {
			n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusBacklog)
			if status == store.TaskStatusDone {
				must(t, n.UpdateTaskCommitHashes(t.Context(), n.other, map[string]string{"/a/repo": "abc123"}))
			}
			must(t, n.ForceUpdateTaskStatus(t.Context(), n.other, status))
			n.ask("Do you still rename Store.Get?")
			task := n.task()
			want := strings.ReplaceAll(want, "%s", n.other.String()[:8])
			if len(task.Asked) != 0 || len(task.Inbox) != 1 || !strings.Contains(task.Inbox[0].Text, want) || !strings.Contains(task.Inbox[0].Text, "Store.Get") {
				t.Errorf("open questions %v, messages %+v, want %q", task.Asked, task.Inbox, want)
			}
			if got := n.at(n.other); len(got.Inbox) != 0 || got.Status != status {
				t.Errorf("the task that is over has %+v and is %q", got.Inbox, got.Status)
			}
		})
	}
}

// A task that goes on after its work has landed can be cancelled. That takes nothing
// back.
func TestSend_ToATaskThatWasCancelledLater(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusDone)
	must(t, n.UpdateTaskCommitHashes(t.Context(), n.other, map[string]string{"/a/repo": "abc123"}))
	_, err := n.Post(t.Context(), n.other, fromPerson("and the docs"))
	must(t, err, n.CancelTask(t.Context(), n.other))
	n.ask("Do you still rename Store.Get?")
	if got := n.task().Inbox; len(got) != 1 || !strings.Contains(got[0].Text, "What it had merged before stays, as commit abc123 in repo.") {
		t.Errorf("messages = %+v, want what became of the work", got)
	}
}

// Whoever wrote to a task that ended before it had read that hears of it, once.
func TestSettleLetters(t *testing.T) {
	for name, end := range map[string]func(n *neighbours) error{
		"done": func(n *neighbours) error { return n.ForceUpdateTaskStatus(t.Context(), n.other, store.TaskStatusDone) },
		"failed": func(n *neighbours) error {
			return n.ForceUpdateTaskStatus(t.Context(), n.other, store.TaskStatusFailed)
		},
		"cancelled": func(n *neighbours) error { return n.CancelTask(t.Context(), n.other) },
		"deleted":   func(n *neighbours) error { return n.DeleteTask(t.Context(), n.other, "") },
	} {
		t.Run(name, func(t *testing.T) {
			n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusCommitting)
			n.ask("Do you still rename Store.Get?")
			must(t, n.SettleLetters(t.Context()))
			if got := n.task(); len(got.Asked) != 1 || len(got.Inbox) != 0 {
				t.Fatalf("open questions %v, messages %+v before the end of the other task", got.Asked, got.Inbox)
			}
			must(t, end(n), n.SettleLetters(t.Context()), n.SettleLetters(t.Context()))
			got := n.task()
			if len(got.Asked) != 0 || len(got.Inbox) != 1 || !strings.Contains(got.Inbox[0].Text, "rename the store") {
				t.Errorf("open questions %v, messages %+v, want one that tells of the end", got.Asked, got.Inbox)
			}
		})
	}

	t.Run("without a question", func(t *testing.T) {
		n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusCommitting)
		must(t, n.Send(t.Context(), n.id, n.other, store.Message{ID: uuid.New(), Text: "I use Store.Get"}))
		posted, err := n.Post(t.Context(), n.other, fromPerson("and the docs"))
		must(t, err, n.ForceUpdateTaskStatus(t.Context(), n.other, store.TaskStatusDone), n.SettleLetters(t.Context()), n.SettleLetters(t.Context()))
		if got := n.task().Inbox; len(got) != 1 || !got[0].Aside {
			t.Errorf("messages = %+v, want one that is no part of the work", got)
		}
		over := n.at(n.other)
		if len(over.Inbox) != 1 || over.Inbox[0].ID != posted.Message.ID || !over.HasNews() {
			t.Errorf("messages = %+v, want what the person wrote to stay", over.Inbox)
		}
	})
}

// Two tasks that ask each other stop after the turns that they may take without
// their person, whose word begins the count again.
func TestIsAsked_NotForever(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusWaiting, store.TaskStatusWaiting)
	turn := func() bool {
		t.Helper()
		must(t, n.Send(t.Context(), n.other, n.id, store.Message{ID: uuid.New(), Text: "And now?", Asks: true}))
		goesOn, err := n.Wake(t.Context(), n.id, func(t *store.Task) bool { return t.IsAsked(3) })
		must(t, err)
		if goesOn {
			_, err := n.GiveMessages(t.Context(), n.id, 1)
			must(t, err, n.MessagesRead(t.Context(), n.id))
			_, err = n.EndTurn(t.Context(), n.id, 3)
			must(t, err)
		}
		return goesOn
	}
	for i := range 3 {
		if !turn() {
			t.Fatalf("turn %d did not start", i+1)
		}
	}
	for range 2 {
		if turn() {
			t.Fatal("a fourth turn started without the person")
		}
	}
	if got := n.task(); got.Status != store.TaskStatusWaiting || len(got.Inbox) != 2 || got.Alone != 3 {
		t.Errorf("status %q, %d messages, %d turns alone", got.Status, len(got.Inbox), got.Alone)
	}
	// A message that comes while the task works does not get around the limit.
	must(t, n.UpdateTaskStatus(t.Context(), n.id, store.TaskStatusInProgress))
	if next, err := n.EndTurn(t.Context(), n.id, 3); next != store.TaskStatusWaiting || err != nil {
		t.Errorf("EndTurn = %q, %v, want the messages to wait", next, err)
	}
	n.post(fromPerson("go on"))
	if got := n.task(); got.Status != store.TaskStatusInProgress || got.Alone != 0 {
		t.Errorf("status %q after %d turns alone, want the person to begin the count again", got.Status, got.Alone)
	}
}

// What another task asks says nothing against the work, so its test and its review
// stand until the files change.
func TestGoOn_AsideKeepsTheVerdicts(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusInProgress)
	_, err := n.EndTest(t.Context(), n.id, "pass", "")
	must(t, err, n.UpdateTaskReview(t.Context(), n.id, 0, "", ""),
		n.Send(t.Context(), n.other, n.id, store.Message{ID: uuid.New(), Text: "Which port?", Asks: true}))
	if goesOn, err := n.Wake(t.Context(), n.id, func(t *store.Task) bool { return t.IsAsked(0) }); !goesOn || err != nil {
		t.Fatalf("Wake = %v, %v", goesOn, err)
	}
	if got := n.task(); got.LastTestResult != "pass" || got.ReviewOutcome == "" {
		t.Errorf("test %q, review %q, want both to stand", got.LastTestResult, got.ReviewOutcome)
	}
	must(t, n.WorkChanged(t.Context(), n.id))
	if got := n.task(); got.LastTestResult != "" || got.ReviewOutcome != "" {
		t.Errorf("test %q, review %q, want none after a change", got.LastTestResult, got.ReviewOutcome)
	}
}

// A question that an agent was given and could not answer waits again.
func TestCutOff(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusInProgress)
	n.ask("Do you still rename Store.Get?")
	_, err := n.GiveMessages(t.Context(), n.other, 2)
	must(t, err, n.ForceUpdateTaskStatus(t.Context(), n.other, store.TaskStatusWaiting))
	if n.at(n.other).IsAsked(5) {
		t.Fatal("a question that was given waits")
	}
	must(t, n.CutOff(t.Context(), n.other))
	if !n.at(n.other).IsAsked(5) {
		t.Error("the question does not wait again")
	}
}

// A task hears once of each file that another one changes too, and of several in
// one message.
func TestTellOfFiles(t *testing.T) {
	n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusInProgress)
	tell := func(files ...string) {
		t.Helper()
		must(t, n.TellOfFiles(t.Context(), n.id, n.at(n.other), files))
	}
	tell("a.go")
	tell("a.go", "b.go")
	tell("b.go")
	waiting := n.task().WaitingMessages()
	if len(waiting) != 1 || strings.Count(waiting[0].Text, "a.go") != 1 || strings.Count(waiting[0].Text, "b.go") != 1 {
		t.Fatalf("messages = %+v, want one with each file once", waiting)
	}
	_, err := n.GiveMessages(t.Context(), n.id, 1)
	must(t, err, n.MessagesRead(t.Context(), n.id))
	tell("a.go", "b.go")
	n.wantWaiting()
	many := []string{"a.go", "m1", "m2", "m3", "m4", "m5", "m6", "m7", "m8", "m9", "n1", "n2"}
	tell(many...)
	if got := n.task().WaitingMessages(); len(got) != 1 || !strings.Contains(got[0].Text, "and 1 more") {
		t.Errorf("messages = %+v, want ten files and how many more", got)
	}

	must(t, n.ForceUpdateTaskStatus(t.Context(), n.id, store.TaskStatusWaiting))
	tell("c.go")
	if got := n.task().WaitingMessages(); len(got) != 1 || strings.Contains(got[0].Text, "c.go") {
		t.Errorf("messages = %+v, want none about a file for a task that does not work", got)
	}
}

// A finished task goes on when its person writes. What it brought before stays on
// record, also when it brings nothing more.
func TestPost_ToATaskThatIsDone(t *testing.T) {
	b := newMailbox(t, store.TaskStatusCommitting)
	land := func(commits map[string]string) *store.Task {
		t.Helper()
		if b.task().Status != store.TaskStatusCommitting {
			must(t, b.ForceUpdateTaskStatus(t.Context(), b.id, store.TaskStatusWaiting), b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser}))
		}
		for folder, commit := range commits {
			must(t, b.LandedIn(t.Context(), b.id, folder, store.LandedCommits{Base: "base of " + commit, Tip: commit}))
		}
		must(t, b.Landed(t.Context(), b.id))
		return b.task()
	}
	must(t, b.UpdateTaskWorktrees(t.Context(), b.id, map[string]string{"/a": "/wt/a", "/b": "/wt/b"}, "task/x"),
		b.SetTargets(t.Context(), b.id, map[string]string{"/a": "main", "/b": "main"}))
	first := land(map[string]string{"/a": "a1", "/b": "b1"})
	must(t, b.SetTaskArchived(t.Context(), b.id, true))

	after, err := b.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "use it", DependsOn: []string{b.id.String()}})
	must(t, err)
	posted := b.post(fromPerson("and the docs"))
	got := b.task()
	if ready, err := b.AreDependenciesSatisfied(t.Context(), after.ID); err != nil || !ready || got.LandedCommits()["/a"] != "a1" {
		t.Errorf("a task that waited for the work may start: %v, %v; landed is %v", ready, err, got.LandedCommits())
	}
	if !posted.Starts || got.Status != store.TaskStatusInProgress || got.Archived || len(got.WorktreePaths) != 0 || len(got.CommitHashes) != 0 {
		t.Fatalf("starts %v, status %q, archived %v, worktrees %v, commits %v", posted.Starts, got.Status, got.Archived, got.WorktreePaths, got.CommitHashes)
	}
	if got.BranchName == first.BranchName || got.Targets["/a"] != "main" {
		t.Errorf("branch %q onto %v, want a new one onto the old target", got.BranchName, got.Targets)
	}

	b.restart()
	second := land(map[string]string{"/a": "a2"})
	if len(second.Merges) != 2 || second.Merges[0].Commits["/a"] != "a1" || second.Merges[1].Commits["/a"] != "a2" || second.Merges[1].Commits["/b"] != "" {
		t.Errorf("merges = %+v, want both", second.Merges)
	}
	if second.CommitHashes["/a"] != "a2" || second.CommitHashes["/b"] != "b1" || second.BaseCommitHashes["/b"] != "base of b1" {
		t.Errorf("commits %v on %v, want the last ones of each folder", second.CommitHashes, second.BaseCommitHashes)
	}

	b.post(fromPerson("thanks"))
	if third := land(nil); len(third.Merges) != 2 || third.CommitHashes["/a"] != "a2" {
		t.Errorf("merges %+v, commits %v, want nothing new", third.Merges, third.CommitHashes)
	}
}

// A task that was done before the merges were stored has landed all the same, and
// keeps its session and its one merge when it goes on.
func TestPost_ToATaskOfAnEarlierVersion(t *testing.T) {
	b := oldTask(t, `"schema_version":4,"status":"done","archived":true,"branch_name":"task/old",
		"worktree_paths":{"/a":"/gone"},"commit_hashes":{"/a":"a1"},"base_commit_hashes":{"/a":"a0"}`)
	if !b.task().HasLanded() {
		t.Error("work that is done counts as not landed")
	}
	b.post(fromPerson("and the docs"))
	b.restart()
	b.wantWaiting("and the docs")
	task := b.task()
	if got := task.Landings(); len(got) != 1 || got[0].Commits["/a"] != "a1" {
		t.Errorf("landings = %+v, want the first", got)
	}
	if got := task.Merges; len(got) != 1 || got[0].Commits["/a"] != "a1" || got[0].Bases["/a"] != "a0" || got[0].At.IsZero() {
		t.Errorf("merges = %+v, want the one of the earlier version", got)
	}
	if task.Status != store.TaskStatusInProgress || task.Archived || *task.SessionID != "s1" ||
		len(task.WorktreePaths) != 0 || task.BranchName != fmt.Sprintf("task/%s-2", b.id.String()[:8]) {
		t.Errorf("status %s, archived %v, session %s, worktrees %v, branch %s",
			task.Status, task.Archived, *task.SessionID, task.WorktreePaths, task.BranchName)
	}
}

// Nobody waits for an answer once the work is accepted, given up or failed.
func TestAsked_EndsWithTheWork(t *testing.T) {
	ends := []store.TaskStatus{store.TaskStatusCommitting, store.TaskStatusFailed, store.TaskStatusCancelled}
	for _, status := range slices.Concat(ends, []store.TaskStatus{store.TaskStatusWaiting}) {
		n := newNeighbours(t, store.TaskStatusInProgress, store.TaskStatusInProgress)
		n.ask("Do you still rename Store.Get?")
		must(t, n.ForceUpdateTaskStatus(t.Context(), n.id, status))
		if open := len(n.task().Asked) > 0; open == slices.Contains(ends, status) {
			t.Errorf("%s: a question is open: %v", status, open)
		}
	}
}
