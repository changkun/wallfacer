// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"
)

// A Conflict is work that does not fit on what it was to be put on. Nothing was
// changed.
type Conflict struct {
	Files []string // those that both sides changed
}

func (e *Conflict) Error() string { return "conflicts in " + strings.Join(e.Files, ", ") }

// Rebase puts the commits of the branch in worktree on top of the commit onto, in
// one line. The worktree has no uncommitted changes and nothing [Unfinished]. When
// there are conflicts, the branch is as it was before.
func Rebase(ctx context.Context, worktree, onto string) error {
	on, err := Has(ctx, worktree, "HEAD", onto)
	if err != nil {
		return err
	}
	if on {
		return straighten(ctx, worktree, onto)
	}
	// The person's settings must not add a stash, move other branches or bring
	// the commits into another order.
	args := append(gitutil.GlobalIdentityOverrides(ctx),
		"-c", "rebase.autoStash=false", "-c", "rebase.updateRefs=false", "-c", "rebase.autoSquash=false",
		"rebase", onto)
	_, failed := git(ctx, worktree, args...)
	if failed == nil {
		return nil
	}
	files, err := unmerged(ctx, worktree)
	if err != nil {
		return errors.Join(failed, err)
	}
	if err := Abandon(context.WithoutCancel(ctx), worktree); err != nil {
		return errors.Join(failed, err)
	}
	if len(files) > 0 && ctx.Err() == nil {
		return &Conflict{Files: files}
	}
	return failed
}

// straighten makes one commit of work that already builds on the commit onto but
// merged it in, because then the conflicts were resolved in the merge and would
// come back when the commits were moved one by one. Work without a merge stays as
// it is.
func straighten(ctx context.Context, worktree, onto string) error {
	merges, err := cmdexec.Git(worktree, "rev-list", "--merges", "--max-count=1", onto+"..HEAD", "--").WithContext(ctx).Output()
	if err != nil {
		return fmt.Errorf("look for merges in %s: %w", worktree, err)
	}
	if merges == "" {
		return nil
	}
	last, err := cmdexec.Git(worktree, "rev-list", "--no-merges", "--max-count=1", onto+"..HEAD", "--").WithContext(ctx).Output()
	if err != nil {
		return fmt.Errorf("look for the last commit in %s: %w", worktree, err)
	}
	if last == "" { // merges only, which brought nothing of their own
		last = merges
	}
	// Between the two commands the changes are staged, so the next try finds
	// them and commits them.
	if _, err := git(ctx, worktree, "reset", "-q", "--soft", onto); err != nil {
		return err
	}
	if same := cmdexec.Git(worktree, "diff", "--cached", "--quiet").WithContext(ctx).Run() == nil; same {
		return nil
	}
	args := append(gitutil.GlobalIdentityOverrides(ctx), "commit", "-q", "--no-verify", "-C", last)
	_, err = git(ctx, worktree, args...)
	return err
}

// unmerged returns the files that a merge or a rebase has stopped at.
func unmerged(ctx context.Context, worktree string) ([]string, error) {
	out, err := cmdexec.Git(worktree, "diff", "--name-only", "-z", "--diff-filter=U").WithContext(context.WithoutCancel(ctx)).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("read the conflicts in %s: %w", worktree, err)
	}
	return names(out), nil
}

// operations are git's own files that say which operation stopped in the middle,
// with the command that ends it.
var operations = []struct{ file, command string }{
	{"rebase-merge", "rebase"}, {"rebase-apply", "rebase"},
	{"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"},
}

// Unfinished returns the git command that stopped in the middle in a working copy
// and waits to be continued, such as "rebase", or "".
func Unfinished(ctx context.Context, worktree string) (command string, err error) {
	dir, err := gitDir(ctx, worktree)
	if err != nil {
		return "", err
	}
	for _, op := range operations {
		if _, err := os.Stat(filepath.Join(dir, op.file)); err == nil {
			return op.command, nil
		}
	}
	return "", nil
}

// Abandon ends what is unfinished in a working copy and puts back what was there
// before it began.
func Abandon(ctx context.Context, worktree string) error {
	command, err := Unfinished(ctx, worktree)
	if err != nil || command == "" {
		return err
	}
	_, err = git(ctx, worktree, command, "--abort")
	return err
}

// gitDir returns the folder with git's own files about one working copy.
func gitDir(ctx context.Context, worktree string) (string, error) {
	dir, err := cmdexec.Git(worktree, "rev-parse", "--absolute-git-dir").WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("find the git folder of %s: %w", worktree, err)
	}
	return dir, nil
}
