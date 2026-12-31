// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// TestCountOpen has the count agree with the list, and look at no task to get it: a
// page asks for it at every change of any workspace.
func TestCountOpen(t *testing.T) {
	s, err := storetest.NewFileStore(t, filepath.Join(t.TempDir(), "data"))
	must(t, err)
	t.Cleanup(s.WaitCompaction)
	statuses := []store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusCommitting, store.TaskStatusWaiting, store.TaskStatusFailed, store.TaskStatusDone}
	for _, status := range statuses {
		for _, archived := range []bool{false, false, true} {
			task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "a task"})
			must(t, err)
			must(t, s.ForceUpdateTaskStatus(t.Context(), task.ID, status), s.SetTaskArchived(t.Context(), task.ID, archived))
		}
	}
	want := store.OpenCount{}
	for _, task := range s.ListTasks(t.Context(), false) {
		switch task.Status {
		case store.TaskStatusInProgress, store.TaskStatusCommitting:
			want.AtWork++
		case store.TaskStatusWaiting, store.TaskStatusFailed:
			want.Waiting++
		}
	}
	if got := s.CountOpen(); got != want || got.AtWork == 0 {
		t.Errorf("there are %+v, want %+v", got, want)
	}
	if copies := testing.AllocsPerRun(10, func() { s.CountOpen() }); copies != 0 {
		t.Errorf("a count takes memory %v times, want none", copies)
	}
}
