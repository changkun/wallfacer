// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"maps"
	"os"
	"path/filepath"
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
