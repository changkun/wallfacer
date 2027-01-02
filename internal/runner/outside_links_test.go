// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// leadOut puts a link to another folder in the place of one in the folder of a task, as its agent
// could. It returns the files in the other folder, which has these.
func (b *bench) leadOut(task *store.Task, name string, theirs map[string]string) (files func() map[string]string) {
	b.t.Helper()
	out, at := b.t.TempDir(), filepath.Join(b.taskDir(task), name)
	for file, content := range theirs {
		writeFile(b.t, filepath.Join(out, file), content)
	}
	if err := os.RemoveAll(at); err != nil {
		b.t.Fatal(err)
	}
	if err := os.Symlink(out, at); err != nil {
		b.t.Skipf("no links here: %v", err)
	}
	return func() map[string]string {
		found := map[string]string{}
		for _, file := range dirNames(b.t, out) {
			found[file] = readFile(filepath.Join(out, file))
		}
		return found
	}
}

// What lies in a folder to which an agent has made a link is neither sent nor removed, and gets no
// message.
func TestEdge_NoLetterGoesThroughALink(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{says("done"), says("more")}}))
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Get"})
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	letter := map[string]string{"letter.md": "to: " + shortID(other) + "\n\nA secret.", "notes.txt": "theirs"}
	outbox, inbox := b.leadOut(task, "outbox", letter), b.leadOut(task, "inbox", nil)
	b.tell(task, "go on")
	if got := outbox(); !maps.Equal(got, letter) {
		t.Errorf("the folder behind the outbox has %q, want that nothing is gone", got)
	}
	if got := inbox(); len(got) != 0 {
		t.Errorf("the folder behind the inbox has %q", got)
	}
	if got := b.task(other).Inbox; len(got) != 0 {
		t.Errorf("the other task has %+v", got)
	}
}

// An agent that has made a link of the folder for its evidence shows nothing of what lies there, and
// what it hands in with its answer does not get there.
func TestEdge_NoEvidenceGoesThroughALink(t *testing.T) {
	t.Parallel()
	const shown = `{"requirements": [{"says": "It is dark", "by": "picture", "file": "dark.gif"}]}`
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("first", shown, map[string]string{"a.css": "dark", "$WALLFACER_TASK_DIR/evidence/dark.gif": aPicture}),
		showing("second", "", map[string]string{"b.css": "dark"}), says("I cannot show it."),
		showing("third\n--- evidence\n"+shown, "", map[string]string{"c.css": "dark", ".wallfacer-evidence/dark.gif": aPicture}), says("I cannot show it."),
		says("fourth"),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	theirs := map[string]string{"evidence.json": `{"requirements": [{"says": "A secret", "by": "picture", "file": "secret.gif"}]}`, "secret.gif": "theirs"}
	files := b.leadOut(task, "evidence", theirs)
	b.tell(task, "go on")
	b.tell(task, "go on")
	if got := files(); !maps.Equal(got, theirs) {
		t.Errorf("the folder behind the evidence has %q, want that nothing has changed", got)
	}
	if got := b.evidenceOf(task); got != "picture: It is dark (old)\n" {
		t.Errorf("stored is %q, want what it had shown before", got)
	}

	question := map[string]string{"evidence.json": `{"question": "Which one?"}`}
	files = b.leadOut(task, "evidence", question)
	b.tell(task, "go on")
	if got := files(); !maps.Equal(got, question) || b.task(task).Question != "" {
		t.Errorf("the folder behind the evidence has %q, and the task asks %q", got, b.task(task).Question)
	}
}

// An agent can make a link of all of the folder too. It hears that nothing can be read there, and
// nothing that it is given to read gets behind it.
func TestEdge_NothingIsWrittenThroughALink(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{says("first"), says("second"), says("again"), says("again")}}))
	b.withWorktrees(b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{Prompt: "rename Get"}), store.TaskStatusWaiting)
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{Minutes: 45}}))
	theirs := map[string]string{"board.json": "theirs", "budget.md": "theirs"}
	files := b.leadOut(task, ".", theirs)
	b.tell(task, "go on")
	wantIn(t, "what the agent hears", b.told(2), "The file cannot be read: "+b.taskDir(task)+" is no folder")
	if got := files(); !maps.Equal(got, theirs) {
		t.Errorf("the folder behind that of the task has %q", got)
	}
}

// A plan behind a link is not that of the agent. It is not read, and stays.
func TestEdge_NoPlanComesThroughALink(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: slices.Repeat([]reply{says("done")}, 4)}), splits(t))
	task := b.run(b.addSplitTask())
	theirs := map[string]string{"plan.json": lookers}
	files := b.leadOut(task, "parts", theirs)
	b.tell(task, "go on")
	wantIn(t, "what the agent hears", b.told(2), "Your plan cannot be used", "The file cannot be read")
	if got := files(); !maps.Equal(got, theirs) {
		t.Errorf("the folder behind that of the parts has %q", got)
	}
	b.wantParts(task, "")
}
