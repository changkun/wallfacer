// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"errors"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// oneBadWrite is a filesystem backend on which a single write of a task fails.
type oneBadWrite struct {
	*store.FilesystemBackend

	after int // writes that succeed before it; negative for none that fails
}

func (b *oneBadWrite) SaveTask(t *store.Task) error {
	b.after--
	if b.after == -1 {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveTask(t)
}

// When one of the new places cannot be saved, the backlog keeps its order, in
// memory and on the disk.
func TestMoveTask_AllPlacesOrNone(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fs, err := store.NewFilesystemBackend(dir)
	if err != nil {
		t.Fatal(err)
	}
	disk := &oneBadWrite{FilesystemBackend: fs, after: -1}
	s, err := storetest.NewStore(t, disk)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateTasks(ctx, []store.TaskCreateOptions{{Prompt: "d"}, {Prompt: "c"}, {Prompt: "b"}, {Prompt: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	last, first := created[0].ID, created[3].ID
	order := func(s *store.Store) (prompts string) {
		tasks, err := s.ListTasks(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range tasks {
			prompts += task.Prompt
		}
		return prompts
	}
	reopened := func() *store.Store {
		s, err := storetest.NewFileStore(t, dir)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	sub, deltas := s.Subscribe()
	defer s.Unsubscribe(sub)
	disk.after = 2
	if err := s.MoveTask(ctx, last, nil); !errors.Is(err, errDiskFull) {
		t.Fatalf("moving = %v, want the reason it failed", err)
	}
	if got := order(s); got != "abcd" {
		t.Errorf("the order is %q after a failed move, want abcd", got)
	}
	if got := order(reopened()); got != "abcd" {
		t.Errorf("the order on the disk is %q after a failed move, want abcd", got)
	}
	if len(deltas) != 0 {
		t.Errorf("%d changes were announced, want none", len(deltas))
	}

	disk.after = -1
	if err := s.MoveTask(ctx, last, &first); err != nil {
		t.Fatal(err)
	}
	if got, stored := order(s), order(reopened()); got != "adbc" || stored != got {
		t.Errorf("the order is %q and %q on the disk, want adbc", got, stored)
	}
}
