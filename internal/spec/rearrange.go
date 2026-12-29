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
	"time"

	"latere.ai/x/wallfacer/internal/pkg/keylock"
)

// rearranging keeps two changes to the places of specs out of one folder at the same time.
var rearranging keylock.Locks[string]

// errPathTaken is returned when a file is already where another one should go.
var errPathTaken = errors.New("a file is already there")

// A turn takes a spec from one status to another, as of a date.
type turn struct {
	File
	from, to Status
	updated  time.Time
}

// rearrange gives specs another status and files another place, which moved has for each. The
// links between the specs and the rows of the roadmap follow. It returns every path that is different
// afterwards, and changes nothing when it fails.
func rearrange(folder string, turns []turn, moved map[string]string) ([]string, error) {
	var changed []string
	edits := make([]Edit, 0, len(turns))
	for _, t := range turns {
		changed = append(changed, t.rel())
		edits = append(edits, Edit{Path: t.Abs, Updates: map[string]any{"status": string(t.to), "updated": t.updated}})
	}
	undo, err := UpdateAll(edits)
	if err != nil {
		return nil, err
	}
	if err := moveFiles(folder, moved); err != nil {
		return nil, errors.Join(err, undo())
	}
	l := links{folder: folder, moved: moved, before: inverse(moved)}
	rewritten, err := rewriteTexts(folder, func(text, file string) string {
		text = l.in(text, file)
		if file == roadmap {
			text = restateRows(text, turns)
		}
		return text
	})
	if err != nil {
		return nil, errors.Join(err, moveFiles(folder, inverse(moved)), undo())
	}
	changed = append(changed, rewritten...)
	for from, to := range moved {
		changed = append(changed, from, to)
	}
	return changed, nil
}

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
