// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// workingCopy is a working copy on this computer: a repository of its own when the folder is in one,
// see [workcopy], and else a copy of its files, see [foldercopy].
type workingCopy struct {
	at        workcopy.Copy
	temporary string // see [computer]
}

// Plain tells from what is beside a copy that it is one of a repository, which can be gone.
func (c workingCopy) Plain() bool {
	return c.at.State() == workcopy.Lost && (foldercopy.Is(c.at.Dir) || !gitref.HasCommit(c.at.Folder))
}

// Stands does not ask whether git reads a copy that has its repository beside it.
func (c workingCopy) Stands(ctx context.Context) place.Standing {
	switch c.at.State() {
	case workcopy.Here:
		return place.InOrder
	case workcopy.Away:
		return place.Away
	case workcopy.Unlinked:
		return place.Damaged
	}
	switch { // it is plain, of an earlier version, or nothing
	case !onDisk(c.at.Dir):
		return place.Missing
	case !gitfolder.IsTop(ctx, c.at.Dir):
		return place.Damaged
	default:
		return place.InOrder
	}
}

func (c workingCopy) Make(ctx context.Context, of place.Origin, commit string) (target string, err error) {
	folder := c.at.Folder
	if c.Plain() || commit == "" && of.From != "" {
		if err = copyFolder(cmp.Or(of.From, folder), c.at.Dir); err != nil {
			err = fmt.Errorf("copy %s: %w", folder, err)
		}
	} else {
		target = of.Target
		if commit == "" {
			if target, err = checkedOut(ctx, folder); err != nil {
				return "", err
			}
			if commit, err = gitref.Tip(ctx, folder, "HEAD"); err != nil {
				return "", err
			}
		}
		err = c.at.Make(ctx, of.Branch, commit)
		if err == nil && of.Begins != "" {
			err = c.at.Rebased(ctx, of.Begins)
		}
	}
	if err == nil {
		return target, nil
	}
	if left := c.Drop(ctx, of.Branch); left != nil {
		logger.Git.Warn("something stays of a working copy that could not be made", "path", c.at.Dir, "error", left)
	}
	return "", err
}

// copyFolder makes a copy that is at dir only when it is complete.
func copyFolder(folder, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	making, err := os.MkdirTemp(filepath.Dir(dir), ".making-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(making) }() // what stays goes with the folder of the task
	next := filepath.Join(making, "copy")
	if err := foldercopy.Make(folder, next); err != nil {
		return err
	}
	return wholefile.Rename(next, dir)
}

// Open looks for the work in this order: in the repository of the copy, on a branch in that of the
// person, where an earlier version had it, and in the files themselves.
func (c workingCopy) Open(ctx context.Context, of place.Origin) error {
	if c.Plain() {
		return c.openPlain(ctx, cmp.Or(of.From, c.at.Folder))
	}
	err := c.at.Open(ctx)
	if errors.Is(err, workcopy.ErrLost) {
		if err = c.adopt(ctx, of); err == nil {
			err = c.at.Open(ctx)
		}
	}
	if errors.Is(err, workcopy.ErrLost) {
		if err = c.at.Rebuild(ctx, of.Branch); err == nil {
			logger.Git.Warn("a working copy lost its repository, which is made again; its commits are changes now", "path", c.at.Dir)
		}
	}
	return orLost(err)
}

// orLost returns the error of [place.Copy] for one of [workcopy].
func orLost(err error) error {
	if errors.Is(err, workcopy.ErrLost) {
		return place.ErrLost
	}
	return err
}

func (c workingCopy) openPlain(ctx context.Context, from string) error {
	folder, dir := c.at.Folder, c.at.Dir
	switch _, err := os.Stat(dir); {
	case os.IsNotExist(err):
		return place.ErrLost
	case err != nil:
		return fmt.Errorf("the copy of %s cannot be read: %w", folder, err)
	case gitfolder.IsTop(ctx, dir):
		return nil
	}
	logger.Git.Warn("the copy of a folder lost its history, which is made again", "folder", folder, "path", dir)
	if err := linkAgain(from, dir); err != nil {
		return fmt.Errorf("the copy of %s lost its history; its files are in %s: %w", from, dir, err)
	}
	return nil
}

// linkAgain gives the copy of a folder a history again without touching its files, so
// that what the work has changed shows up as changes.
func linkAgain(folder, dir string) error {
	donor, err := os.MkdirTemp(filepath.Dir(dir), ".making-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(donor) }() // it holds a second copy at most
	if err := foldercopy.Make(folder, donor); err != nil {
		return err
	}
	link := filepath.Join(dir, ".git")
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return err
	}
	return wholefile.Rename(filepath.Join(donor, ".git"), link)
}

func (c workingCopy) Refresh(ctx context.Context, of place.Origin) error {
	if c.Plain() {
		return workcopy.Unlock(ctx, c.at.Dir)
	}
	if c.at.State() == workcopy.Lost {
		if err := c.adopt(ctx, of); err != nil {
			return orLost(err)
		}
	}
	if err := c.at.Open(ctx); err != nil {
		return orLost(err)
	}
	return c.at.Refresh(ctx)
}

func (c workingCopy) Resume(ctx context.Context) error {
	if c.at.State() == workcopy.Lost {
		return nil
	}
	return errors.Join(c.at.Open(ctx), workcopy.Unlock(ctx, c.at.Dir), gitbranch.Unpark(ctx, c.at.Dir))
}

func (c workingCopy) TakeOver(ctx context.Context, of place.Origin) error {
	if of.Branch == "" || c.at.State() != workcopy.Lost || c.Plain() {
		return nil
	}
	if err := c.adopt(ctx, of); !errors.Is(err, workcopy.ErrLost) {
		return err
	}
	return nil
}

// adopt makes a working copy of the worktree that a task of an earlier version has. It
// returns [workcopy.ErrLost] when there is none.
func (c workingCopy) adopt(ctx context.Context, of place.Origin) error {
	folder, target := c.at.Folder, of.Target
	at, err := gitref.Tip(ctx, folder, gitbranch.Local(of.Branch))
	if err != nil {
		return err
	}
	if at == "" {
		return workcopy.ErrLost
	}
	if target == "" {
		if target, err = checkedOut(ctx, folder); err != nil {
			return err
		}
	}
	tips, err := repository(folder).Target(ctx, target)
	if err != nil {
		return err
	}
	start := at // without a target there is nothing to land on, and nothing to tell apart
	if on := tips.On(shipchoice.LandPush); len(on) > 0 {
		if start, err = gitbranch.Fork(ctx, folder, at, on...); err != nil {
			return err
		}
	}
	return c.at.Adopt(ctx, of.Branch, start)
}

// Drop leaves the room when something else is in it.
func (c workingCopy) Drop(ctx context.Context, branch string) error {
	var problem error
	if hasCopy(c.at.Dir) {
		problem = forget(context.WithoutCancel(ctx), c.at, branch)
	}
	problem = errors.Join(problem, workcopy.Remove(c.at.Dir))
	_ = os.Remove(filepath.Dir(c.at.Dir))
	return problem
}

func (c workingCopy) Deliver(ctx context.Context) (string, error) {
	if c.Plain() {
		return "", nil
	}
	return c.at.Deliver(ctx)
}

func (c workingCopy) Whole(ctx context.Context) error {
	command, err := gitbranch.Unfinished(ctx, c.at.Dir)
	if err != nil {
		return err
	}
	if command != "" {
		return &place.Unfinished{Command: command, Folder: c.at.Folder}
	}
	inside, err := gitbranch.Nested(ctx, c.at.Dir)
	if err != nil {
		return err
	}
	if len(inside) > 0 {
		return &place.Nested{Folder: c.at.Folder, Inside: inside}
	}
	return nil
}
