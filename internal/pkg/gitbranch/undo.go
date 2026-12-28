// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"strings"

	"latere.ai/x/wallfacer/internal/workcopy"
)

// Undo takes back what the commits after from have changed, up to and with the
// commit to, in one commit on the branch of worktree. It does not matter how many
// they are and whether one of them is a merge. The worktree has no uncommitted
// changes. It reports false, and adds no commit, when none of the changes is left.
// Changes that later commits have built on are a [Conflict].
func Undo(ctx context.Context, worktree, from, to, message string) (bool, error) {
	// As a commit that follows the work and has the files from before it, the way
	// back can be picked like any other.
	args := append(workcopy.Identity(ctx, worktree), "commit-tree", from+"^{tree}", "-p", to, "-m", message)
	back, err := git(ctx, worktree, args...)
	if err != nil {
		return false, err
	}
	// Git stops at a commit without changes, unless it is told to keep it.
	if err := whole(ctx, worktree, "cherry-pick", "--allow-empty", "--keep-redundant-commits", strings.TrimSpace(back)); err != nil {
		return false, err
	}
	changed, err := git(ctx, worktree, "diff", "--name-only", "HEAD~1", "HEAD")
	if err != nil || strings.TrimSpace(changed) != "" {
		return err == nil, err
	}
	return false, Reset(ctx, worktree, "HEAD~1")
}

// Reset puts the branch of worktree at a commit, and the files with it. What was
// not committed is gone.
func Reset(ctx context.Context, worktree, commit string) error {
	_, err := git(ctx, worktree, "reset", "--quiet", "--hard", commit)
	return err
}
