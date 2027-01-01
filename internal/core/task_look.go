// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/store"
)

var failLookFirst = failure.New(failure.Conflict, "task_look_first",
	"Some of these changes need your review. Review them, then merge the work.")

// ChangesToLookAt returns the changes of a task that a person looks at before they land, and
// notes when they cannot be read.
func (b *Board) ChangesToLookAt(ctx context.Context, t *store.Task) ([]look.File, error) {
	files, err := b.Runner.ToLookAt(ctx, t)
	if err != nil && ctx.Err() == nil { // otherwise nobody waits for the answer any more
		logger.Core.WarnContext(ctx, "what a person looks at in a task cannot be read", "task", t.ID, "error", err)
	}
	return files, err
}

// needsNoLook reports whether the work of a task is known to have nothing that a person
// looks at first.
func (b *Board) needsNoLook(ctx context.Context, t *store.Task) bool {
	files, err := b.ChangesToLookAt(ctx, t)
	return err == nil && len(files) == 0
}
