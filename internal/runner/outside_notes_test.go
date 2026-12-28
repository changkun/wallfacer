// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// TestEdge_AnAgentIsToldOfTheNotes checks what the agent of a task is told: where the notes
// of its own workspace are and which one its task comes from, in its first turn only, and
// nothing when there is no note or when the workspace keeps them to its people.
func TestEdge_AnAgentIsToldOfTheNotes(t *testing.T) {
	t.Parallel()
	mine := runner.NewRepo(t)
	b, mgr, _ := newManagedBench(t, mine, taskRules(says("one"), says("two"), says("three"), says("four")))
	turn := func(task *store.Task) string {
		b.RunBackground(task.ID)
		b.settle()
		return b.told(len(b.taskLaunches()) - 1)
	}
	if got := turn(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})); strings.Contains(got, notes.IndexFile) {
		t.Errorf("without a note the agent is told %q", got)
	}

	note, err := notes.Of(b.store.DataDir()).Create(notes.New{Title: "Plan"})
	if err != nil {
		t.Fatal(err)
	}
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{NoteID: note.ID})
	if got := turn(task); !strings.Contains(got, b.store.DataDir()) || !strings.Contains(got, "This task comes from "+note.ID) {
		t.Errorf("the agent of a task from a note is told %q", got)
	}
	b.say(task, "go on")
	if got := turn(task); strings.Contains(got, notes.IndexFile) {
		t.Errorf("the agent is told of the notes again: %q", got)
	}

	all, err := mgr.ListWorkspaces(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Update(all[0].ID, func(w *workspace.Workspace) error { w.NotesHidden = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if got := turn(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{NoteID: note.ID})); strings.Contains(got, notes.IndexFile) || strings.Contains(got, note.ID) {
		t.Errorf("the agent is told %q, although the workspace keeps its notes to itself", got)
	}
}
