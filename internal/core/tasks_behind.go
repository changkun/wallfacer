// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
)

// CountBehind counts the commits that the target of a task has in repo and its
// worktree has not, as of the last fetch.
func (b *Board) CountBehind(ctx context.Context, t *store.Task, repo string) (int, error) {
	return computer.Behind(ctx, t, repo, b.LandingOf(ctx, t, repo))
}
