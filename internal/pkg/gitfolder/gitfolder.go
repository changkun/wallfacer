// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitfolder finds the repository that a folder belongs to.
//
// Git finds it by looking for an entry .git in the folder and in those above. Where the
// answer is in the first of these places, this package reads it there, and it asks git for all
// others. The start of a program takes much longer than that, above all on Windows, and the
// question comes up before many commands of git.
package gitfolder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/pkg/cmdexec"
)

// A Place is where git keeps a repository.
type Place struct {
	Own    string // what is of one working copy, such as its index and a rebase that is not finished
	Common string // what all working copies share: branches, objects and settings
}

// Of returns the place of the repository that dir is in.
func Of(ctx context.Context, dir string) (Place, error) {
	if place, ok := beside(dir); ok {
		return place, nil
	}
	out, err := cmdexec.Git(dir, "rev-parse", "--path-format=absolute", "--absolute-git-dir", "--git-common-dir").WithContext(ctx).Output()
	if err != nil {
		return Place{}, fmt.Errorf("find the git folder of %s: %w", dir, err)
	}
	own, common, _ := strings.Cut(filepath.FromSlash(out), "\n")
	return Place{own, common}, nil
}

// IsTop reports whether dir is the top folder of a working copy, and not only inside one.
func IsTop(ctx context.Context, dir string) bool {
	if _, ok := beside(dir); ok {
		return true
	}
	up, err := cmdexec.Git(dir, "rev-parse", "--show-cdup").WithContext(ctx).Output()
	return err == nil && up == ""
}

// InNone reports that a folder is in no repository. When it is false, git has to say whether it
// is in one: it refuses some, such as one of another account.
func InNone(folder string) bool {
	at, err := filepath.EvalSymlinks(folder) // git looks above the place that a link leads to
	if err == nil {
		at, err = filepath.Abs(at)
	}
	for err == nil {
		if there(filepath.Join(at, ".git")) || there(filepath.Join(at, "HEAD")) { // which one without files has itself
			return false
		}
		above := filepath.Dir(at)
		if above == at {
			return true
		}
		at = above
	}
	return false
}

// beside returns the repository that the entry .git of dir is or names, when git takes it for one.
func beside(dir string) (place Place, ok bool) {
	own, err := filepath.Abs(filepath.Join(dir, ".git"))
	if err != nil {
		return Place{}, false
	}
	if named, ok := pathIn(own, "gitdir: "); ok { // a file in the place of the folder
		own = named
	}
	common := own
	if named, ok := pathIn(filepath.Join(own, "commondir"), ""); ok {
		common = named
	}
	return Place{own, common}, hasHead(own) && isFolder(filepath.Join(common, "objects")) && isFolder(filepath.Join(common, "refs"))
}

// pathIn returns the path that a file holds after a prefix. It can be relative to the folder of
// the file.
func pathIn(file, prefix string) (path string, ok bool) {
	content, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	path, ok = strings.CutPrefix(strings.TrimRight(string(content), "\r\n"), prefix)
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(file), path)
	}
	return path, ok
}

// hasHead reports whether the file HEAD names a branch or a commit. Git takes a folder without
// one for no repository, and looks further up.
func hasHead(repo string) bool {
	content, err := os.ReadFile(filepath.Join(repo, "HEAD"))
	if err != nil {
		return false
	}
	head := strings.TrimSpace(string(content))
	const shortest = 40 // characters of the name of a commit
	return strings.HasPrefix(head, "ref: refs/") || len(head) >= shortest && strings.Trim(head, "0123456789abcdef") == ""
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// there reports whether a path exists. One that cannot be looked at counts as there.
func there(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
