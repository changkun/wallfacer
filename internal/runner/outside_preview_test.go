// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// The app of a task runs in its copy, which Windows does not delete while a program is
// in it.
func TestAPreviewEndsBeforeTheCopyIsDeleted(t *testing.T) {
	t.Parallel()
	ws := runner.NewRepo(t)
	b := newBench(t, []string{ws}, taskRules(says("done")))
	first, copied := b.addWorktreeTask(store.TaskStatusWaiting)
	second, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	previews := b.Previews()
	for _, task := range []*store.Task{first, second} {
		app := preview.Program{Name: "web", Folder: ws, Start: previewtest.App("silent")}.In(task.WorktreePaths[ws])
		key := preview.Key{Workspace: "w", Of: task.ID.String()}
		if err := previews.Start(key, preview.App{Programs: []preview.Place{app}}); err != nil {
			t.Fatal(err)
		}
		out, _ := previews.Output(key, "web")
		for said := ""; said != "$ "+app.Start+"\nworks\n"; {
			chunk, err := out.ReadChunk(t.Context())
			if err != nil {
				t.Fatalf("%q: %v", said, err)
			}
			said += string(chunk)
		}
	}

	b.CleanupWorktrees(first.ID, first.WorktreePaths, first.BranchName)
	left := previews.Of("w")
	if len(left) != 1 || left[0].Of != second.ID.String() {
		t.Errorf("left: %+v, want that of the other task", left)
	}
	if _, err := os.Stat(filepath.Dir(copied)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder of the task is still there: %v", err)
	}
	b.Shutdown()
	if left := previews.Of("w"); len(left) != 0 {
		t.Errorf("after the end of the runner: %+v", left)
	}
}
