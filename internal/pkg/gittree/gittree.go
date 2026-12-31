// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gittree reads the files of a worktree as they are, whether or not they
// are committed or staged, and changes neither.
package gittree

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// Of returns the id of the tree with all files of the worktree that git does not
// ignore. Two trees with the same id hold the same files.
func Of(ctx context.Context, worktree string) (string, error) {
	at, err := gitfolder.Of(ctx, worktree)
	if err != nil {
		return "", err
	}
	// When this program is killed, nobody would ever delete the folder among those of the system.
	// Here it goes with the working copy, and git does not look at it.
	tmp, err := os.MkdirTemp(at.Own, "wallfacer-tree-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // what stays goes with the working copy too

	// Starting from the real index spares git reading every unchanged file.
	index := filepath.Join(tmp, "index")
	if err := CopyIndex(filepath.Join(at.Own, "index"), index); err != nil && !errors.Is(err, fs.ErrNotExist) { // nothing was ever added
		return "", fmt.Errorf("copy the index of %s: %w", worktree, err)
	}

	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", worktree}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s in %s: %w: %s", args[0], worktree, err, strings.TrimSpace(stderr.String()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if err := gitchanges.Stage(worktree, git); err != nil {
		return "", err
	}
	content, err := os.ReadFile(index)
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // there are no files
		return "", err
	}
	now := writtenTree{index: sha256.Sum256(content)}
	if last := written.last(at.Own); last.index == now.index && isKept(at, last.id) {
		return last.id, nil
	}
	if now.id, err = git("write-tree"); err != nil {
		return "", err
	}
	written.keep(at.Own, now)
	return now.id, nil
}

// A writtenTree is a tree with the content of the index that it was written from. The one follows
// from the other.
type writtenTree struct {
	index [sha256.Size]byte
	id    string
}

// isKept reports whether a repository still has a tree in a file of its own, and has it count as new,
// as git does when it writes one again. Git deletes a tree that nothing leads to after two weeks, or
// at once when somebody asks for that.
func isKept(repo gitfolder.Place, tree string) bool {
	return os.Chtimes(filepath.Join(repo.Common, "objects", tree[:2], tree[2:]), time.Time{}, time.Now()) == nil
}

// writtenTrees has the last tree of each repository, by its folder. Most often nothing has changed
// since: a task asks before and after each turn and each hook. The start of git takes longer than
// that, above all on Windows.
type writtenTrees struct {
	mu sync.Mutex
	of map[string]writtenTree
}

var written = writtenTrees{of: map[string]writtenTree{}}

func (w *writtenTrees) last(repo string) writtenTree {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.of[repo]
}

func (w *writtenTrees) keep(repo string, tree writtenTree) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.of[repo] = tree
}

// CopyIndex copies the index of a worktree and keeps its time. Git reads the files again that are as old as
// it: they can have changed after they were added, in the same second. With a newer
// index it takes them for unchanged.
func CopyIndex(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(from)
	if err == nil {
		err = os.WriteFile(to, content, 0o600)
	}
	if err == nil {
		err = os.Chtimes(to, info.ModTime(), info.ModTime())
	}
	return err
}
