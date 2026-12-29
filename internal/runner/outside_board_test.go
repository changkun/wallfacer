// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// onBoard returns the tasks that the board of a task has, by their id.
func (b *bench) onBoard(workspace string, self uuid.UUID) map[string]runner.BoardTask {
	b.t.Helper()
	m, err := b.GenerateBoardManifest(workspace, self, true)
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
	tasks := b.onBoard("", self.ID)
	if _, other := tasks[elsewhere.ID.String()]; other || len(tasks) != 2 || !tasks[self.ID.String()].IsSelf {
		t.Errorf("the board has %+v, want the task and the one beside it", tasks)
	}
	if tasks[beside.ID.String()].WorktreeMount == nil {
		t.Error("the board does not say where the files of the other task are")
	}
}

// TestBoard_IsThatOfItsWorkspace has two workspaces open. Each board has the tasks of its own,
// and that of a workspace which is not open has none.
func TestBoard_IsThatOfItsWorkspace(t *testing.T) {
	t.Parallel()
	b, mgr, _ := newManagedBench(t, runner.NewRepo(t), nil)
	first := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	b.store, _ = openFolder(t, mgr, runner.NewRepo(t))
	second := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	var all []string
	for _, open := range mgr.Opened() {
		tasks := b.onBoard(open.Key, uuid.Nil)
		if len(tasks) != 1 {
			t.Errorf("the board of %s has %+v, want one task", open.Key, tasks)
		}
		for id := range tasks {
			all = append(all, id)
		}
	}
	if !slices.Contains(all, first.ID.String()) || !slices.Contains(all, second.ID.String()) {
		t.Errorf("the boards have %v, want %s and %s", all, first.ID, second.ID)
	}
	if tasks := b.onBoard("closed", uuid.Nil); len(tasks) != 0 {
		t.Errorf("the board of a workspace that is not open has %+v", tasks)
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
	var log bytes.Buffer
	was := logger.Runner
	logger.Runner = slog.New(slog.NewTextHandler(&log, nil))
	defer func() { logger.Runner = was }()

	if tasks := b.onBoard("", self.ID); len(tasks) != others+1 || len(tasks[self.ID.String()].Prompt) != 5000 {
		t.Errorf("the board has %d tasks, and its own prompt has %d bytes", len(tasks), len(tasks[self.ID.String()].Prompt))
	}
	if said := log.String(); !strings.Contains(said, "board manifest is large") || !strings.Contains(said, `task1="`+shortID(self)) || strings.Contains(said, "task6=") {
		t.Errorf("the log says:\n%s", said)
	}
}
