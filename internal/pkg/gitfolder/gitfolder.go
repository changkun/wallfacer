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

// ErrNone is a folder that is in no repository.
var ErrNone = errors.New("the folder is in no repository")

// Of returns the place of the repository that dir is in.
func Of(ctx context.Context, dir string) (Place, error) {
	if place, ok := Beside(dir); ok {
		return place, nil
	}
	if InNone(dir) {
		return Place{}, fmt.Errorf("%s: %w", dir, ErrNone)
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
	if _, ok := Top(dir); ok {
		return true
	}
	if InNone(dir) {
		return false
	}
	up, err := cmdexec.Git(dir, "rev-parse", "--show-cdup").WithContext(ctx).Output()
	return err == nil && up == ""
}

// Top returns the repository of which dir is the top folder. It does not ask git, so false says
// nothing: git finds out more.
func Top(dir string) (Place, bool) {
	place, ok := beside(dir)
	return place, ok && !namesFolder(place)
}

// IsIn reports whether a folder is in a repository that git works with. It refuses one of another
// account, unless the person has allowed it. There is no context, because a caller who has gone
// meanwhile would hear that there is no repository.
func IsIn(dir string) bool {
	if repo, ok := beside(dir); ok && isOurs(dir) && isOurs(filepath.Join(dir, ".git")) && isOurs(repo.Own) {
		return true
	}
	return !InNone(dir) && cmdexec.Git(dir, "rev-parse", "--git-dir").Run() == nil
}

// InNone reports that a folder is in no repository. When it is false, [IsIn] says whether git works
// with the one that it is in.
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

// Beside is Of without git. It is false when that is not enough: dir has to be the top folder of a
// working copy, or the repository itself.
func Beside(dir string) (Place, bool) {
	if place, ok := beside(dir); ok {
		return place, true
	}
	if there(filepath.Join(dir, ".git")) {
		return Place{}, false
	}
	own, err := filepath.Abs(dir)
	return Place{own, own}, err == nil && isRepository(own, own)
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
	return Place{own, common}, isRepository(own, common)
}

// namesFolder reports whether the settings of a repository may have another folder for its files.
func namesFolder(repo Place) bool {
	settings, err := os.ReadFile(filepath.Join(repo.Common, "config"))
	return err != nil || strings.Contains(strings.ToLower(string(settings)), "worktree")
}

// isRepository reports what git looks for in a folder .git before it takes it for a repository.
func isRepository(own, common string) bool {
	return hasHead(own) && isFolder(filepath.Join(common, "objects")) && isFolder(filepath.Join(common, "refs"))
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
