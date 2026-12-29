// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// newCriticCopy makes a throwaway working copy with the content of the one at dir as it is,
// uncommitted and untracked files included, for a critic to read and to run tests in. Agents run
// without asking for permission, so a critic in the real one could change files, which the
// landing would then commit as work.
//
// It is beside dir, in the folder of the task, and goes with that folder when nobody calls
// cleanup, which may always be called.
func newCriticCopy(ctx context.Context, dir string) (path string, cleanup func(), err error) {
	noop := func() {}
	commit, err := commitOfContent(ctx, dir)
	if err != nil {
		return "", noop, err
	}
	name := "review-critic-" + uuid.NewString()[:8]
	c := workcopy.Copy{Folder: dir, Dir: filepath.Join(filepath.Dir(dir), "."+name)}
	remove := func() {
		if err := errors.Join(c.Forget(context.WithoutCancel(ctx), name), workcopy.Remove(c.Dir)); err != nil {
			logger.Handler.Warn("review: remove the critic's working copy", "path", c.Dir, "error", err)
		}
	}
	if err := c.Make(ctx, name, commit); err != nil {
		remove()
		return "", noop, err
	}
	return c.Dir, remove, nil
}

// commitOfContent returns a commit on top of HEAD that holds the files of the
// worktree as they are. Neither the branch nor what is staged in the worktree
// changes.
func commitOfContent(ctx context.Context, worktree string) (string, error) {
	tree, err := gittree.Of(ctx, worktree)
	if err != nil {
		return "", err
	}
	commit, err := cmdexec.Git(worktree, "-c", "user.name="+product.Name, "-c", "user.email=wallfacer@localhost",
		"commit-tree", "--no-gpg-sign", "-p", "HEAD", "-m", "wallfacer: work under review", tree).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("make a commit of the files of %s: %w", worktree, err)
	}
	return commit, nil
}
