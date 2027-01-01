// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"latere.ai/x/wallfacer/internal/store"
)

// CountBehind counts the commits that the target of a task has in repo and its
// worktree has not, as of the last fetch. Without a worktree there are none.
func (b *Board) CountBehind(ctx context.Context, t *store.Task, repo string) (int, error) {
	work := b.place.Work(t)
	if !work.Has(repo) {
		return 0, nil
	}
	return work.Behind(ctx, repo, b.LandingOf(ctx, t, repo))
}
