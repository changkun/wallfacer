// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitref tells which commits the branches of a repository are at.
//
// Git has a file for each ref, or a line in the file packed-refs, and changes both only by
// putting a complete file in their place. So this package reads them itself, and asks git where
// they do not have the answer: in a repository that keeps its refs in another way, and for a name
// that is no branch. The start of a program takes much longer than that, above all on Windows, and
// most of what is done with a repository begins with this question.
package gitref

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
)

const branches = "refs/heads/"

// Tip returns the commit that a ref is at, or "" when there is no such ref. It takes any other
// name of a commit as well.
func Tip(ctx context.Context, dir, name string) (string, error) {
	at, ok, err := look(dir, name)
	if ok || err != nil {
		return at.commit, err
	}
	return ask(ctx, dir, "rev-parse", "--quiet", "--verify", name+"^{commit}")
}

// HasCommit reports whether a folder is in a repository in which a commit is checked out. It has no
// context for the reason that [gitfolder.IsIn] has none.
//
//nolint:contextcheck // see above
func HasCommit(dir string) bool {
	if !gitfolder.IsIn(dir) {
		return false
	}
	at, err := Tip(context.Background(), dir, "HEAD")
	return err == nil && at != ""
}

// Follow returns the ref that another one is only a name of, also when that has no commit yet. It
// is "" for one that is at a commit itself, or is not there.
func Follow(ctx context.Context, dir, name string) (string, error) {
	at, ok, err := look(dir, name)
	switch {
	case err != nil, ok && at.name == name:
		return "", err
	case ok:
		return at.name, nil
	default:
		return ask(ctx, dir, "symbolic-ref", "--quiet", name)
	}
}

// Branch returns the branch that is checked out in dir, also when it has no commit yet, and ""
// when there is only a commit.
func Branch(ctx context.Context, dir string) (string, error) {
	at, err := Follow(ctx, dir, "HEAD")
	return strings.TrimPrefix(at, branches), err
}

// ask runs a command of git that prints nothing and ends with 1 when the answer is that there is none.
func ask(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).Output()
	if gitrun.SaidNo(ctx, err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s of %s: %w", args[len(args)-1], dir, err)
	}
	return out, nil
}

// look is read for the repository of a folder. A folder that is in none is an error.
func look(dir, name string) (at place, ok bool, err error) {
	repo, ok := gitfolder.Beside(dir)
	if ok {
		at, ok = read(repo, name)
	} else if gitfolder.InNone(dir) {
		err = fmt.Errorf("%s: %w", dir, gitfolder.ErrNone)
	}
	return at, ok, err
}

// place is where a ref leads to.
type place struct {
	name   string // the last ref, because one can be another name of a second
	commit string // or "" when that one is not there
}

// read returns where a ref leads to, unless only git can tell.
func read(repo gitfolder.Place, name string) (place, bool) {
	const most = 5 // names after another, as git has it
	for range most {
		if !isKnown(name) {
			return place{}, false
		}
		file := filepath.Join(home(repo, name), filepath.FromSlash(name))
		if _, err := os.Readlink(file); err == nil { // the older way of git to give a ref another name
			return place{}, false
		}
		content, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			commit, ok := packed(repo, name)
			return place{name, commit}, ok
		}
		if err != nil {
			return place{}, false
		}
		at := strings.TrimSpace(string(content))
		if IsHash(at) {
			return place{name, at}, true
		}
		next, ok := strings.CutPrefix(at, "ref:")
		if !ok {
			return place{}, false
		}
		name = strings.TrimSpace(next)
	}
	return place{}, false
}

// isKnown reports whether a name is a ref that is at a commit. A tag can be an object of its own.
func isKnown(name string) bool {
	if name == "HEAD" {
		return true
	}
	if strings.Contains(name, "/.") || strings.Contains(name, `\`) { // which git allows in no name
		return false
	}
	for _, below := range []string{branches, "refs/remotes/", "refs/wallfacer/"} {
		if strings.HasPrefix(name, below) && name != below {
			return true
		}
	}
	return false
}

// home returns the folder below which a repository has the file of a ref. Each working copy has a
// HEAD of its own.
func home(repo gitfolder.Place, name string) string {
	if name == "HEAD" {
		return repo.Own
	}
	return repo.Common
}

// packed returns the commit of a ref without a file, or "" when there is no such ref. It is false
// for a repository that keeps its refs in another way.
func packed(repo gitfolder.Place, name string) (commit string, ok bool) {
	list, err := os.ReadFile(filepath.Join(repo.Common, "packed-refs"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	before, _, found := strings.Cut(string(list), " "+name+"\n")
	if !found {
		return "", hasFiles(repo)
	}
	commit = before[strings.LastIndexByte(before, '\n')+1:]
	return commit, IsHash(commit)
}

// IsHash reports whether a text is the name of an object, and not the one that stands for none.
func IsHash(text string) bool {
	const sha1, sha256 = 40, 64
	return (len(text) == sha1 || len(text) == sha256) && strings.Trim(text, "0123456789abcdef") == "" && strings.Trim(text, "0") != ""
}
