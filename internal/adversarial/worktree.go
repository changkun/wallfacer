// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
)

// newCriticWorktree creates a throwaway git worktree with the content of
// srcWorktree as it is, uncommitted and untracked files included, so a review
// critic can read the codebase and run tests in isolation. This matters because
// wallfacer's claude harness runs every agent with
// --dangerously-skip-permissions: a critic pointed at the real worktree could
// write to it and run tests that dirty the tree, which the commit pipeline's
// `git add -A` would then stage into the task branch.
//
// The worktree is a sibling of srcWorktree (in the shared per-task dir), so it
// is never inside the real worktree and is removed by worktree GC if cleanup is
// missed. cleanup is always safe to call (no-op on partial failure).
func newCriticWorktree(ctx context.Context, srcWorktree string) (path string, cleanup func(), err error) {
	noop := func() {}
	commit, err := commitOfContent(ctx, srcWorktree)
	if err != nil {
		return "", noop, err
	}
	id := uuid.NewString()[:8]
	path = filepath.Join(filepath.Dir(srcWorktree), ".review-critic-"+id)
	branch := "review-critic-" + id
	if err := gitutil.CreateWorktreeAt(srcWorktree, path, branch, commit); err != nil {
		return "", noop, err
	}
	return path, func() {
		if err := gitutil.RemoveWorktree(srcWorktree, path, branch); err != nil {
			logger.Handler.Warn("review: remove the critic's worktree", "path", path, "error", err)
		}
	}, nil
}

// commitOfContent returns a commit on top of HEAD that holds the files of the
// worktree as they are. Neither the branch nor what is staged in the worktree
// changes.
func commitOfContent(ctx context.Context, worktree string) (string, error) {
	tree, err := gittree.Of(ctx, worktree)
	if err != nil {
		return "", err
	}
	const name, email = "wallfacer", "wallfacer@localhost"
	commit, err := cmdexec.Git(worktree, "-c", "user.name="+name, "-c", "user.email="+email,
		"commit-tree", "--no-gpg-sign", "-p", "HEAD", "-m", "wallfacer: work under review", tree).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("make a commit of the files of %s: %w", worktree, err)
	}
	return commit, nil
}
