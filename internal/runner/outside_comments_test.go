// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// asks puts one comment for each text into a message to a task. They are on its changes, or
// on files of the workspace.
func (b *bench) asks(task *store.Task, on comments.Folder, texts ...string) (ids []string) {
	b.t.Helper()
	threads := make([]comments.Placed, len(texts))
	for i, text := range texts {
		thread, err := on.Begin(comments.Thread{Path: "store.go", Anchor: comments.AnchorOf("return err\n", comments.Lines{From: 1, To: 1}, false)}, text)
		if err != nil {
			b.t.Fatal(err)
		}
		threads[i], ids = comments.Place(thread, "return err\n"), append(ids, thread.ID)
	}
	asked := comments.Ask(threads, comments.Next(b.task(task).Comments))
	if err := on.Give(asked, shortID(task), ""); err != nil {
		b.t.Fatal(err)
	}
	m := store.Message{From: store.Sender{Kind: store.FromPerson}, Comments: asked}
	posted, err := b.store.Post(b.t.Context(), task.ID, m)
	if err != nil {
		b.t.Fatal(err)
	}
	if posted.Starts {
		b.RunBackground(task.ID)
	}
	return ids
}

// answers returns what the agent has said in each thread, "-" for nothing at all and "…" for
// that it finished without a word.
func (b *bench) answers(on comments.Folder, ids ...string) string {
	b.t.Helper()
	threads, err := on.Threads()
	if err != nil {
		b.t.Fatal(err)
	}
	said := make([]string, len(ids))
	for i, id := range ids {
		said[i] = "-"
		for _, thread := range threads {
			for _, c := range thread.Said {
				if thread.ID != id || !c.Agent {
					continue
				}
				said[i] = strings.TrimPrefix(said[i]+" "+c.Text, "- ")
				if c.Text == "" {
					said[i] += "…"
				}
			}
		}
	}
	return strings.Join(said, "|")
}

// TestEdge_CommentsAreAnswered checks a task that waits and gets comments: it goes on, is told
// how to answer, and what it says stands in the threads and not in its answer.
func TestEdge_CommentsAreAnswered(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("done"),
		says("Both are done.\n\n--- comment 1\nIt is wrapped.\n--- comment 3\nIt has a test.\n"),
		says("Now the second one too.\n--- comment 2\nRenamed.")))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	on := b.store.CommentsOn(task.ID)
	ids := b.asks(task, on, "Wrap it.", "Rename it.", "Test it.")
	b.settle()

	if got := b.task(task); got.Status != store.TaskStatusWaiting || text(got.Result) != "Both are done." {
		t.Errorf("status %s, result %q, want the answer without what it says about comments", got.Status, text(got.Result))
	}
	if got := b.answers(on, ids...); got != "It is wrapped.|…|It has a test." {
		t.Errorf("the threads have %q", got)
	}
	for _, want := range []string{"**Comment 2** on `store.go`, line 1, `return err`:\n\nRename it.", "--- comment 1", "until your work is merged"} {
		if second := b.told(1); !strings.Contains(second, want) {
			t.Errorf("the agent was told %q, want %q in it", second, want)
		}
	}
	if first := b.told(0); strings.Contains(first, "--- comment") {
		t.Errorf("without a comment the agent was told how to answer one: %q", first)
	}

	// An answer can come a turn later.
	b.tell(task, "and the second one?")
	if got := b.answers(on, ids...); got != "It is wrapped.|… Renamed.|It has a test." {
		t.Errorf("after another turn the threads have %q", got)
	}
}

// TestEdge_CommentsDuringATurn checks comments that arrive while the agent works on others:
// they have other numbers, and the end of that turn is no answer to them.
func TestEdge_CommentsDuringATurn(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("done"), held(says("--- comment 1\nRenamed.")), says("--- comment 2\nTested.")))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	first := b.asks(task, b.store.CommentsOn(task.ID), "Rename it.")
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 2 })
	second := b.asks(task, b.store.Comments(), "Test it.")
	var inbox []string
	runner.WaitUntil(t, "the agent can read the second comment", func() bool {
		inbox, _ = filepath.Glob(filepath.Join(b.taskDir(task), "inbox", "*"))
		return slices.ContainsFunc(inbox, func(file string) bool {
			data, _ := os.ReadFile(file)
			return strings.Contains(string(data), "**Comment 2**") && strings.Contains(string(data), "--- comment 1")
		})
	})
	b.release()
	b.settle()

	if got := b.answers(b.store.CommentsOn(task.ID), first...) + " " + b.answers(b.store.Comments(), second...); got != "Renamed. Tested." {
		t.Errorf("the threads have %q", got)
	}
	if got := b.task(task); got.Status != store.TaskStatusWaiting || text(got.Result) != "The comments are answered." {
		t.Errorf("status %s, result %q", got.Status, text(got.Result))
	}
}

// TestEdge_CommentsOutliveAFailure checks a turn that breaks: it is no answer, and the next one
// is told the comments again.
func TestEdge_CommentsOutliveAFailure(t *testing.T) {
	t.Parallel()
	broken := reply{Stdout: started, Stderr: "segfault", Exit: 3}
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("done"), broken, says("Again.\n--- comment 1\nRenamed.")))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	on := b.store.CommentsOn(task.ID)
	ids := b.asks(task, on, "Rename it.")
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusFailed || b.answers(on, ids...) != "-" {
		t.Fatalf("status %s, the thread has %q", got.Status, b.answers(on, ids...))
	}
	b.tell(task, "try again")
	if got := b.answers(on, ids...); got != "Renamed." || !strings.Contains(b.told(2), "**Comment 1**") {
		t.Errorf("the thread has %q, told %q", got, b.told(2))
	}
}

// TestEdge_ATaskMadeOfComments checks one whose prompt is comments on files of the workspace,
// and that a form which nobody asked for stays in the answer.
func TestEdge_ATaskMadeOfComments(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("--- comment 1\nRenamed.\n--- comment 2\nTested.")))
	thread, err := b.store.Comments().Begin(comments.Thread{Path: "store.go"}, "Rename it.")
	if err != nil {
		t.Fatal(err)
	}
	asked := []comments.Asked{{No: 1, Thread: thread.ID, Upto: thread.Said[0].ID}}
	if err := b.store.Comments().Give(asked, "a1b2c3d4", ""); err != nil {
		t.Fatal(err)
	}
	b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "**Comment 1**: Rename it.", Comments: asked}))
	if got := b.answers(b.store.Comments(), thread.ID); got != "Renamed." || !strings.Contains(b.told(0), "--- comment 1") {
		t.Errorf("the thread has %q, told %q", got, b.told(0))
	}

	b = newBench(t, []string{runner.NewRepo(t)}, taskRules(says("--- comment 1\nRenamed.")))
	if got := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})); text(got.Result) != "--- comment 1\nRenamed." {
		t.Errorf("result %q, want all of it when there is no comment", text(got.Result))
	}
}

// TestEdge_CommentsReachASteppedFlow checks a task whose agents work one after the other.
func TestEdge_CommentsReachASteppedFlow(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply, oversightReply}},
		{Match: writer, Replies: []reply{says("wrote it"), says("wrote again\n--- comment 1\nRenamed.")}},
		{Match: checker, Replies: []reply{says("good"), says("better")}},
	}, crewOf(t, "  - agent_slug: writer\n  - agent_slug: checker\n"))
	task := b.addCrewTask(store.TaskCreateOptions{})
	b.run(task)
	ids := b.asks(task, b.store.CommentsOn(task.ID), "Rename it.", "Test it.")
	b.settle()
	if got := b.answers(b.store.CommentsOn(task.ID), ids...); got != "Renamed.|…" || text(b.task(task).Result) != "better" {
		t.Errorf("the threads have %q, result %q", got, text(b.task(task).Result))
	}
}
