// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

func (w work) CopyWith(folder string) string {
	copies := w.task.WorktreePaths
	if dir := copies[folder]; dir != "" {
		return dir
	}
	top := topOf(folder)
	for other, dir := range copies {
		if topOf(other) == top {
			return dir
		}
	}
	return ""
}

// here returns the working copies whose files are on the disk, in the order of their folders.
func (w work) here() []workcopy.Copy {
	var here []workcopy.Copy
	for _, folder := range slices.Sorted(maps.Keys(w.task.WorktreePaths)) {
		if dir := w.task.WorktreePaths[folder]; onDisk(dir) {
			here = append(here, workcopy.Copy{Folder: folder, Dir: dir})
		}
	}
	return here
}

// Unsaved looks at every copy, also at one that is in the room of the task and not where the task has
// it.
func (w work) Unsaved(ctx context.Context) error {
	for _, folder := range slices.Sorted(maps.Keys(w.task.WorktreePaths)) {
		if err := w.unsavedIn(ctx, folder); err != nil {
			return err
		}
	}
	return nil
}

func (w work) unsavedIn(ctx context.Context, folder string) error {
	c := workcopy.Copy{Folder: folder, Dir: w.task.WorktreePaths[folder]}
	switch c.State() {
	case workcopy.Here, workcopy.Unlinked:
		if err := uncommitted(ctx, c); err != nil {
			return err
		}
	case workcopy.Away: // what was not committed is a commit then
	default:
		switch {
		case foldercopy.Is(c.Dir):
			return w.notCopiedBack(ctx, c)
		case onDisk(c.Dir):
			return fmt.Errorf("the worktree of %s is of an earlier version and could not be taken over", folder)
		case computer{rooms: w.rooms}.Has(w.task.ID.String(), map[string]string{folder: c.Dir}):
			return fmt.Errorf("the working copy of %s is not at %s, where the task has it", folder, c.Dir)
		}
		return nil
	}
	head, err := c.Content(ctx)
	if err != nil {
		return err
	}
	if known, err := gitref.Tip(ctx, folder, head); err != nil {
		return err
	} else if known != "" {
		alone, err := gitbranch.Alone(ctx, folder, head)
		if err != nil || alone == 0 {
			return err
		}
	}
	return fmt.Errorf("no branch of %s has the commit %s", folder, head)
}

// uncommitted returns an error for a copy with changes that are in no commit, and for one of which git
// cannot tell: it answers for the nearest repository above a folder that has lost its own.
func uncommitted(ctx context.Context, c workcopy.Copy) error {
	if !gitfolder.IsTop(ctx, c.Dir) {
		return fmt.Errorf("the worktree of %s is no longer linked to its repository: %s", c.Folder, c.Dir)
	}
	changed, err := gitchanges.Any(ctx, c.Dir)
	if err != nil {
		return fmt.Errorf("git status in %s: %w", c.Folder, err)
	}
	if changed {
		return fmt.Errorf("the worktree of %s has uncommitted changes", c.Folder)
	}
	return nil
}

// notCopiedBack returns an error when a plain copy has something that its folder did not get.
func (w work) notCopiedBack(ctx context.Context, c workcopy.Copy) error {
	if err := uncommitted(ctx, c); err != nil {
		return err
	}
	head, err := gitref.Tip(ctx, c.Dir, "HEAD")
	if err == nil && head == "" {
		err = errors.New("it has none")
	}
	if err != nil {
		return fmt.Errorf("read the commit of the copy of %s: %w", c.Folder, err)
	}
	if head != w.task.CommitHashes[c.Folder] {
		return fmt.Errorf("the changes to the copy of %s were not copied back", c.Folder)
	}
	return nil
}

func (w work) CanGo() bool {
	return slices.ContainsFunc(w.here(), func(c workcopy.Copy) bool { return !foldercopy.Is(c.Dir) })
}

func (w work) OnlyHere(ctx context.Context) (map[string][]string, error) {
	all := map[string][]string{}
	for _, c := range w.here() {
		if foldercopy.Is(c.Dir) {
			return nil, place.ErrFilesOnlyHere
		}
		if c.State() == workcopy.Away {
			continue // nobody has worked in the files that were written
		}
		only, err := c.OnlyHere(ctx)
		if err != nil {
			return nil, fmt.Errorf("look for files that are only in the working copy of %s: %w", c.Folder, err)
		}
		if len(only) > 0 {
			all[c.Folder] = only
		}
	}
	return all, nil
}

// PutAway leaves the repositories of the copies, which have what was not committed as well.
func (w work) PutAway(ctx context.Context) (place.Leftover, error) {
	here := w.here()
	for _, c := range here {
		if foldercopy.Is(c.Dir) || !gitref.HasCommit(c.Folder) {
			return "", place.ErrFilesOnlyHere
		}
		if c.State() == workcopy.Away {
			continue // not all of its files were written, and its repository has the rest
		}
		if err := (workingCopy{at: c}).Whole(ctx); err != nil {
			return "", err
		}
	}
	if len(here) == 0 {
		return "", nil
	}
	aside, err := os.MkdirTemp(w.rooms, removedPrefix)
	if err != nil {
		return "", err
	}
	for _, c := range here {
		if err := c.PutAway(ctx, aside); err != nil {
			return place.Leftover(aside), err
		}
	}
	return place.Leftover(aside), nil
}
