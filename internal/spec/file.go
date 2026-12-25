// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
)

// An UnreadableError is returned for a spec whose header cannot be read.
type UnreadableError struct {
	Path string
	Err  error
}

func (e *UnreadableError) Error() string { return fmt.Sprintf("read %s: %v", e.Path, e.Err) }
func (e *UnreadableError) Unwrap() error { return e.Err }

// A StatusError is returned for a change of status that the lifecycle of a spec
// does not have.
type StatusError struct {
	Path     string
	From, To Status
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: a spec that is %s cannot become %s", e.Path, e.From, e.To)
}

// A File is a spec of a workspace folder. The methods that change it commit the
// change, when the folder is in a git repository.
type File struct {
	Folder string // the workspace folder
	Path   string // relative to the folder, and the same after the spec is archived
	Abs    string // where the file is now
}

// Find looks for the spec at path, live or archived, in the folders in turn. A
// path that leads out of a folder is not found.
func Find(folders []string, path string) (File, bool) {
	for _, folder := range folders {
		for _, candidate := range slices.Compact([]string{path, ArchivePath(path)}) {
			abs, err := relpath.Join(folder, candidate)
			if err != nil {
				continue
			}
			if info, err := os.Stat(abs); err == nil && !info.IsDir() {
				return File{Folder: folder, Path: path, Abs: abs}, true
			}
		}
	}
	return File{}, false
}

// Read parses the file.
func (f File) Read() (*Spec, error) {
	s, err := ParseFile(f.Abs)
	if err != nil {
		return nil, &UnreadableError{f.Path, err}
	}
	return s, nil
}

// SetStatus gives the spec another status. from lists the statuses this is
// allowed from; without it, the lifecycle decides.
func (f File) SetStatus(ctx context.Context, to Status, from ...Status) error {
	s, err := f.Read()
	if err != nil {
		return err
	}
	if !StatusMachine.CanTransition(s.Status, to) || (len(from) > 0 && !slices.Contains(from, s.Status)) {
		return &StatusError{f.Path, s.Status, to}
	}
	return f.change(ctx, "mark "+string(to), map[string]any{"status": string(to)})
}

// ConfirmCurrent records that the spec was looked at today and still holds. It
// returns the status, which stays.
func (f File) ConfirmCurrent(ctx context.Context) (Status, error) {
	s, err := f.Read()
	if err != nil {
		return "", err
	}
	return s.Status, f.change(ctx, "dismiss stale candidate", nil)
}

// CompleteUnchecked ends the test of a spec without a verdict on what was built,
// and says so in its outcome.
func (f File) CompleteUnchecked(ctx context.Context) error {
	s, err := f.Read()
	if err != nil {
		return err
	}
	if s.Status != StatusTesting {
		return &StatusError{f.Path, s.Status, StatusComplete}
	}
	if err := UpdateFrontmatter(f.Abs, map[string]any{
		"status":                string(StatusComplete),
		"implementation_commit": nil,
		"testing_pending":       nil,
		"updated":               time.Now(),
	}); err != nil {
		return err
	}
	if err := SetOutcome(f.Abs, "**Drift: skipped** (override)\n\nMarked complete without a drift check."); err != nil {
		slog.Warn("spec: write the outcome", "path", f.Path, "err", err)
	}
	f.Commit(ctx, "mark complete (drift check skipped)")
	return nil
}

// Adopt gives a plain document the header of a drafted spec.
func (f File) Adopt(ctx context.Context) error {
	if err := InjectFrontmatter(f.Abs, ScaffoldOptions{}); err != nil {
		return err
	}
	f.Commit(ctx, "adopt spec frontmatter")
	return nil
}

// change sets fields of the header and the date of the last update, and commits.
func (f File) change(ctx context.Context, what string, fields map[string]any) error {
	updates := map[string]any{"updated": time.Now()}
	maps.Copy(updates, fields)
	if err := UpdateFrontmatter(f.Abs, updates); err != nil {
		return err
	}
	f.Commit(ctx, what)
	return nil
}

// Commit commits the file as it is. what says what was done to the spec.
func (f File) Commit(ctx context.Context, what string) {
	Commit(ctx, f.Folder, f.Path+": "+what, f.rel())
}

// rel is where the file is now, relative to its folder.
func (f File) rel() string {
	rel, err := filepath.Rel(f.Folder, f.Abs)
	if err != nil {
		return f.Path
	}
	return filepath.ToSlash(rel)
}

// Commit commits the given files of the workspace folder, so that a change to a
// spec is recorded in git. A failure is logged, because the specs already say
// what was asked for.
func Commit(ctx context.Context, folder, subject string, paths ...string) {
	if _, err := gitcommit.Files(ctx, folder, subject, paths); err != nil {
		slog.Warn("commit spec change", "workspace", folder, "subject", subject, "err", err)
	}
}

// CommitAll commits the files in one commit for each folder. verb says what was
// done to them.
func CommitAll(ctx context.Context, files []File, verb string) {
	byFolder := map[string][]File{}
	for _, f := range files {
		byFolder[f.Folder] = append(byFolder[f.Folder], f)
	}
	for folder, files := range byFolder {
		if len(files) == 1 {
			files[0].Commit(ctx, verb)
			continue
		}
		paths := make([]string, 0, len(files))
		for _, f := range files {
			paths = append(paths, f.rel())
		}
		Commit(ctx, folder, fmt.Sprintf("specs: %s %d specs", verb, len(files)), paths...)
	}
}
