// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/workcopy"
)

// A Conflict is work that does not fit on what it was to be put on. Nothing was
// changed.
type Conflict struct {
	Files []string // those that both sides changed
}

func (e *Conflict) Error() string { return "conflicts in " + strings.Join(e.Files, ", ") }

// Rebase puts the commits of the branch in worktree that come after the commit from on top of
// the commit onto, in one line. The worktree has no uncommitted changes and nothing
// [Unfinished]. When there are conflicts, the branch is as it was before.
func Rebase(ctx context.Context, worktree, onto, from string) error {
	has, err := Has(ctx, worktree, onto, from)
	if err != nil {
		return err
	}
	if !has { // somebody has taken commits out from under the work
		return rebase(ctx, worktree, "--onto", onto, from)
	}
	on, err := Has(ctx, worktree, "HEAD", onto)
	if err != nil {
		return err
	}
	if on {
		return straighten(ctx, worktree, onto)
	}
	// Told only where to go, git leaves out what somebody has brought there already.
	return rebase(ctx, worktree, onto)
}

// rebase moves commits, or leaves the branch as it was.
func rebase(ctx context.Context, worktree string, args ...string) error {
	// The person's settings must not add a stash, move other branches or bring
	// the commits into another order.
	settings := []string{"-c", "rebase.autoStash=false", "-c", "rebase.updateRefs=false", "-c", "rebase.autoSquash=false", "rebase"}
	return whole(ctx, worktree, append(settings, args...)...)
}

// whole runs a git command that adds commits. When it stops in the middle, the
// branch is put back to what it was, and conflicts are returned as a [Conflict].
func whole(ctx context.Context, worktree string, args ...string) error {
	_, failed := git(ctx, worktree, append(workcopy.Identity(ctx, worktree), args...)...)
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
	args := append(workcopy.Identity(ctx, worktree), "commit", "-q", "--no-verify", "-C", last)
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

// Nested returns the repositories inside a working copy that git does not know yet, by their
// path in it. A commit has only that there is one, and none of its files.
func Nested(ctx context.Context, worktree string) ([]string, error) {
	out, err := cmdexec.Git(worktree, "ls-files", "-z", "--others", "--exclude-standard").WithContext(ctx).OutputBytes()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
		}
		return nil, fmt.Errorf("list the files of %s: %w", worktree, err)
	}
	// Of all that git lists here, only a repository ends in a slash.
	return slices.DeleteFunc(names(out), func(name string) bool { return !strings.HasSuffix(name, "/") }), nil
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

// parked is the message of the commit that holds what is not committed.
const parked = "wallfacer: not committed yet"

// Park puts the uncommitted changes of a working copy into a commit, so that they
// can be moved with the others. Unpark takes it apart again.
func Park(ctx context.Context, worktree string) error {
	if _, err := git(ctx, worktree, "add", "-A"); err != nil {
		return err
	}
	if cmdexec.Git(worktree, "diff", "--cached", "--quiet").WithContext(ctx).Run() == nil {
		return nil
	}
	args := append(workcopy.Identity(ctx, worktree), "-c", "commit.gpgSign=false", "commit", "-q", "--no-verify", "-m", parked)
	_, err := git(ctx, worktree, args...)
	return err
}

// Unpark makes uncommitted changes of what Park has put into the last commit of a
// working copy, if there is such a one. A server that was stopped in between does
// it at its next start, also when the rebase was half done.
func Unpark(ctx context.Context, worktree string) error {
	dir, err := gitDir(ctx, worktree)
	if err != nil {
		return err
	}
	if began, err := os.ReadFile(filepath.Join(dir, "rebase-merge", "orig-head")); err == nil {
		if ours, err := isParked(ctx, worktree, strings.TrimSpace(string(began))); err != nil || !ours {
			return err
		}
		if err := Abandon(ctx, worktree); err != nil {
			return err
		}
	}
	if holds, err := isParked(ctx, worktree, "HEAD"); err != nil || !holds {
		return err
	}
	_, err = git(ctx, worktree, "reset", "-q", "HEAD~1")
	return err
}

func isParked(ctx context.Context, worktree, commit string) (bool, error) {
	subject, err := cmdexec.Git(worktree, "log", "-1", "--format=%s", commit, "--").WithContext(ctx).Output()
	if err != nil {
		return false, fmt.Errorf("read the commit %s of %s: %w", commit, worktree, err)
	}
	return subject == parked, nil
}
