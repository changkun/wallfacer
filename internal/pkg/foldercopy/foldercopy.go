// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package foldercopy lets work happen on a copy of a folder that is no
// repository, and brings the changes back file by file. The copy remembers what
// it was made from, so a change that a person made meanwhile is told apart from
// one of the work and is never overwritten.
//
// The copy is a repository of its own, whose first commit is the folder as it
// was. Entries with the name ".git" are left out at any depth, so the
// repository of the copy does not reach the folder, and one that the folder has
// stays as it is.
package foldercopy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/filecopy"
	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// An entry is a file, a link or a folder, as far as it counts as changed.
type entry struct {
	// Is is the hash of a file, the target of a link after "link:", or "folder".
	Is   string `json:"is"`
	Exec bool   `json:"exec,omitzero"`
}

const (
	folder = "folder"
	link   = "link:"
)

// tree is the content of a folder by path, relative and with slashes.
type tree map[string]entry

// Make copies the folder to a new folder at dst.
func Make(from, dst string) error {
	if err := copyOf(from, dst); err != nil {
		return errors.Join(err, os.RemoveAll(dst))
	}
	return nil
}

func copyOf(from, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	if err := filecopy.Folder(from, dst); err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	if err := begin(dst); err != nil {
		return fmt.Errorf("make the copy of %s a repository: %w", from, err)
	}
	// The record is of the copy, because that is what the work begins from, also
	// when somebody has changed the folder while it was copied.
	return Record(dst, dst)
}

// begin makes a folder a repository whose first commit is what is in it, also when that is nothing.
func begin(dir string) error {
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "wallfacer@local"},
		{"config", "user.name", "Wallfacer"},
		{"add", "-A"},
		{"commit", "--allow-empty", "-m", "wallfacer: initial snapshot"},
	} {
		if said, err := cmdexec.Git(dir, args...).Combined(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, said)
		}
	}
	return nil
}

// Record has a copy remember that it was made from what is in the folder was.
func Record(dir, was string) error {
	is, err := read(was)
	if err != nil {
		return err
	}
	return remember(dir, is)
}

// IsRecorded reports whether a copy remembers what it was made from.
func IsRecorded(dir string) bool {
	_, err := os.Stat(recordFile(dir))
	return err == nil
}

// Is reports whether dir is a copy that Make has made, and not a worktree, which
// has a file in the place of its repository.
func Is(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil && info.IsDir()
}

// FirstCommit returns the commit of the copy that is the folder as it was.
func FirstCommit(ctx context.Context, dir string) (string, error) {
	first, err := FirstCommits(ctx, dir)
	if err != nil {
		return "", err
	}
	return first[0], nil
}

// FirstCommits returns the commits of a copy that are built on none. There are several when an agent
// has merged another history.
func FirstCommits(ctx context.Context, dir string) ([]string, error) {
	head, err := gitref.Tip(ctx, dir, "HEAD")
	if err == nil && head == "" {
		err = errors.New("there is no commit")
	}
	var out string
	if err == nil {
		out, err = gitpast.Ask(ctx, dir, "rev-list", "--max-parents=0", head)
	}
	if err != nil {
		return nil, fmt.Errorf("find the first commit of %s: %w", dir, err)
	}
	return strings.Fields(out), nil
}

func recordFile(dir string) string { return filepath.Join(dir, ".git", "wallfacer-folder.json") }

func remember(dir string, was tree) error {
	raw, err := json.Marshal(was, jsonopt.Write)
	if err != nil {
		return err
	}
	if err := wholefile.Write(recordFile(dir), raw, 0o644); err != nil {
		return fmt.Errorf("record what was copied: %w", err)
	}
	return nil
}

func recall(dir string) (tree, error) {
	raw, err := wholefile.Read(recordFile(dir))
	if err != nil {
		return nil, err
	}
	was := tree{}
	if err := json.Unmarshal(raw, &was, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("%s: %w", recordFile(dir), err)
	}
	return was, nil
}

// read returns what dir holds. Sockets, devices and the like are left out.
func read(dir string) (tree, error) {
	now := tree{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		e, ok, err := readEntry(path, d)
		if ok {
			now[filepath.ToSlash(rel)] = e
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	return now, nil
}

func readEntry(path string, d fs.DirEntry) (e entry, ok bool, err error) {
	switch {
	case d.IsDir():
		return entry{Is: folder}, true, nil
	case d.Type()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		return entry{Is: link + target}, err == nil, err
	case !d.Type().IsRegular():
		return e, false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return e, false, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return e, false, err
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return e, false, err
	}
	return entry{Is: hex.EncodeToString(sum.Sum(nil)), Exec: info.Mode()&0o100 != 0}, true, nil
}

// Changes are what has to be done to a folder to bring back the work.
type Changes struct {
	copy, folder      string
	was, mine, theirs tree
	put, remove       []string // sorted, so a folder is in front of what it holds

	// Clash are the paths that the work and somebody else have changed, each in
	// its own way.
	Clash []string
}

// Empty reports whether there is nothing to do.
func (c *Changes) Empty() bool { return len(c.put)+len(c.remove)+len(c.Clash) == 0 }

// Paths returns what Apply changes in the folder.
func (c *Changes) Paths() []string { return slices.Concat(c.put, c.remove) }

// Only leaves out the changes to all other paths, those that clash as well. So what has come into the
// copy since it was compared the last time can be left there.
func (c *Changes) Only(paths []string) {
	wanted := make(map[string]bool, len(paths))
	for _, path := range paths {
		wanted[path] = true
	}
	other := func(path string) bool { return !wanted[path] }
	c.put, c.remove, c.Clash = slices.DeleteFunc(c.put, other), slices.DeleteFunc(c.remove, other), slices.DeleteFunc(c.Clash, other)
}

// Compare finds the changes that the copy has and the folder does not.
func Compare(copied, into string) (*Changes, error) {
	was, err := recall(copied)
	if err != nil {
		return nil, err
	}
	mine, err := read(copied)
	if err != nil {
		return nil, err
	}
	theirs, err := read(into)
	if err != nil {
		return nil, err
	}
	c := &Changes{copy: copied, folder: into, was: was, mine: mine, theirs: theirs}
	paths := maps.Clone(was)
	maps.Copy(paths, mine)
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		m, inMine := mine[path]
		t, inTheirs := theirs[path]
		w, before := was[path]
		switch {
		case inMine == before && m == w: // not of the work
		case inMine == inTheirs && m == t: // both the same, or brought back already
		case inTheirs != before || t != w:
			c.Clash = append(c.Clash, path)
		case inMine:
			c.put = append(c.put, path)
		default:
			c.remove = append(c.remove, path)
		}
	}
	return c, nil
}

// ErrChanged is returned by Apply when somebody has changed the folder since it
// was compared. What is not yet brought back needs another look.
var ErrChanged = errors.New("the folder has changed meanwhile")

// Apply brings the changes back, those that clash left out. When it was cut
// short, Compare and Apply do the rest.
func (c *Changes) Apply() error {
	for _, path := range slices.Backward(c.remove) {
		if err := c.unchanged(path); err != nil {
			return err
		}
		err := os.Remove(filepath.Join(c.folder, filepath.FromSlash(path)))
		if c.was[path].Is == folder {
			continue // one that still holds something of the person stays
		}
		if err != nil {
			return err
		}
	}
	for _, path := range c.put {
		if err := c.unchanged(path); err != nil {
			return err
		}
		if err := put(filepath.Join(c.copy, filepath.FromSlash(path)), filepath.Join(c.folder, filepath.FromSlash(path)), c.mine[path]); err != nil {
			return fmt.Errorf("bring back %s: %w", path, err)
		}
	}
	return nil
}

// unchanged checks that the folder has what it had when it was compared.
func (c *Changes) unchanged(path string) error {
	at := filepath.Join(c.folder, filepath.FromSlash(path))
	var now entry
	info, err := os.Lstat(at)
	if err == nil {
		now, _, err = readEntry(at, fs.FileInfoToDirEntry(info))
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if now != c.theirs[path] {
		return fmt.Errorf("%w: %s", ErrChanged, path)
	}
	return nil
}

// put makes dst what src is. A file is there as a whole or not at all, because
// half of one would look like a change of somebody else the next time.
func put(src, dst string, is entry) error {
	if is.Is == folder {
		if info, err := os.Lstat(dst); err == nil && !info.IsDir() {
			if err := os.Remove(dst); err != nil {
				return err
			}
		}
		return os.MkdirAll(dst, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(dst); err == nil && info.IsDir() {
		if err := os.Remove(dst); err != nil {
			return err
		}
	}
	tmp := filepath.Join(filepath.Dir(dst), ".wallfacer-"+filepath.Base(dst))
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) { // of a run that was cut short
		return err
	}
	if target, ok := strings.CutPrefix(is.Is, link); ok {
		if err := os.Symlink(target, tmp); err != nil {
			return err
		}
	} else {
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if err := filecopy.File(src, tmp, info.Mode().Perm()); err != nil {
			return errors.Join(err, os.Remove(tmp))
		}
	}
	return wholefile.Rename(tmp, dst)
}

// Theirs is the version that somebody else has of a path that clashes.
type Theirs struct {
	Path string
	At   string // in the copy, relative to it; empty when it was removed
}

// TakeTheirs copies the other version of each path that clashes into the
// repository of the copy, where it is no part of the work, and counts it as what
// the copy was made from. So whatever the copy then has is the answer to it, and
// a version that is newer still clashes again.
func (c *Changes) TakeTheirs() ([]Theirs, error) {
	now, err := read(c.folder)
	if err != nil {
		return nil, err
	}
	was := maps.Clone(c.was)
	var out []Theirs
	for _, path := range c.Clash {
		is, there := now[path]
		if !there {
			delete(was, path)
			out = append(out, Theirs{Path: path})
			continue
		}
		at := filepath.Join(".git", "theirs", filepath.FromSlash(path))
		if err := put(filepath.Join(c.folder, filepath.FromSlash(path)), filepath.Join(c.copy, at), is); err != nil {
			return nil, fmt.Errorf("copy the other version of %s: %w", path, err)
		}
		was[path] = is
		out = append(out, Theirs{Path: path, At: at})
	}
	return out, remember(c.copy, was)
}
