// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gittree reads the files of a worktree as they are, whether or not they
// are committed or staged, and changes neither.
package gittree

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"latere.ai/x/pkg/cmdexec"
)

// Of returns the id of the tree with all files of the worktree that git does not
// ignore. Two trees with the same id hold the same files.
func Of(ctx context.Context, worktree string) (string, error) {
	gitDir, err := cmdexec.Git(worktree, "rev-parse", "--absolute-git-dir").WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("find the git folder of %s: %w", worktree, err)
	}
	tmp, err := os.MkdirTemp("", "wallfacer-tree-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // a leftover in the temporary folder harms nobody

	// Starting from the real index spares git reading every unchanged file.
	index := filepath.Join(tmp, "index")
	if err := CopyIndex(filepath.Join(gitDir, "index"), index); err != nil && !errors.Is(err, fs.ErrNotExist) { // nothing was ever added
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
	if _, err := git("add", "-A"); err != nil {
		return "", err
	}
	return git("write-tree")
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
