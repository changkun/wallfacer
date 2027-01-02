// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/place"
)

// files returns the spec and every file below the directory that belongs to it.
func (f File) files() ([]File, error) {
	files := []File{f}
	err := place.Walk(f.held(), strings.TrimSuffix(f.InGit(f.at()), ".md"), func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		at := f.addressInGit(file)
		files = append(files, File{Place: f.Place, Path: LogicalPath(at), Abs: f.File(at)})
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("list the files below %s: %w", f.Path, err)
	}
	return files, nil
}

// placed maps where the files are to where they go, without those that stay.
func placed(files []File, place func(string) string) map[string]string {
	moved := make(map[string]string, len(files))
	for _, f := range files {
		if from, to := f.at(), place(f.at()); from != to {
			moved[from] = to
		}
	}
	return moved
}

// inverse maps where files went to where they were.
func inverse(moved map[string]string) map[string]string {
	back := make(map[string]string, len(moved))
	for from, to := range moved {
		back[to] = from
	}
	return back
}

// moveFiles moves the files of a place, or none of them when it fails. The directories that
// are empty afterwards go too.
func moveFiles(p Place, moved map[string]string) error {
	inGit := make(map[string]string, len(moved))
	for from, to := range moved {
		inGit[p.InGit(from)] = p.InGit(to)
	}
	err := p.held().Move(inGit)
	if taken, ok := errors.AsType[*place.Taken](err); ok {
		return fmt.Errorf("move %s to %s: %w", p.addressInGit(taken.From), p.addressInGit(taken.To), taken)
	}
	if err != nil {
		return err
	}
	_ = p.held().Remove(p.above(slices.Collect(maps.Keys(moved)))...) // an empty directory is no spec
	return nil
}

// above returns the directories below specs/ that files are in, each before the one that it is in, as
// paths in [Place.Versioned]. A link to a directory is none: taken away, all other files in there would
// be gone from the specs.
func (p Place) above(files []string) []string {
	dirs := map[string]bool{}
	for _, file := range files {
		for dir := path.Dir(file); strings.HasPrefix(dir, specsPrefix); dir = path.Dir(dir) {
			if info, err := p.held().Lstat(p.InGit(dir)); err == nil && info.IsDir() {
				dirs[p.InGit(dir)] = true
			}
		}
	}
	return slices.SortedFunc(maps.Keys(dirs), func(a, b string) int { return cmp.Compare(len(b), len(a)) })
}
