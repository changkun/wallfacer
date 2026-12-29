// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitchanges lists the files that work has changed.
package gitchanges

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
)

// Files are files of a working copy by their paths in it, in no order. A
// repository inside the working copy ends in a slash.
type Files struct {
	Tracked   []string // which git knows; some may be gone now
	Untracked []string // which git does not know, except for those that it ignores
}

// Since returns the files of a working copy, whose top folder is dir, that differ from the commit
// base, which is given by its hash. It does not matter whether the change is in a commit.
func Since(ctx context.Context, dir, base string) (Files, error) {
	files, err := since(ctx, dir, base)
	if err != nil {
		return Files{}, fmt.Errorf("list what has changed in %s: %w", dir, err)
	}
	return files, nil
}

// since asks git once in most cases: what is not committed is one question, and what the commits
// have changed stays the same.
func since(ctx context.Context, dir, base string) (Files, error) {
	head, err := gitref.Tip(ctx, dir, "HEAD")
	if err != nil {
		return Files{}, err
	}
	open, err := status(ctx, dir)
	if err != nil {
		return Files{}, err
	}
	now, err := gitref.Tip(ctx, dir, "HEAD")
	if err != nil {
		return Files{}, err
	}
	var committed []string
	if head != "" && head != base {
		committed, err = Between(ctx, dir, base, head)
	}
	if err != nil {
		return Files{}, err
	}
	files := Files{Tracked: committed}
	again := head == "" || now != head // what was not committed a moment ago can be in a commit now
	for _, f := range open {
		switch {
		case f.state == "?":
			files.Untracked = append(files.Untracked, f.path)
		case !strings.Contains(f.state, "."), slices.Contains(committed, f.path):
			again = true // two changes, which can undo each other
		default:
			files.Tracked = append(files.Tracked, f.path)
		}
	}
	if again {
		files.Tracked, err = names(cmdexec.Git(dir, "diff", "--name-only", "--no-renames", "-z", base, "--").WithContext(ctx).OutputBytes())
	}
	return files, err
}

// Between returns the files that differ between two commits, which are given by their hashes.
func Between(ctx context.Context, dir, from, to string) ([]string, error) {
	out, err := gitpast.Ask(ctx, dir, "diff", "--name-only", "--no-renames", "-z", from, to, "--")
	if err != nil {
		return nil, fmt.Errorf("list what differs between %s and %s in %s: %w", from, to, dir, err)
	}
	return names([]byte(out), nil)
}

// Stage puts everything into the index of a working copy, whose top folder is dir, but what git
// ignores. git starts git there and returns what it prints.
//
// Newer versions of git leave out a submodule whose settings have "ignore = all" unless somebody
// names it. The commit that it was moved to is a change like any other.
func Stage(dir string, git func(args ...string) (string, error)) error {
	if _, err := git("add", "-A"); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitmodules")); errors.Is(err, os.ErrNotExist) {
		return nil // there are none
	}
	left, err := git("diff", "--name-only", "-z", "--ignore-submodules=dirty")
	paths, err := names([]byte(left), err)
	if err != nil || len(paths) == 0 {
		return err
	}
	_, err = git(append([]string{"update-index", "--remove", "--"}, paths...)...)
	return err
}

// Any reports whether a working copy has something that is not in its last commit. What git ignores
// does not count. more are options of git status.
func Any(ctx context.Context, dir string, more ...string) (bool, error) {
	// The person can have a setting that hides what git does not know.
	args := append([]string{"--no-optional-locks", "status", "--porcelain", "--untracked-files=normal"}, more...)
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if err != nil {
		return false, fmt.Errorf("look for changes in %s: %w", dir, err)
	}
	return len(out) > 0, nil
}

// Uncommitted returns the files of a working copy, whose top folder is dir, that are not as in the last
// commit, and all that git does not know, also those that it ignores.
func Uncommitted(ctx context.Context, dir string) ([]string, error) {
	open, err := status(ctx, dir, "--ignored=traditional")
	if err != nil {
		return nil, fmt.Errorf("list what is not committed in %s: %w", dir, err)
	}
	var files []string
	for _, f := range open {
		files = append(files, f.path)
	}
	return files, nil
}

// An openFile is one that differs from the last commit. Its state are two letters, one for what is
// staged and one for what is not, of which one can be a dot for nothing. It is "?" for a file that git
// does not know, and "!" for one that it ignores.
type openFile struct{ state, path string }

// fieldsBefore has how many there are before the path in each kind of line of git status.
var fieldsBefore = map[string]int{"1": 8, "u": 10, "?": 1, "!": 1}

func status(ctx context.Context, dir string, more ...string) ([]openFile, error) {
	// Without the first option git writes what it learned into the index, which others may be using.
	args := append([]string{"--no-optional-locks", "status", "--porcelain=v2", "-z", "--no-renames", "--untracked-files=all"}, more...)
	list, err := names(cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes())
	files := make([]openFile, 0, len(list))
	for _, entry := range list {
		kind, _, _ := strings.Cut(entry, " ")
		path := fieldsBefore[kind]
		fields := strings.SplitN(entry, " ", path+1)
		switch {
		case path == 0 || len(fields) <= path:
			return nil, errors.New("git status answers with " + entry)
		case path == 1:
			files = append(files, openFile{kind, fields[path]})
		case fields[1] == ".M" && fields[2] == "S..U": // a submodule as it was, in which something was built
		default:
			files = append(files, openFile{fields[1], fields[path]})
		}
	}
	return files, err
}

// names splits a list in which git has written a NUL after each name.
func names(out []byte, err error) ([]string, error) {
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), err
}
