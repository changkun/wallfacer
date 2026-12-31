// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package workcopy gives a task a copy of a repository to work in.
//
// A copy is a repository of its own that borrows the objects of the person's: git looks
// for what it does not have in theirs. So making one takes no longer than a worktree, and
// nothing else is shared: not the branches, not the stash, not the configuration, not the
// locks. In the person's repository there are only refs below refs/wallfacer/, which keep
// "git gc" from removing what a copy borrows.
//
// The files of a copy and its repository are beside each other. The files can go and are
// written again; the work is in the repository.
package workcopy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Repositories is the name of the folder that has the repositories of the copies beside it.
const Repositories = ".repositories"

// The refs of a copy.
const (
	// startRef is on the commit that the work builds on.
	startRef = "refs/wallfacer/start"
	// workRef is another name of the branch that the work is on. An agent can check out others.
	workRef = "refs/wallfacer/work"
	// savedRef is on a commit with the files that were not committed when they were put away.
	savedRef = "refs/wallfacer/saved"
)

// unfinished is a file in the repository of a copy that is there while its files are written.
const unfinished = "wallfacer-unfinished"

// A Copy is the place of a working copy.
type Copy struct {
	Folder string // of the person, inside a repository
	Dir    string // where the files are
}

// repository is where the commits of the copy are.
func (c Copy) repository() string { return repositoryOf(c.Dir) }

func repositoryOf(dir string) string {
	return filepath.Join(filepath.Dir(dir), Repositories, filepath.Base(dir)+".git")
}

// A State is what is there of a copy.
type State int

// What can be there of a copy.
const (
	Lost     State = iota // nothing that the work could be made from again
	Away                  // the repository; the files are written when they are needed
	Unlinked              // both, but the files do not say which repository they belong to
	Here                  // both
)

// State looks what is there.
func (c Copy) State() State {
	repo := c.repository()
	switch {
	case !there(filepath.Join(repo, "HEAD")):
		return Lost
	case there(filepath.Join(repo, unfinished)), !there(c.Dir):
		return Away
	case !linked(c.Dir, repo):
		return Unlinked
	default:
		return Here
	}
}

// there reports whether a path exists. One that cannot be looked at counts as there, so that
// nobody takes its content for lost.
func there(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// linkTo is what the file .git of a copy holds.
func linkTo(repo string) string { return "gitdir: " + filepath.ToSlash(repo) + "\n" }

// linked reports whether the files in dir belong to a repository. Their link can name it by
// another path to the same folder.
func linked(dir, repo string) bool {
	link, err := wholefile.Read(filepath.Join(dir, ".git"))
	if err != nil || string(link) == linkTo(repo) {
		return err == nil
	}
	to, isLink := strings.CutPrefix(string(link), "gitdir: ")
	to = filepath.FromSlash(strings.TrimSuffix(to, "\n"))
	return isLink && filepath.IsAbs(to) && samePlace(to, repo)
}

// link has the files in dir belong to a repository. What was there in the place of the link
// is kept in the repository's folder: an agent can have made a repository of its own.
func (c Copy) link() error {
	repo, at := c.repository(), filepath.Join(c.Dir, ".git")
	if info, err := os.Lstat(at); err == nil && info.IsDir() {
		aside, err := os.MkdirTemp(repo, "replaced-")
		if err != nil {
			return err
		}
		if err := wholefile.Rename(at, filepath.Join(aside, "git")); err != nil {
			return err
		}
	}
	return replace(at, []byte(linkTo(repo)))
}

// replace writes a file as a whole or not at all, and leaves one that has the content already: a
// git can be reading it, and Windows replaces no file that is open.
func replace(path string, content []byte) error {
	if has, err := wholefile.Read(path); err == nil && bytes.Equal(has, content) {
		return nil
	}
	return wholefile.Write(path, content, 0o644)
}

// At returns the folder in which git reads the commits of the copy at dir: its files, or its
// repository while they are away. For a folder that is no copy it is dir itself.
func At(dir string) string {
	if repo := repositoryOf(dir); !there(filepath.Join(dir, ".git")) && there(filepath.Join(repo, "HEAD")) {
		return repo
	}
	return dir
}

// Make makes a copy whose work begins at a commit of the person's repository, on a branch
// that only the copy has.
func (c Copy) Make(ctx context.Context, branch, commit string) error {
	if err := c.borrow(ctx, branch, commit, commit, nil); err != nil {
		return fmt.Errorf("make a working copy of %s: %w", c.Folder, err)
	}
	return c.write(ctx, "")
}

// Open makes a copy usable again: it writes the files that are not there, and the link to the
// repository where it is missing. It changes nothing in a copy that is in order.
func (c Copy) Open(ctx context.Context) error {
	switch c.State() {
	case Here:
		return nil
	case Unlinked:
		var err error
		if !there(filepath.Join(c.repository(), "index")) { // else git takes all files for new ones
			err = run(ctx, c.repository(), "read-tree", "HEAD")
		}
		if err == nil { // last, because the copy counts as in order with it
			err = c.link()
		}
		if err != nil {
			return fmt.Errorf("the working copy of %s lost its link; its files are in %s: %w", c.Folder, c.Dir, err)
		}
		return nil
	case Away:
		if err := c.Refresh(ctx); err != nil { // it can have been away for long
			return err
		}
		saved, err := gitref.Tip(ctx, c.repository(), savedRef)
		if err != nil {
			return err
		}
		return c.write(ctx, saved)
	default:
		return fmt.Errorf("%w: %s", ErrLost, c.Dir)
	}
}

// Rebuild makes the repository of a copy anew of which only the files are left. The work
// begins where it began before, and all that differs from there is not committed.
func (c Copy) Rebuild(ctx context.Context, branch string) error {
	if !there(c.Dir) {
		return fmt.Errorf("%w: %s", ErrLost, c.Dir)
	}
	start, err := gitref.Tip(ctx, c.Folder, c.kept()+"start")
	if err != nil {
		return err
	}
	if start == "" {
		return fmt.Errorf("%w: %s", ErrLost, c.Dir)
	}
	if err := remove(filepath.Join(c.Dir, ".git")); err != nil {
		return err
	}
	if err := c.borrow(ctx, branch, start, start, nil); err != nil {
		return fmt.Errorf("make the repository of the working copy of %s anew: %w", c.Folder, err)
	}
	return c.Open(ctx)
}

// ErrLost is a copy of which there is nothing left.
var ErrLost = errors.New("the working copy is gone")

// write writes the files of a copy whose repository is there: those of the last commit, and over
// them what is saved in another one, unless that is "". While it does, the repository has a mark:
// whoever finds it takes the files for a part of them, and writes them again.
func (c Copy) write(ctx context.Context, saved string) error {
	repo := c.repository()
	mark := filepath.Join(repo, unfinished)
	if err := os.WriteFile(mark, nil, 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(c.Dir); err != nil {
		return err
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	if err := c.link(); err != nil {
		return err
	}
	// The index says that all files are there, and a note is about those from before.
	for _, stale := range []string{"index", "index.lock", noted} {
		if err := remove(filepath.Join(repo, stale)); err != nil {
			return err
		}
	}
	if err := c.checkOut(ctx, saved); err != nil {
		return errors.Join(fmt.Errorf("write the files of the working copy of %s: %w", c.Folder, err), os.RemoveAll(c.Dir))
	}
	if err := os.Remove(mark); err != nil {
		return err
	}
	if saved == "" {
		return nil
	}
	// From here on the files count.
	return deleteRef(ctx, repo, savedRef)
}

// checkOut writes the last commit, and over it what was not committed and is saved in another.
func (c Copy) checkOut(ctx context.Context, saved string) error {
	// With 0, git writes as many files at a time as there are processors.
	if err := run(ctx, c.Dir, "-c", "checkout.workers=0", "checkout", "-q", "-f"); err != nil || saved == "" {
		return err
	}
	if err := run(ctx, c.Dir, "read-tree", "-m", "-u", "HEAD", saved); err != nil {
		return err
	}
	return run(ctx, c.Dir, "reset", "-q")
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// kept returns the name below which the person's repository has the refs of this copy. The
// name of the folder can have what no ref may have.
func (c Copy) kept() string {
	sum := sha256.Sum256([]byte(filepath.Base(c.Dir)))
	return "refs/wallfacer/" + filepath.Base(filepath.Dir(c.Dir)) + "/" + hex.EncodeToString(sum[:6]) + "/"
}

// Forget takes out of the person's repository all that is there of a copy, or of the worktree
// that a task of an earlier Wallfacer has instead. Its work is then nowhere, unless it was
// delivered: the caller removes the folder of the copy.
func (c Copy) Forget(ctx context.Context, branch string) error {
	refs, err := gitref.Below(ctx, c.Folder, c.kept())
	if err != nil {
		return err
	}
	var gone []string
	for _, ref := range refs {
		gone = append(gone, "delete "+ref.Name)
	}
	if err := updateRefs(ctx, c.Folder, gone); err != nil {
		return err
	}
	if c.State() != Lost {
		return nil // so a branch with this name in the person's repository is not of the task
	}
	return c.forgetWorktree(ctx, branch)
}

// Remove deletes the files of a copy and its repository, and nothing in the person's.
func Remove(dir string) error {
	repo := repositoryOf(dir)
	err := errors.Join(os.RemoveAll(dir), os.RemoveAll(repo))
	_ = os.Remove(filepath.Dir(repo)) // which others can still be in
	return err
}
