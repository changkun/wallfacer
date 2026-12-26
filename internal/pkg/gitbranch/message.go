// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"slices"
	"strings"

	"latere.ai/x/pkg/gitutil"
)

// Say puts a line at the end of the message of the last commit in worktree, unless a commit
// after base has it. It replaces that commit, which nobody else may have yet. The files and
// the index stay as they are.
func Say(ctx context.Context, worktree, base, line string) error {
	said, err := git(ctx, worktree, "log", "--format=%B", base+"..HEAD")
	if err != nil || slices.Contains(lines(said), line) {
		return err
	}
	last, err := git(ctx, worktree, "log", "-1", "--format=%B")
	if err != nil {
		return err
	}
	// Without the files, and what else would go into the commit: a check has seen what is in it.
	args := append(gitutil.GlobalIdentityOverrides(ctx), "commit", "-q", "--amend", "--only", "--allow-empty", "--no-verify", "--cleanup=whitespace", "-m", strings.TrimSpace(last)+"\n\n"+line)
	_, err = git(ctx, worktree, args...)
	return err
}
