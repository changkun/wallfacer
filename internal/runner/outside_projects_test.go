// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_AnAgentIsToldOfItsProject checks what the agent of a task knows of its project and
// of another one: the goal, the state of the tasks and the notes of its own, and of the other
// one only the names of the tasks that are not over.
func TestEdge_AnAgentIsToldOfItsProject(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{says("one"), says("two")}}))
	projects := b.store.Projects()
	reports, err := projects.Create("Reports", "One file for the accountant.")
	if err != nil {
		t.Fatal(err)
	}
	for title, in := range map[string]string{"Hiring": "", "Weekly report": reports.ID} {
		if _, err := notes.Of(b.store.DataDir()).Create(notes.New{Title: title, Project: in}); err != nil {
			t.Fatal(err)
		}
	}
	add := func(title, in string, status store.TaskStatus) *store.Task {
		return b.addTask(status, store.TaskCreateOptions{Title: title, Prompt: "the secret of " + title, Project: in})
	}
	beside := add("Export as CSV", reports.ID, store.TaskStatusWaiting)
	elsewhere := add("Rename Get", "", store.TaskStatusWaiting)
	add("Old work", "", store.TaskStatusDone)
	task := b.run(add("Print the week", reports.ID, store.TaskStatusInProgress))

	told := b.told(0)
	for _, want := range []string{`project "Reports"`, "One file for the accountant.", "tasks of your project", "other_projects", "index-" + reports.ID + ".md"} {
		if !strings.Contains(told, want) {
			t.Errorf("the agent is not told %q: %q", want, told)
		}
	}
	m, err := b.GenerateBoardManifest("", task.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	var on []string
	for _, k := range m.Tasks {
		on = append(on, k.ID)
	}
	if want := []string{beside.ID.String(), task.ID.String()}; !slices.Equal(slices.Sorted(slices.Values(on)), slices.Sorted(slices.Values(want))) {
		t.Errorf("the board has the tasks %q, want %q", on, want)
	}
	if want := []runner.ElsewhereTask{{ShortID: shortID(elsewhere), Title: "Rename Get", Project: "General"}}; !slices.Equal(m.Elsewhere, want) {
		t.Errorf("of the other project the board has %+v, want %+v", m.Elsewhere, want)
	}

	// Without another project that has work, nobody is told of one.
	if err := b.store.ForceUpdateTaskStatus(t.Context(), elsewhere.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	b.run(add("Sort it", reports.ID, store.TaskStatusInProgress))
	if told := b.told(len(b.taskLaunches()) - 1); strings.Contains(told, "other_projects") || !strings.Contains(told, "board.json lists the tasks, with their state") {
		t.Errorf("without work in another project the agent is told %q", told)
	}
}
