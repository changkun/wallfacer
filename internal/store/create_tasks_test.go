// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// nearlyFullDisk is a filesystem backend that has room for a number of tasks.
type nearlyFullDisk struct {
	*store.FilesystemBackend

	room int
}

func (b *nearlyFullDisk) SaveTask(t *store.Task) error {
	if b.room == 0 {
		return errDiskFull
	}
	b.room--
	return b.FilesystemBackend.SaveTask(t)
}

// Tasks that are created together exist together or not at all, also after the
// store is opened again.
func TestCreateTasks_AllOrNone(t *testing.T) {
	ctx := context.Background()
	fs, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	disk := &nearlyFullDisk{FilesystemBackend: fs, room: 2}
	s, err := storetest.NewStore(t, disk)
	if err != nil {
		t.Fatal(err)
	}
	three := []store.TaskCreateOptions{{Prompt: "one"}, {Prompt: "two"}, {Prompt: "three"}}
	if created, err := s.CreateTasks(ctx, three); !errors.Is(err, errDiskFull) || created != nil {
		t.Fatalf("created %v, %v, want none and the reason", created, err)
	}
	if tasks, err := s.ListTasks(ctx, true); err != nil || len(tasks) != 0 {
		t.Errorf("%d tasks exist (%v), want none", len(tasks), err)
	}
	if left, err := fs.LoadAll(); err != nil || len(left) != 0 {
		t.Errorf("%d tasks are left on the disk (%v), want none", len(left), err)
	}

	disk.room = 3
	created, err := s.CreateTasks(ctx, three)
	if err != nil || len(created) != 3 {
		t.Fatalf("created %v, %v", created, err)
	}
	if created[0].Prompt != "one" || created[0].Position <= created[1].Position || created[1].Position <= created[2].Position {
		t.Errorf("created %+v, want each above the one before it", created)
	}
}

// What a store writes past its backend lands in the backend's folder, also when
// the backend is wrapped.
func TestNewStore_TurnUsageStaysInTheBackendsFolder(t *testing.T) {
	dir := t.TempDir()
	fs, err := store.NewFilesystemBackend(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewStore(t, &nearlyFullDisk{FilesystemBackend: fs, room: 1})
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "one"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AppendTurnUsage(task.ID, store.TurnUsageRecord{Turn: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, task.ID.String(), "turn-usage.jsonl")); err != nil {
		t.Error(err)
	}
}
