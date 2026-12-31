// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitcommit records changes to chosen files in a repository the user
// is working in at the same time.
//
// Every commit names its files. What the user has staged stays staged, and
// what the user has edited stays edited, unless it is in one of those files. A
// commit can also hold an [Edit], which leaves out what the user has changed in
// the same files. Paths are relative to the directory given, use forward
// slashes, and are taken literally. The directory may be below the root of its
// repository.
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

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/keylock"
	"latere.ai/x/wallfacer/internal/workcopy"
)

var (
	// ErrConflict reports that a commit cannot be reverted because its files
	// were changed after it. Nothing was changed.
	ErrConflict = errors.New("the files were changed after the commit")

	// ErrEditsStashed reports that a commit was reverted, and that the user's
	// uncommitted edits to its files no longer fit. They are in the newest
	// entry of the stash.
	ErrEditsStashed = errors.New("uncommitted edits are kept in the stash")

	errUnfinished = errors.New("a merge or a cherry-pick is not finished")
)

// locks keep two commits of this process out of one repository's index at the
// same time. The key is where git keeps the repository, so that directories of one share it.
var locks keylock.Locks[string]

// repo is a directory inside a repository.
type repo struct {
	dir    string
	prefix string // path from the top of the repository to dir, empty or ending in a slash
	gitDir string // where git keeps what belongs to this working tree
}

// open reports false when dir is not inside a working tree.
func open(ctx context.Context, dir string) (repo, bool) {
	if dir == "" || gitfolder.InNone(dir) { // for an empty name, git would take the directory of this process
		return repo{}, false
	}
	if at, ok := gitfolder.Top(dir); ok {
		return repo{dir: dir, gitDir: at.Own}, true
	}
	// The first answer is only for the error where a repository has no files.
	out, err := cmdexec.Git(dir, "rev-parse", "--show-toplevel", "--show-prefix", "--absolute-git-dir").WithContext(ctx).OutputBytes()
	if err != nil {
		return repo{}, false
	}
	lines := strings.Split(string(out), "\n")
	return repo{dir: dir, prefix: lines[1], gitDir: filepath.FromSlash(lines[2])}, true
}

// lock keeps other commits of this process out of the repository, whichever way its folder is written.
func (r repo) lock() (unlock func()) {
	key, err := filepath.EvalSymlinks(r.gitDir)
	if err != nil {
		key = r.gitDir
	}
	return locks.Lock(key)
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

// Uncommitted returns the ones of the given files that [Files] would commit: those that have
// changed, without the ones that git ignores.
func Uncommitted(ctx context.Context, dir string, paths []string) ([]string, error) {
	r, ok := open(ctx, dir)
	if !ok || len(paths) == 0 {
		return nil, nil
	}
	changes, err := r.changes(ctx, paths)
	return pathsOf(changes), err
}

// Files commits the given files as they are on disk, including deleted ones,
// and returns the ones that had changed. Without a change, and outside a
// repository, it commits nothing. The commit is from the person who works in dir.
// flags are added to git commit.
func Files(ctx context.Context, dir, message string, paths []string, flags ...string) ([]string, error) {
	return FilesAndEdit(ctx, dir, workcopy.PersonOf(ctx, dir), message, paths, Edit{}, flags...)
}

// FilesAndEdit commits the given files as they are on disk, as [Files] does, and
// makes the edit to the others as they are in the last commit. What is staged
// stays staged, with the edit in it. A file that is not in the last commit is
// not in the new one either, unless it is one of the given files. The commit is from
// by, whom a caller that commits the work of an agent has asked for before that
// began.
func FilesAndEdit(ctx context.Context, dir string, by workcopy.Person, message string, paths []string, edit Edit, flags ...string) ([]string, error) {
	r, ok := open(ctx, dir)
	if !ok || len(paths)+len(edit.Paths) == 0 {
		return nil, nil
	}
	defer r.lock()()
	return r.commit(ctx, by, message, paths, edit, flags)
}

func (r repo) commit(ctx context.Context, by workcopy.Person, message string, paths []string, edit Edit, flags []string) ([]string, error) {
	var files []string
	if len(paths) > 0 { // without a path, git names all that have changed
		changes, err := r.changes(ctx, paths)
		if err != nil {
			return nil, err
		}
		files = pathsOf(changes)
	}
	if len(files)+len(edit.Paths) == 0 {
		return nil, nil
	}
	if err := r.checkNoMerge(); err != nil {
		return nil, err
	}
	unlock, err := r.lockIndex()
	if err != nil {
		return nil, err
	}
	defer unlock()
	tmp, err := r.emptyFolder()
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // what stays goes with the next commit

	// Both have the change. The edit comes first, because a file that is taken from the disk has it
	// already, and an edit can depend on what a text was before.
	committed, next, err := r.indexes(ctx, tmp)
	if err != nil {
		return nil, err
	}
	apart := committed.file != next.file
	all := []index{committed}
	if apart {
		all = append(all, next)
	}
	for _, x := range all {
		if err := errors.Join(x.make(ctx, edit), x.take(ctx, files)); err != nil {
			return nil, err
		}
	}
	changed, err := committed.staged(ctx)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 && len(edit.Paths) == 0 {
		return nil, nil
	}
	if len(changed) == 0 { // the edit is to files that the user has staged and not committed yet
		next.refresh(ctx)
		return nil, r.replaceIndex(next)
	}
	committed.settings = by.Options()
	if _, err := committed.git(ctx, "", append([]string{"commit", "--quiet", "-m", message}, flags...)...); err != nil {
		return nil, err
	}
	if apart { // git has done it for the one that it has committed
		next.refresh(ctx)
	}
	if err := r.replaceIndex(next); err != nil {
		return changed, fmt.Errorf("the commit is made, but the index does not have it: %w", err)
	}
	return changed, nil
}

// emptyFolder makes a folder for the indexes of a commit. When this program is killed, nobody would
// ever delete it among those of the system. Here git does not look at it, and the next commit
// removes it: the caller holds the lock of the index, so no other one is using it.
func (r repo) emptyFolder() (string, error) {
	folder := filepath.Join(r.gitDir, "wallfacer-commit")
	if err := os.RemoveAll(folder); err != nil {
		return "", fmt.Errorf("remove what a commit has left: %w", err)
	}
	return folder, os.Mkdir(folder, 0o700)
}

// checkNoMerge fails while the user merges or picks a commit. A commit would end that, with
// other files than the user has chosen.
func (r repo) checkNoMerge() error {
	for _, begun := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD"} {
		if _, err := os.Stat(filepath.Join(r.gitDir, begun)); err == nil {
			return fmt.Errorf("%s: %w", begun, errUnfinished)
		}
	}
	return nil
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
	defer r.lock()()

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
	reverted, err := r.commit(ctx, workcopy.PersonOf(ctx, r.dir), message, paths, Edit{}, nil)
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
