// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// onBoard returns the tasks that the board of a task has, by their id.
func (b *bench) onBoard(self uuid.UUID) map[string]runner.BoardTask {
	b.t.Helper()
	m, err := b.BoardOf(self)
	if err != nil {
		b.t.Fatal(err)
	}
	tasks := map[string]runner.BoardTask{}
	for _, task := range m.Tasks {
		tasks[task.ID] = task
	}
	return tasks
}

// TestBoard_OfATaskWithoutACopy shows a task that has no working copy yet the others in the
// folders of its workspace, and none that works somewhere else.
func TestBoard_OfATaskWithoutACopy(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	self := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	beside, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	elsewhere := b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{})
	if err := b.store.UpdateTaskWorktrees(t.Context(), elsewhere.ID, map[string]string{t.TempDir(): t.TempDir()}, "task/x"); err != nil {
		t.Fatal(err)
	}
	tasks := b.onBoard(self.ID)
	if _, other := tasks[elsewhere.ID.String()]; other || len(tasks) != 2 || !tasks[self.ID.String()].IsSelf {
		t.Errorf("the board has %+v, want the task and the one beside it", tasks)
	}
	if tasks[beside.ID.String()].WorktreeMount == nil {
		t.Error("the board does not say where the files of the other task are")
	}
}

// TestBoard_IsThatOfItsWorkspace has two workspaces open. The board of a task has the tasks of
// its own workspace, and that of a task which no open workspace has is empty.
func TestBoard_IsThatOfItsWorkspace(t *testing.T) {
	t.Parallel()
	b, mgr, _ := newManagedBench(t, runner.NewRepo(t), nil)
	first := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	b.store, _ = openFolder(t, mgr, runner.NewRepo(t))
	second := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	for _, task := range []*store.Task{first, second} {
		tasks := b.onBoard(task.ID)
		if _, own := tasks[task.ID.String()]; !own || len(tasks) != 1 {
			t.Errorf("the board of %s has %+v, want only the task", task.ID, tasks)
		}
	}
	if tasks := b.onBoard(uuid.New()); len(tasks) != 0 {
		t.Errorf("the board of a task that no workspace has shows %+v", tasks)
	}
}

// TestBoard_OfAChat has the tasks of the project of the chat, none of them as its own, with where
// their files are. Of the other projects it has only the names.
func TestBoard_OfAChat(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	reports, err := b.store.Projects().Create("Reports", "")
	if err != nil {
		t.Fatal(err)
	}
	general, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	theirs := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Title: "Export as CSV", Project: reports.ID})

	board := func(project string) runner.BoardManifest {
		t.Helper()
		data, err := b.BoardForChat(t.Context(), "", project) // the bench has one workspace
		if err != nil {
			t.Fatal(err)
		}
		var m runner.BoardManifest
		if err := json.Unmarshal(data, &m, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if m := board(""); len(m.Tasks) != 1 || m.Tasks[0].ID != general.ID.String() || m.Tasks[0].WorktreeMount == nil || m.Tasks[0].IsSelf || m.SelfTaskID != "" ||
		!slices.Equal(m.Elsewhere, []runner.ElsewhereTask{{ShortID: shortID(theirs), Title: "Export as CSV", Project: "Reports"}}) {
		t.Errorf("a chat of the first project sees %+v", m)
	}
	if m := board(reports.ID); len(m.Tasks) != 1 || m.Tasks[0].ID != theirs.ID.String() {
		t.Errorf("a chat of the other project sees %+v", m)
	}
}

// TestBoard_ThatIsLarge has more tasks than an agent should read. None is left out, and the
// log names those that take the most.
//
// It is not parallel, because it stands in for the log of the package.
func TestBoard_ThatIsLarge(t *testing.T) {
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	const others = 130
	for i := range others {
		b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: fmt.Sprint(i, strings.Repeat(" word", 200))})
	}
	self := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: strings.Repeat("word ", 1000)})
	log := runner.LogOf(t, b.Runner)

	if tasks := b.onBoard(self.ID); len(tasks) != others+1 || len(tasks[self.ID.String()].Prompt) != 5000 {
		t.Errorf("the board has %d tasks, and its own prompt has %d bytes", len(tasks), len(tasks[self.ID.String()].Prompt))
	}
	if said := log(); !strings.Contains(said, "board manifest is large") || !strings.Contains(said, `task1="`+shortID(self)) || strings.Contains(said, "task6=") {
		t.Errorf("the log says:\n%s", said)
	}
}
