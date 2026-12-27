// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitcommit records changes to chosen files in a repository the user
// is working in at the same time.
//
// Every commit names its files. What the user has staged stays staged, and
// what the user has edited stays edited, unless it is in one of those files.
// Paths are relative to the directory given, use forward slashes, and are
// taken literally. The directory may be below the root of its repository.
package gitcommit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"
)

var (
	// ErrConflict reports that a commit cannot be reverted because its files
	// were changed after it. Nothing was changed.
	ErrConflict = errors.New("the files were changed after the commit")

	// ErrEditsStashed reports that a commit was reverted, and that the user's
	// uncommitted edits to its files no longer fit. They are in the newest
	// entry of the stash.
	ErrEditsStashed = errors.New("uncommitted edits are kept in the stash")
)

var (
	locksMu sync.Mutex
	locks   = map[string]*sync.Mutex{}
)

// lock keeps two commits of this process out of one repository's index at the
// same time. The key is the root, so that directories of one repository share it.
func lock(root string) func() {
	locksMu.Lock()
	mu, ok := locks[root]
	if !ok {
		mu = &sync.Mutex{}
		locks[root] = mu
	}
	locksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// repo is a directory inside a repository.
type repo struct {
	dir    string
	root   string
	prefix string // path from root to dir, empty or ending in a slash
}

// open reports false when dir is not inside a working tree.
func open(ctx context.Context, dir string) (repo, bool) {
	if dir == "" { // git would take the directory of this process
		return repo{}, false
	}
	out, err := cmdexec.Git(dir, "rev-parse", "--show-toplevel", "--show-prefix").WithContext(ctx).OutputBytes()
	if err != nil {
		return repo{}, false
	}
	root, rest, _ := strings.Cut(string(out), "\n")
	prefix, _, _ := strings.Cut(rest, "\n")
	return repo{dir: dir, root: root, prefix: prefix}, true
}

// git runs a git command and puts what it printed into the error.
func (r repo) git(ctx context.Context, args ...string) error {
	out, err := cmdexec.Git(r.dir, append([]string{"--literal-pathspecs"}, args...)...).WithContext(ctx).Combined()
	if err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, out)
	}
	return nil
}

// change is one file that differs from HEAD.
type change struct {
	path      string
	untracked bool
}

func (r repo) changes(ctx context.Context, under []string) ([]change, error) {
	args := append([]string{"--no-optional-locks", "--literal-pathspecs", "status",
		"--porcelain", "-z", "--no-renames", "--untracked-files=all", "--"}, under...)
	out, err := cmdexec.Git(r.dir, args...).WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	var found []change
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) < 4 { // two status letters, a space and a path
			continue
		}
		path, inside := strings.CutPrefix(string(entry[3:]), r.prefix)
		if !inside {
			continue
		}
		found = append(found, change{path: path, untracked: string(entry[:2]) == "??"})
	}
	return found, nil
}

// Changed counts the files of dir that differ from HEAD. Outside a repository there are none.
func Changed(ctx context.Context, dir string) (int, error) {
	r, ok := open(ctx, dir)
	if !ok {
		return 0, nil
	}
	changes, err := r.changes(ctx, []string{"."})
	return len(changes), err
}

func pathsOf(changes []change) []string {
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.path
	}
	return paths
}

// Snapshot is the state of the uncommitted files below a path at one moment.
type Snapshot struct {
	under string
	files map[string][sha256.Size]byte
}

// Take records which files below under differ from HEAD, and their contents.
// Outside a repository the snapshot is empty.
func Take(ctx context.Context, dir, under string) (Snapshot, error) {
	s := Snapshot{under: under, files: map[string][sha256.Size]byte{}}
	r, ok := open(ctx, dir)
	if !ok {
		return s, nil
	}
	changes, err := r.changes(ctx, []string{under})
	if err != nil {
		return s, err
	}
	for _, c := range changes {
		s.files[c.path] = digest(dir, c.path)
	}
	return s, nil
}

// Written returns the files below the snapshot's path that differ from HEAD
// and were written after the snapshot was taken.
func (s Snapshot) Written(ctx context.Context, dir string) ([]string, error) {
	r, ok := open(ctx, dir)
	if !ok {
		return nil, nil
	}
	changes, err := r.changes(ctx, []string{s.under})
	if err != nil {
		return nil, err
	}
	var written []string
	for _, c := range changes {
		if before, dirty := s.files[c.path]; !dirty || before != digest(dir, c.path) {
			written = append(written, c.path)
		}
	}
	return written, nil
}

// digest identifies the content of a file. A deleted file has the zero digest.
func digest(dir, path string) [sha256.Size]byte {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
	if err != nil {
		return [sha256.Size]byte{}
	}
	return sha256.Sum256(data)
}

// Files commits the given files as they are on disk, including deleted ones,
// and returns the ones that had changed. Without a change, and outside a
// repository, it commits nothing. flags are added to git commit.
func Files(ctx context.Context, dir, message string, paths []string, flags ...string) ([]string, error) {
	r, ok := open(ctx, dir)
	if !ok || len(paths) == 0 {
		return nil, nil
	}
	defer lock(r.root)()
	return r.commit(ctx, message, paths, flags)
}

func (r repo) commit(ctx context.Context, message string, paths, flags []string) ([]string, error) {
	changes, err := r.changes(ctx, paths)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	// git commit refuses a path it does not track, so new files are announced
	// first, without their content.
	var added []string
	for _, c := range changes {
		if c.untracked {
			added = append(added, c.path)
		}
	}
	if len(added) > 0 {
		if err := r.git(ctx, append([]string{"add", "--intent-to-add", "--"}, added...)...); err != nil {
			return nil, err
		}
	}
	// The identity of the host is set on the command line because an agent can
	// write another one into the repository's configuration.
	args := append([]string{"-C", r.dir}, gitutil.GlobalIdentityOverrides(ctx)...)
	args = append(args, "--literal-pathspecs", "commit", "--quiet", "-m", message)
	args = append(args, flags...)
	args = append(args, "--")
	changed := pathsOf(changes)
	out, err := cmdexec.New("git", append(args, changed...)...).WithContext(ctx).Combined()
	if err == nil {
		return changed, nil
	}
	err = fmt.Errorf("git commit: %w: %s", err, out)
	if len(added) > 0 {
		forget := append([]string{"rm", "--cached", "--force", "--quiet", "--"}, added...)
		err = errors.Join(err, r.git(context.WithoutCancel(ctx), forget...))
	}
	return nil, err
}

// Revert undoes the commit sha in a new commit and returns the files that
// changed. Uncommitted edits to those files are put back on top. The error is
// ErrConflict when nothing was reverted because the files changed since, and
// ErrEditsStashed when the revert is done but the edits did not fit on it.
//
// It runs to its end even when ctx is cancelled, because half a revert would
// be left in the user's files.
func Revert(ctx context.Context, dir, sha, message string) ([]string, error) {
	ctx = context.WithoutCancel(ctx)
	r, ok := open(ctx, dir)
	if !ok {
		return nil, fmt.Errorf("%s is not inside a repository", dir)
	}
	defer lock(r.root)()

	out, err := cmdexec.Git(dir, "diff-tree", "-r", "-z", "--root", "--no-commit-id", "--name-only",
		"--no-renames", "--relative", sha).WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("git diff-tree %s: %w", sha, err)
	}
	paths := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")

	edited, err := r.changes(ctx, paths)
	if err != nil {
		return nil, err
	}
	if len(edited) > 0 {
		push := append([]string{"stash", "push", "--quiet", "--include-untracked", "--"}, pathsOf(edited)...)
		if err := r.git(ctx, push...); err != nil {
			return nil, err
		}
	}
	reverted, err := r.revert(ctx, sha, message, paths)
	if len(edited) == 0 {
		return reverted, err
	}
	if popErr := r.git(ctx, "stash", "pop", "--quiet"); popErr != nil {
		if err != nil {
			return nil, errors.Join(err, popErr)
		}
		// The files go back to the reverted state. The stash keeps the edits.
		return reverted, errors.Join(ErrEditsStashed, popErr, r.restore(ctx, paths))
	}
	return reverted, err
}

func (r repo) revert(ctx context.Context, sha, message string, paths []string) ([]string, error) {
	if err := r.git(ctx, "revert", "--no-commit", sha); err != nil {
		return nil, errors.Join(ErrConflict, err, r.restore(ctx, paths))
	}
	reverted, err := r.commit(ctx, message, paths, nil)
	if err != nil {
		return nil, errors.Join(err, r.restore(ctx, paths))
	}
	if len(reverted) == 0 { // a later commit already undid the change
		return nil, errors.Join(ErrConflict, r.git(ctx, "revert", "--quit"))
	}
	return reverted, nil
}

// restore puts the given files back to HEAD, in the index and on disk, and
// forgets a revert that was begun.
func (r repo) restore(ctx context.Context, paths []string) error {
	begun := errors.Join(
		r.git(ctx, "revert", "--quit"),
		r.git(ctx, append([]string{"reset", "--quiet", "HEAD", "--"}, paths...)...))
	changes, err := r.changes(ctx, paths)
	if err != nil {
		return errors.Join(begun, err)
	}
	var tracked, untracked []string
	for _, c := range changes {
		if c.untracked {
			untracked = append(untracked, c.path)
		} else {
			tracked = append(tracked, c.path)
		}
	}
	errs := []error{begun}
	if len(tracked) > 0 {
		errs = append(errs, r.git(ctx, append([]string{"restore", "--worktree", "--"}, tracked...)...))
	}
	for _, path := range untracked {
		errs = append(errs, os.Remove(filepath.Join(r.dir, filepath.FromSlash(path))))
	}
	return errors.Join(errs...)
}
