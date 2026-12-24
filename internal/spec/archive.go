// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrPathTaken is returned by [Relocate] when a file is already at a new path.
var ErrPathTaken = errors.New("a file is already there")

// Archived specs live under a parallel specs/.archive/ tree that mirrors the
// live structure. Every reference (tree keys, depends_on, affects, dispatch
// linkage, the UI) uses the LOGICAL path (specs/local/foo.md); only the bytes
// move to the PHYSICAL path (specs/.archive/local/foo.md). These helpers map
// between the two.

// archiveSegment is the directory under specs/ that holds relocated archived
// specs.
const archiveSegment = ".archive"

const specsPrefix = "specs/"
const archivePrefix = specsPrefix + archiveSegment + "/"

// ArchivePath maps a logical spec path to its physical location under
// specs/.archive/. A path already under .archive/, or not under specs/, is
// returned unchanged.
func ArchivePath(logical string) string {
	if strings.HasPrefix(logical, archivePrefix) {
		return logical
	}
	rest, ok := strings.CutPrefix(logical, specsPrefix)
	if !ok {
		return logical
	}
	return archivePrefix + rest
}

// LogicalPath maps a physical specs/.archive/ path back to its logical path. A
// path not under .archive/ is returned unchanged.
func LogicalPath(physical string) string {
	rest, ok := strings.CutPrefix(physical, archivePrefix)
	if !ok {
		return physical
	}
	return specsPrefix + rest
}

// Relocate moves the spec at from, with everything below the directory that
// belongs to it, to the path to. Both paths are relative to the workspace root.
// It returns the old and the new path of every file it moved, and moves
// nothing when it fails.
func Relocate(root, from, to string) ([]string, error) {
	files := []string{from}
	dir := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(from, ".md")))
	var dirs []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		rel, err := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(rel))
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("list the specs below %s: %w", from, err)
	}

	target := func(file string) string {
		if file == from {
			return to
		}
		return strings.TrimSuffix(to, ".md") + strings.TrimPrefix(file, strings.TrimSuffix(from, ".md"))
	}
	for _, file := range files {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(target(file)))); err == nil {
			return nil, fmt.Errorf("move %s to %s: %w", file, target(file), ErrPathTaken)
		}
	}
	moved := make([]string, 0, 2*len(files))
	for _, file := range files {
		if err := moveFile(root, file, target(file)); err != nil {
			for back := range slices.Chunk(moved, 2) {
				err = errors.Join(err, moveFile(root, back[1], back[0]))
			}
			return nil, err
		}
		moved = append(moved, file, target(file))
	}
	for _, dir := range slices.Backward(dirs) {
		_ = os.Remove(dir) // an empty directory left behind is not a spec
	}
	return moved, nil
}

func moveFile(root, from, to string) error {
	abs := filepath.Join(root, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.Rename(filepath.Join(root, filepath.FromSlash(from)), abs)
}
