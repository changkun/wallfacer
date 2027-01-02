// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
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

func (w work) CanGo() bool {
	return slices.ContainsFunc(w.here(), func(c workcopy.Copy) bool { return !foldercopy.Is(c.Dir) })
}

func (w work) OnlyHere(ctx context.Context) (map[string][]string, error) {
	all := map[string][]string{}
	for _, c := range w.here() {
		if foldercopy.Is(c.Dir) {
			return nil, place.ErrFilesOnlyHere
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
		if err := (workingCopy{c}).Whole(ctx); err != nil {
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
