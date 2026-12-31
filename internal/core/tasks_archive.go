// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// TaskRecord is a task that is live, archived (archived is true) or deleted
// (deleted_at is set).
//
//ts:export TaskRecord
type TaskRecord struct {
	store.Task
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	// PurgeAt is when a deleted task can no longer be restored. Its files go
	// when the workspace is next opened after that.
	PurgeAt *time.Time `json:"purge_at,omitempty"`
}

// TaskRecord returns a stored task with the time at which it is removed for good, if it is deleted.
func (a *App) TaskRecord(t store.TaskRecord) TaskRecord {
	rec := TaskRecord{Task: t.Task, DeletedAt: t.DeletedAt}
	if t.DeletedAt != nil {
		purge := t.DeletedAt.AddDate(0, 0, a.retentionDays)
		rec.PurgeAt = &purge
	}
	return rec
}

// SetTombstoneRetention sets for how many days a deleted task is kept.
func (a *App) SetTombstoneRetention(days int) { a.retentionDays = days }

// ArchiveEach archives the tasks or takes them out of the archive, and returns
// the ids of those it did before one failed.
func (b *Board) ArchiveEach(ctx context.Context, s *store.Store, tasks []store.Task, archived bool) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(tasks))
	for _, t := range tasks {
		if err := b.applyArchive(ctx, s, t, archived); err != nil {
			return ids, err
		}
		ids = append(ids, t.ID)
	}
	return ids, nil
}
