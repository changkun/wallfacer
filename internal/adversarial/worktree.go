// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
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
// worktree as they are. It is made with an index of its own, so that neither
// the branch nor what is staged in the worktree changes.
func commitOfContent(ctx context.Context, worktree string) (string, error) {
	gitDir, err := cmdexec.Git(worktree, "rev-parse", "--absolute-git-dir").WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("find the git folder of %s: %w", worktree, err)
	}
	tmp, err := os.MkdirTemp("", "wallfacer-review-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // a leftover in the temporary folder harms nobody

	// Starting from the real index spares git reading every unchanged file.
	index := filepath.Join(tmp, "index")
	content, err := os.ReadFile(filepath.Join(gitDir, "index"))
	switch {
	case err == nil:
		err = os.WriteFile(index, content, 0o600)
	case errors.Is(err, fs.ErrNotExist):
		err = nil // nothing was ever added
	}
	if err != nil {
		return "", fmt.Errorf("copy the index of %s: %w", worktree, err)
	}

	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", worktree}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index,
			"GIT_AUTHOR_NAME=wallfacer", "GIT_AUTHOR_EMAIL=wallfacer@localhost",
			"GIT_COMMITTER_NAME=wallfacer", "GIT_COMMITTER_EMAIL=wallfacer@localhost")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s in %s: %w: %s", args[0], worktree, err, strings.TrimSpace(stderr.String()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := git("add", "-A"); err != nil {
		return "", err
	}
	tree, err := git("write-tree")
	if err != nil {
		return "", err
	}
	return git("commit-tree", "--no-gpg-sign", "-p", "HEAD", "-m", "wallfacer: work under review", tree)
}
