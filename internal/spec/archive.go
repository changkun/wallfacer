// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"
)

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

// Archive archives the spec and everything below it that is not archived yet, in
// one commit. mayArchive is asked about each spec first; an error from it, or
// from the lifecycle, leaves everything as it was.
func (f File) Archive(ctx context.Context, mayArchive func(path string, s *Spec) error) error {
	defer rearranging.Lock(f.Folder)()
	files, err := f.files()
	if err != nil {
		return err
	}
	turns := make([]turn, 0, len(files))
	for _, t := range files {
		if !strings.HasSuffix(t.Abs, ".md") {
			continue
		}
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
		turns = append(turns, turn{t, s.Status, StatusArchived, time.Now()})
	}
	changed, err := rearrange(f.Folder, turns, placed(files, ArchivePath))
	if err != nil {
		return err
	}
	subject := archiveSubject(f.Path)
	if below := len(turns) - 1; below > 0 {
		subject = fmt.Sprintf("%s (1 + %d descendants)", subject, below)
	}
	Commit(ctx, f.Folder, subject, changed...)
	return nil
}

// archiveSubject begins the subject of the commit that archives a spec.
// Unarchive looks for it.
func archiveSubject(path string) string { return path + ": archive" }

// Unarchive brings an archived spec back, with everything that was archived with it and is still
// in the archive. Each has the status again that it had before, and keeps what was written in it
// since. Without the commit that archived it, the spec comes back as a draft.
func (f File) Unarchive(ctx context.Context) error {
	defer rearranging.Lock(f.Folder)()
	s, err := f.Read()
	if err != nil {
		return err
	}
	if s.Status != StatusArchived {
		return &StatusError{f.Path, s.Status, StatusDrafted}
	}
	turns, files := f.archivedTogether(ctx)
	if len(turns) == 0 {
		turns = []turn{{f, StatusArchived, StatusDrafted, time.Now()}}
		if files, err = f.files(); err != nil {
			return err
		}
	}
	changed, err := rearrange(f.Folder, turns, placed(files, LogicalPath))
	if err != nil {
		return err
	}
	Commit(ctx, f.Folder, f.Path+": unarchive", changed...)
	return nil
}

// archivedTogether returns the files that the commit that archived the spec brought into the
// archive and that are still there, and what makes the specs among them what they were. It
// returns nothing when git does not know what this spec was.
func (f File) archivedTogether(ctx context.Context) (turns []turn, files []File) {
	sha := f.archiveCommit(ctx)
	if sha == "" {
		return nil, nil
	}
	out, err := cmdexec.Git(f.Folder, "diff-tree", "-r", "-z", "--no-commit-id", "--name-only", "--no-renames",
		"--relative", "--diff-filter=A", sha, "--", archivePrefix).WithContext(ctx).OutputBytes()
	if err != nil {
		slog.Warn("spec: list what was archived; restoring this spec alone", "path", f.Path, "sha", sha, "err", err)
		return nil, nil
	}
	known := false
	for file := range strings.SplitSeq(string(out), "\x00") {
		if file == "" {
			continue // each name ends in a zero
		}
		archived := File{Folder: f.Folder, Path: LogicalPath(file), Abs: filepath.Join(f.Folder, filepath.FromSlash(file))}
		if _, err := os.Lstat(archived.Abs); err != nil {
			continue // condensed, or brought back alone
		}
		files = append(files, archived)
		if back, ok := archived.before(ctx, sha); ok {
			turns = append(turns, back)
			known = known || archived.Path == f.Path
		}
	}
	if !known {
		return nil, nil
	}
	return turns, files
}

// before returns what gives an archived spec the status and the date that it had before the
// commit sha. It is false for a file that is no archived spec now, or was none that git knows.
func (f File) before(ctx context.Context, sha string) (turn, bool) {
	if now, err := f.Read(); err != nil || now.Status != StatusArchived {
		return turn{}, false
	}
	text, err := cmdexec.Git(f.Folder, "show", sha+"^:./"+f.Path).WithContext(ctx).OutputBytes()
	if err != nil {
		return turn{}, false
	}
	was, err := ParseBytes(text, f.Path)
	if err != nil {
		return turn{}, false
	}
	back := turn{f, StatusArchived, was.Status, was.Updated.Time}
	if back.updated.IsZero() {
		back.updated = time.Now()
	}
	return back, true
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
