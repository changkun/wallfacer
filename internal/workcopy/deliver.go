// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Deliver brings the last commit of a copy, with all that it is made on, into the repository
// of the person's folder, and returns it. No ref is on it there: the caller sets one, or
// pushes it.
func (c Copy) Deliver(ctx context.Context) (string, error) {
	head, err := c.Head(ctx)
	if err == nil {
		// The setting is the person's, and it is about repositories of strangers.
		err = run(context.WithoutCancel(ctx), c.Folder, "-c", "protocol.file.allow=always", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
			"fetch", "-q", "--no-tags", "--no-write-fetch-head", c.repository(), "HEAD")
	}
	if err != nil {
		return "", fmt.Errorf("bring the work into %s: %w", c.Folder, err)
	}
	return head, nil
}

// Head returns the last commit of a copy, whether or not its files are there.
func (c Copy) Head(ctx context.Context) (string, error) {
	return gitref.Tip(ctx, c.repository(), "HEAD")
}

// Content returns the commit with all that is in a copy whose files are away. It is not the
// last one of the work when something was not committed.
func (c Copy) Content(ctx context.Context) (string, error) {
	if saved, err := gitref.Tip(ctx, c.repository(), savedRef); err != nil || saved != "" {
		return saved, err
	}
	return c.Head(ctx)
}

// Save makes a commit of what is not committed in a copy, beside its branch. After that the
// files can go. What git ignores is not in it.
func (c Copy) Save(ctx context.Context) error {
	repo := c.repository()
	tree, err := gittree.Of(ctx, c.Dir)
	if err != nil {
		return err
	}
	committed, err := output(ctx, repo, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	if tree == committed {
		return deleteRef(ctx, repo, savedRef)
	}
	commit, err := output(ctx, repo, "-c", "user.name=Wallfacer", "-c", "user.email=wallfacer@local",
		"commit-tree", tree, "-p", "HEAD", "-m", "wallfacer: not committed yet")
	if err != nil {
		return err
	}
	return setRef(ctx, repo, savedRef, commit)
}

// PutAway saves a copy and moves its files into the folder aside, for the caller to delete.
// The copy is as it was when this fails.
func (c Copy) PutAway(ctx context.Context, aside string) error {
	if err := c.Save(ctx); err != nil {
		return fmt.Errorf("save the working copy of %s: %w", c.Folder, err)
	}
	if err := wholefile.Rename(c.Dir, filepath.Join(aside, filepath.Base(c.Dir))); err != nil {
		return fmt.Errorf("move the files of the working copy of %s aside: %w", c.Folder, err)
	}
	return nil
}

// Forward brings a copy to a commit that builds on its last one and that the repository of the
// person has, such as one that another copy of it has delivered. All that is in the copy has to be
// committed. Nothing moves when git refuses.
func (c Copy) Forward(ctx context.Context, commit string) error {
	ctx = context.WithoutCancel(ctx) // a git that is killed leaves half of the files
	err := run(ctx, c.Dir, "-c", "merge.autoStash=false", "merge", "-q", "--no-stat", "--ff-only", "--no-overwrite-ignore", commit)
	if err == nil {
		err = c.keepNow(ctx)
	} else { // git moves the files before the branch, and does not put them back itself
		err = errors.Join(err, run(ctx, c.Dir, "read-tree", "-m", "-u", commit, "HEAD"))
	}
	if err != nil {
		return fmt.Errorf("bring the working copy of %s to %s: %w", c.Folder, commit, err)
	}
	return nil
}
