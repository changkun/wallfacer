// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"

	"latere.ai/x/wallfacer/internal/look"
)

// WorkToLand is what is asked of the work of a task on its way to its branch.
type WorkToLand interface {
	// OnTarget reports whether the target has all commits of the work in a folder, here or at the remote.
	// What an agent has pushed or fetched itself counts. It is false when the target is gone.
	OnTarget(ctx context.Context, folder string) (bool, error)
	// Incoming counts the commits that the work in a folder gets when it is put on this one. It is asked
	// before that. A plain copy gets none.
	Incoming(ctx context.Context, folder, commit string) (int, error)
	// OnlyMerged reports whether the files in a folder have gone from one snapshot to a later one only
	// because the work is built on a later commit of its target now. head is the last commit that it had
	// at the first one.
	OnlyMerged(ctx context.Context, folder, head, before, after string) (bool, error)
	// LookAt returns the changes to the files that paths name, for a person to look at. They are those
	// since a commit, or without one since the work has begun, committed or not. There are none where
	// there is no copy any more.
	LookAt(ctx context.Context, folder, since string, paths look.Paths) ([]look.File, error)
}
