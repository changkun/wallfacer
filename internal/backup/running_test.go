// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/store"
)

// The events of a task are packed into one file, and their own go away, while a backup
// reads them. None is missing in it.
func TestABackupWhileTheServerPacksEvents(t *testing.T) {
	const tasks, events = 30, 40
	p := placeIn(t.TempDir())
	backend, err := store.NewFilesystemBackend(filepath.Join(p.Data, "0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	for round := range 5 {
		ids, all := make([]uuid.UUID, tasks), make([]store.TaskEvent, events)
		for i := range all {
			all[i] = store.TaskEvent{ID: int64(i + 1), EventType: store.EventTypeSystem, Data: []byte(`{}`)}
		}
		for i := range ids {
			ids[i] = uuid.UUID{byte(round), byte(i)} // in the order in which they are read
			for _, e := range all {
				if err := backend.SaveEvent(ids[i], int(e.ID), e); err != nil {
					t.Fatal(err)
				}
			}
		}

		var packing sync.WaitGroup
		t.Cleanup(packing.Wait) // before its folder is deleted, also when the backup fails
		packing.Go(func() {
			for _, id := range ids {
				if err := backend.CompactEvents(id, all); err != nil {
					t.Error(err)
				}
			}
		})
		made := save(t, p, backup.Options{})
		packing.Wait()

		there := placeIn(t.TempDir())
		if _, err := backup.Restore(t.Context(), there, made.File); err != nil {
			t.Fatal(err)
		}
		restored, err := store.NewFilesystemBackend(filepath.Join(there.Data, "0123456789abcdef"))
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			got, _, err := restored.LoadEvents(id)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != events {
				t.Errorf("round %d: %s has %d events of %d", round, id, len(got), events)
			}
		}
	}
}
