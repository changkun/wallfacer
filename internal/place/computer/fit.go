// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Fit implements [place.Landing].
func (c workingCopy) Fit(ctx context.Context, onto place.Onto) (place.Changes, error) {
	if c.Plain() {
		return c.compare(ctx, cmp.Or(onto.Copy, c.at.Folder))
	}
	if !onto.Loose {
		return place.Changes{}, c.build(ctx, onto)
	}
	if err := gitbranch.Park(ctx, c.at.Dir); err != nil {
		return place.Changes{}, err
	}
	err := c.build(ctx, onto)
	if back := gitbranch.Unpark(context.WithoutCancel(ctx), c.at.Dir); back != nil {
		err = errors.Join(err, back)
	}
	return place.Changes{}, err
}

// compare finds what the files at into do not have yet. They have no history that would keep what
// somebody has changed there, so their version of a file that both have changed comes into the copy.
func (c workingCopy) compare(ctx context.Context, into string) (place.Changes, error) {
	changes, err := foldercopy.Compare(c.at.Dir, into)
	if err != nil {
		return place.Changes{}, err
	}
	if len(changes.Clash) > 0 {
		theirs, err := changes.TakeTheirs()
		if err != nil {
			return place.Changes{}, err
		}
		clash := &place.Clash{}
		for _, t := range theirs {
			clash.Theirs = append(clash.Theirs, place.Theirs{File: t.Path, At: filepath.ToSlash(t.At)})
		}
		return place.Changes{}, clash
	}
	first, err := foldercopy.FirstCommit(ctx, c.at.Dir)
	if err != nil {
		return place.Changes{}, err
	}
	diff, err := cmdexec.Git(c.at.Dir, gitpatch.Args("diff", first, "HEAD", "--")...).WithContext(ctx).OutputBytes()
	if err != nil {
		return place.Changes{}, fmt.Errorf("read what has changed in %s: %w", c.at.Dir, err)
	}
	return place.Changes{Files: changes.Paths(), Diff: string(diff)}, nil
}

// IsBack implements [place.Landing].
func (c workingCopy) IsBack(context.Context) (bool, error) {
	if !c.Plain() {
		return false, nil
	}
	changes, err := foldercopy.Compare(c.at.Dir, c.at.Folder)
	return err == nil && changes.Empty(), err
}

// build puts the commits of a copy on their base, in one line unless others can have them already.
func (c workingCopy) build(ctx context.Context, onto place.Onto) error {
	if err := c.goOn(ctx, onto); err != nil {
		return err
	}
	if onto.Published != "" {
		published, err := gitref.Tip(ctx, c.at.Folder, gitbranch.Remote(onto.Published))
		if err != nil {
			return err
		}
		if published != "" {
			return c.grow(ctx, onto, published)
		}
	}
	return c.rebase(ctx, onto)
}

// goOn puts what was not merged with the pull request of the work on its base. It does nothing for
// work whose pull request was not merged.
func (c workingCopy) goOn(ctx context.Context, onto place.Onto) error {
	if onto.Merged == "" {
		return nil
	}
	for _, q := range []struct{ in, commit string }{{onto.Commit, onto.Merged}, {"HEAD", onto.Head}} {
		if has, err := gitbranch.Has(ctx, c.at.Dir, q.in, q.commit); err != nil || !has {
			return err // it was merged into another branch, or the agent has begun anew
		}
	}
	if has, err := gitbranch.Has(ctx, c.at.Dir, "HEAD", onto.Merged); err != nil || has {
		return err // done by an earlier try
	}
	err := gitbranch.Continue(ctx, c.at.Dir, onto.Head, onto.Commit)
	return c.conflict(ctx, err, place.Conflict{With: onto.Commit, Branch: onto.Branch, Merge: true})
}

// grow puts the work on its base when others can have its branch already. The branch keeps its
// commits then, so that no push overwrites one and a review keeps its place. A conflict is told with
// the name of the other side.
func (c workingCopy) grow(ctx context.Context, onto place.Onto, published string) error {
	if onto.Head != "" {
		// An agent that has rewritten its commits means what it has now.
		if err := gitbranch.Supersede(ctx, c.at.Dir, onto.Head, "Replace the earlier commits"); err != nil {
			return err
		}
	}
	fork, err := gitbranch.Fork(ctx, c.at.Dir, "HEAD", published)
	if err != nil {
		return err
	}
	common, err := gitbranch.Has(ctx, c.at.Dir, onto.Commit, fork)
	if err != nil {
		return err
	}
	if common { // nothing of this work: it is left from an earlier attempt at the task
		if err := gitbranch.Supersede(ctx, c.at.Dir, published, "Replace the earlier attempt"); err != nil {
			return err
		}
	} else if err := c.merge(ctx, onto.Published, published); err != nil {
		return err
	}
	return c.merge(ctx, onto.Branch, onto.Commit)
}

// merge brings a commit of the branch with this name into the work.
func (c workingCopy) merge(ctx context.Context, branch, commit string) error {
	err := gitbranch.Merge(ctx, c.at.Dir, commit, "Merge "+branch)
	return c.conflict(ctx, err, place.Conflict{With: commit, Branch: branch, Merge: true})
}

func (c workingCopy) rebase(ctx context.Context, onto place.Onto) error {
	start := ""
	if !onto.All {
		var err error
		if start, err = workcopy.Start(ctx, c.at.Dir); err != nil {
			return err
		}
	}
	from, err := BeginningOf(ctx, c.at.Dir, start, []string{onto.Commit})
	if err != nil {
		return err
	}
	if err := gitbranch.Rebase(ctx, c.at.Dir, onto.Commit, from); err != nil {
		return c.conflict(ctx, err, place.Conflict{With: onto.Commit, Branch: onto.Branch, From: from})
	}
	if start == onto.Commit {
		return nil
	}
	return c.at.Rebased(ctx, onto.Commit)
}

// conflict completes what is told of a conflict. Any other error stays as it is.
func (c workingCopy) conflict(ctx context.Context, err error, of place.Conflict) error {
	conflict, ok := errors.AsType[*gitbranch.Conflict](err)
	if !ok {
		return err
	}
	of.Files = conflict.Files
	fork, err := gitbranch.Fork(ctx, c.at.Dir, "HEAD", of.With)
	if err != nil {
		return err
	}
	if of.From == fork {
		of.From = "" // git finds it by itself
	}
	const most = 20
	if of.Came, err = gitbranch.Subjects(ctx, c.at.Dir, fork, of.With, most); err != nil {
		return err
	}
	if of.Work, err = gitref.Tip(ctx, c.at.Dir, "HEAD"); err != nil {
		return err
	}
	return &of
}
