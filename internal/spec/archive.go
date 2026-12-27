// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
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

// Is reports whether a path in a folder of the workspace, with slashes, is that of a spec.
func Is(path string) bool {
	return strings.HasPrefix(path, specsPrefix) && strings.EqualFold(filepath.Ext(path), ".md")
}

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

// Archive archives the spec and everything below it that is not archived yet, in
// one commit. mayArchive is asked about each spec first; an error from it, or
// from the lifecycle, leaves everything as it was.
func (f File) Archive(ctx context.Context, mayArchive func(path string, s *Spec) error) error {
	targets, err := f.liveSubtree()
	if err != nil {
		return err
	}
	edits := make([]Edit, 0, len(targets))
	for _, t := range targets {
		s, err := t.Read()
		if err != nil {
			return err
		}
		if s.Status == StatusArchived && t != f {
			continue
		}
		if !StatusMachine.CanTransition(s.Status, StatusArchived) {
			return &StatusError{t.Path, s.Status, StatusArchived}
		}
		if err := mayArchive(t.Path, s); err != nil {
			return err
		}
		edits = append(edits, Edit{Path: t.Abs, Updates: map[string]any{
			"status": string(StatusArchived), "updated": time.Now(),
		}})
	}
	undo, err := UpdateAll(edits)
	if err != nil {
		return err
	}
	moved, err := Relocate(f.Folder, f.Path, ArchivePath(f.Path))
	if err != nil {
		return errors.Join(err, undo())
	}
	subject := archiveSubject(f.Path)
	if below := len(edits) - 1; below > 0 {
		subject = fmt.Sprintf("%s (1 + %d descendants)", subject, below)
	}
	Commit(ctx, f.Folder, subject, moved...)
	return nil
}

// liveSubtree returns the file and the specs in the directory that belongs to it.
func (f File) liveSubtree() ([]File, error) {
	files := []File{f}
	err := filepath.WalkDir(strings.TrimSuffix(f.Abs, ".md"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		below := File{Folder: f.Folder, Abs: path}
		below.Path = LogicalPath(below.rel())
		files = append(files, below)
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return files, nil
}

// archiveSubject begins the subject of the commit that archives a spec.
// Unarchive looks for it.
func archiveSubject(path string) string { return path + ": archive" }

// Unarchive brings an archived spec back. It reverts the commit that archived it,
// which restores everything below it too and the status each had. Without such a
// commit, or when the files have changed since, only this spec comes back, as a
// draft. The error is [gitcommit.ErrEditsStashed] when the spec is back and
// uncommitted edits to it are not.
func (f File) Unarchive(ctx context.Context) error {
	s, err := f.Read()
	if err != nil {
		return err
	}
	if s.Status != StatusArchived {
		return &StatusError{f.Path, s.Status, StatusDrafted}
	}
	if sha := f.archiveCommit(ctx); sha != "" {
		_, err := gitcommit.Revert(ctx, f.Folder, sha, fmt.Sprintf("%s: unarchive\n\nThis reverts commit %s.", f.Path, sha))
		if err == nil || errors.Is(err, gitcommit.ErrEditsStashed) {
			return err
		}
		slog.Warn("spec: revert the archive commit; restoring this spec alone", "path", f.Path, "sha", sha, "err", err)
	}
	undo, err := UpdateAll([]Edit{{Path: f.Abs, Updates: map[string]any{
		"status": string(StatusDrafted), "updated": time.Now(),
	}}})
	if err != nil {
		return err
	}
	changed := []string{f.Path}
	if f.rel() != f.Path {
		if changed, err = Relocate(f.Folder, f.rel(), f.Path); err != nil {
			return errors.Join(err, undo())
		}
	}
	Commit(ctx, f.Folder, f.Path+": unarchive", changed...)
	return nil
}

// archiveCommit returns the last commit that archived the spec, or "".
func (f File) archiveCommit(ctx context.Context) string {
	out, err := cmdexec.Git(f.Folder, "log", "--format=%H", "-1",
		"--grep", "^"+regexp.QuoteMeta(archiveSubject(f.Path)), "--", f.Path).WithContext(ctx).Output()
	if err != nil {
		return "" // the folder is not in a repository
	}
	return strings.TrimSpace(out)
}

func moveFile(root, from, to string) error {
	abs := filepath.Join(root, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.Rename(filepath.Join(root, filepath.FromSlash(from)), abs)
}
