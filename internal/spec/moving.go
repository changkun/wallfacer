// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// errPathTaken is returned when a file is already where another one should go.
var errPathTaken = errors.New("a file is already there")

// files returns the spec and every file below the directory that belongs to it.
func (f File) files() ([]File, error) {
	files := []File{f}
	err := filepath.WalkDir(strings.TrimSuffix(f.Abs, ".md"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		below := File{Folder: f.Folder, Abs: path}
		below.Path = LogicalPath(below.rel())
		files = append(files, below)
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
		if from, to := f.rel(), place(f.rel()); from != to {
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

// moveFiles moves the files of a folder, or none of them when it fails. The directories that
// are empty afterwards go too.
func moveFiles(folder string, moved map[string]string) error {
	for from, to := range moved {
		if _, err := os.Lstat(filepath.Join(folder, filepath.FromSlash(to))); err == nil {
			return fmt.Errorf("move %s to %s: %w", from, to, errPathTaken)
		}
	}
	var done []string
	for from, to := range moved {
		if err := moveFile(folder, from, to); err != nil {
			for _, back := range done {
				err = errors.Join(err, moveFile(folder, moved[back], back))
			}
			return err
		}
		done = append(done, from)
	}
	for _, from := range done {
		removeEmpty(folder, from)
	}
	return nil
}

func moveFile(folder, from, to string) error {
	abs := filepath.Join(folder, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.Rename(filepath.Join(folder, filepath.FromSlash(from)), abs)
}

// removeEmpty removes the directories below specs/ that a file has left empty. One that is not
// empty, or that cannot be removed, is no spec and stays.
func removeEmpty(folder, file string) {
	for dir := path.Dir(file); strings.HasPrefix(dir, specsPrefix); dir = path.Dir(dir) {
		if os.Remove(filepath.Join(folder, filepath.FromSlash(dir))) != nil {
			return
		}
	}
}
