// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Deliver brings the last commit of a copy, with all that it is made on, into the repository
// of the person's folder, and returns it. No ref is on it there: the caller sets one, or
// pushes it.
func (c Copy) Deliver(ctx context.Context) (string, error) {
	head, err := c.Head(ctx)
	if err == nil {
		err = c.deliver(context.WithoutCancel(ctx), head)
	}
	if err != nil {
		return "", fmt.Errorf("bring the work into %s: %w", c.Folder, err)
	}
	return head, nil
}

// deliver brings a commit of a copy into the person's repository. It takes two starts of git, where
// a fetch takes a shell and six.
func (c Copy) deliver(ctx context.Context, commit string) error {
	known, err := c.known(ctx)
	if err != nil || known[commit] {
		return err
	}
	since := commit + "\n"
	if len(known) > 0 {
		since += "^" + strings.Join(slices.Sorted(maps.Keys(known)), "\n^") + "\n"
	}
	if err := c.hasBeginning(ctx, since); err != nil {
		return err
	}
	pack, err := os.CreateTemp(c.repository(), "wallfacer-pack-")
	if err != nil {
		return err
	}
	defer func() { _, _ = pack.Close(), os.Remove(pack.Name()) }() // else it goes with the copy
	if err := c.pack(ctx, pack, since); err != nil {
		return err
	}
	return unpack(ctx, c.Folder, pack)
}

// pack writes some commits into a file, with all that is new in them.
func (c Copy) pack(ctx context.Context, into *os.File, commits string) error {
	cmd := exec.CommandContext(ctx, "git", "pack-objects", "-q", "--revs", "--thin", "--stdout")
	cmd.Dir = c.repository()
	return finish(ctx, cmd, strings.NewReader(commits), into)
}

// unpack puts the objects of a pack into a repository: each into a file, or all in one when they are
// so many that git would do so.
func unpack(ctx context.Context, dir string, pack *os.File) error {
	const many = 100
	header := make([]byte, 12) // the last four bytes are how many there are
	if _, err := pack.ReadAt(header, 0); err != nil {
		return err
	}
	if _, err := pack.Seek(0, io.SeekStart); err != nil {
		return err
	}
	args := []string{"unpack-objects", "-q"}
	if binary.BigEndian.Uint32(header[8:]) >= many {
		args = []string{"index-pack", "--stdin", "--fix-thin"}
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	return finish(ctx, cmd, pack, nil)
}

// known returns the objects that both repositories are known to have with all that they are made
// on. A ref that only the copy has says nothing about the person's repository, and one that only
// that has can be of an object that is damaged.
func (c Copy) known(ctx context.Context) (map[string]bool, error) {
	theirs, err := refsOf(ctx, c.Folder, append([]string{c.kept()}, mirrored...)...)
	if err != nil {
		return nil, err
	}
	ours, err := refsOf(ctx, c.repository(), append([]string{startRef}, mirrored...)...)
	if err != nil {
		return nil, err
	}
	known, has := ours.objects(), theirs.objects()
	maps.DeleteFunc(known, func(object string, _ bool) bool { return !has[object] })
	return known, nil
}

// errNoBeginning is work that the person's repository could not read, because an agent has merged
// what it had fetched with a limit.
var errNoBeginning = errors.New("the work has commits that were fetched without those before them; git fetch --unshallow in the working copy brings them")

// hasBeginning returns errNoBeginning when the history of some commits ends in the copy where that of
// the person's repository does not.
func (c Copy) hasBeginning(ctx context.Context, commits string) error {
	ends, err := endsOf(c.repository())
	if err != nil || len(ends) == 0 {
		return err
	}
	at, err := gitfolder.Of(ctx, c.Folder)
	if err != nil {
		return err
	}
	theirs, err := endsOf(at.Common)
	maps.DeleteFunc(ends, func(commit string, _ bool) bool { return theirs[commit] })
	if err != nil || len(ends) == 0 {
		return err
	}
	brought, err := git(ctx, c.repository(), commits, "rev-list", "--stdin")
	if err != nil {
		return err
	}
	for commit := range strings.FieldsSeq(string(brought)) {
		if ends[commit] {
			return errNoBeginning
		}
	}
	return nil
}

// Head returns the last commit of a copy, whether or not its files are there.
func (c Copy) Head(ctx context.Context) (string, error) {
	return gitref.Tip(ctx, c.repository(), "HEAD")
}

// Content returns the commit with all that is in a copy whose files are away. It is not the
// last one of the work when something was not committed.
func (c Copy) Content(ctx context.Context) (string, error) {
	if saved, err := gitref.Tip(ctx, c.repository(), savedRef); err != nil || saved != "" {
		return saved, err
	}
	return c.Head(ctx)
}

// Save makes a commit of what is not committed in a copy, beside its branch. After that the
// files can go. What git ignores is not in it.
func (c Copy) Save(ctx context.Context) error {
	repo := c.repository()
	tree, err := gittree.Of(ctx, c.Dir)
	if err != nil {
		return err
	}
	committed, err := output(ctx, repo, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	if tree == committed {
		return deleteRef(ctx, repo, savedRef)
	}
	commit, err := output(ctx, repo, "-c", "user.name=Wallfacer", "-c", "user.email=wallfacer@local",
		"commit-tree", tree, "-p", "HEAD", "-m", "wallfacer: not committed yet")
	if err != nil {
		return err
	}
	return setRef(ctx, repo, savedRef, commit)
}

// PutAway saves a copy and moves its files into the folder aside, for the caller to delete.
// The copy is as it was when this fails.
func (c Copy) PutAway(ctx context.Context, aside string) error {
	if err := c.Save(ctx); err != nil {
		return fmt.Errorf("save the working copy of %s: %w", c.Folder, err)
	}
	if err := wholefile.Rename(c.Dir, filepath.Join(aside, filepath.Base(c.Dir))); err != nil {
		return fmt.Errorf("move the files of the working copy of %s aside: %w", c.Folder, err)
	}
	return nil
}

// Forward brings a copy to a commit that builds on its last one and that the repository of the
// person has, such as one that another copy of it has delivered. All that is in the copy has to be
// committed. Nothing moves when git refuses.
func (c Copy) Forward(ctx context.Context, commit string) error {
	ctx = context.WithoutCancel(ctx) // a git that is killed leaves half of the files
	err := run(ctx, c.Dir, "-c", "merge.autoStash=false", "merge", "-q", "--no-stat", "--ff-only", "--no-overwrite-ignore", commit)
	if err == nil {
		err = c.keepNow(ctx)
	} else { // git moves the files before the branch, and does not put them back itself
		err = errors.Join(err, run(ctx, c.Dir, "read-tree", "-m", "-u", commit, "HEAD"))
	}
	if err != nil {
		return fmt.Errorf("bring the working copy of %s to %s: %w", c.Folder, commit, err)
	}
	return nil
}
