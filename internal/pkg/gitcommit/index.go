// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitcommit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// index is a file with the state of every path, which git calls the index. A commit is made
// from one of its own, so that the index of the user is changed only when the commit is there,
// and keeps what else is staged.
type index struct {
	repo
	file     string
	settings []string // of git, for the commands on this index, as -c takes them
}

// git runs a git command on this index and returns what it printed. What git said about a
// failure is in the error.
func (x index) git(ctx context.Context, stdin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", slices.Concat([]string{"-C", x.dir, "--literal-pathspecs"}, x.settings, args)...)
	cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+x.file)
	cmd.Stdin = strings.NewReader(stdin)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, bytes.TrimSpace(said.Bytes()))
	}
	return out.Bytes(), nil
}

// copyOfIndex copies the index of the user into a file.
func (r repo) copyOfIndex(file string) (index, error) {
	err := gittree.CopyIndex(r.index(), file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // nothing was ever added
		return index{}, fmt.Errorf("copy the index: %w", err)
	}
	return index{repo: r, file: file}, nil
}

// indexes returns the index that is to be committed, which is that of the last commit, and the
// next one of the user, which has what is staged. Where nothing is, both are one.
func (r repo) indexes(ctx context.Context, folder string) (committed, next index, err error) {
	next, err = r.copyOfIndex(filepath.Join(folder, "next"))
	if err != nil {
		return index{}, index{}, err
	}
	if staged, err := next.hasStaged(ctx); err != nil || !staged {
		return next, next, err
	}
	committed, err = r.copyOfIndex(filepath.Join(folder, "committed"))
	if err == nil {
		err = committed.toHead(ctx)
	}
	return committed, next, err
}

// hasStaged reports whether the index differs from the last commit anywhere in the repository,
// whatever the settings leave out of what git shows.
func (x index) hasStaged(ctx context.Context) (bool, error) {
	_, err := x.git(ctx, "", "diff", "--cached", "--quiet", "--no-relative", "--ignore-submodules=none")
	if gitrun.SaidNo(ctx, err) {
		return true, nil
	}
	return false, err
}

// toHead makes the index that of the last commit.
func (x index) toHead(ctx context.Context) error {
	head, err := gitref.Tip(ctx, x.gitDir, "HEAD")
	if err != nil {
		return err
	}
	if head == "" { // the first commit is still to come
		_, err := x.git(ctx, "", "read-tree", "--empty")
		return err
	}
	// Unlike a new index, it keeps what is known of the files, and git does not read all of them.
	_, err = x.git(ctx, "", "read-tree", "--reset", "HEAD")
	return err
}

// take takes the files as they are on disk. One that is not there goes out of the index.
func (x index) take(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := x.git(ctx, strings.Join(paths, "\x00"), "update-index", "--add", "--remove", "--replace", "-z", "--stdin")
	return err
}

// staged returns the paths in which the index differs from the last commit.
func (x index) staged(ctx context.Context) ([]string, error) {
	out, err := x.git(ctx, "", "diff", "--cached", "--name-only", "-z", "--no-renames", "--relative")
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
}

// lockIndex keeps every git out of the index of the user, as git does while it commits.
func (r repo) lockIndex() (unlock func(), err error) {
	lock := r.index() + ".lock"
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return nil, fmt.Errorf("lock the index: %w", err)
	}
	_ = f.Close()                              // nothing was written to it
	return func() { _ = os.Remove(lock) }, nil // the next git names the file and says what to do
}

// refresh puts the times of the files into the index. Without those that an edit has changed, git
// reads them once more, so it does no harm when this fails.
func (x index) refresh(ctx context.Context) {
	_, _ = x.git(ctx, "", "update-index", "-q", "--refresh")
}

// replaceIndex gives the user another index. The caller holds the lock of it.
func (r repo) replaceIndex(next index) error {
	info, err := os.Stat(next.file)
	if errors.Is(err, fs.ErrNotExist) { // the user has none, and there is nothing to put in it
		return nil
	}
	if err != nil {
		return err
	}
	content, err := os.ReadFile(next.file)
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if old, err := os.Stat(r.index()); err == nil {
		mode = old.Mode()
	}
	if err := wholefile.Write(r.index(), content, mode); err != nil {
		return err
	}
	return os.Chtimes(r.index(), info.ModTime(), info.ModTime()) // see gittree.CopyIndex
}

// index is the file with the index of the user.
func (r repo) index() string { return filepath.Join(r.gitDir, "index") }
