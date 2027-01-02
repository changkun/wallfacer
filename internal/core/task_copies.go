// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// CopyWith returns where the working copy of a task is that has the files of a folder, or "".
func (b *Board) CopyWith(task *store.Task, folder string) string {
	return b.place.Work(task).CopyWith(folder)
}

// Commits returns the commits of a task, also those that no turn has saved yet.
func (b *Board) Commits(ctx context.Context, id uuid.UUID) ([]store.TaskCommit, error) {
	return runner.TaskCommits(ctx, b.place, b.Store, id)
}
