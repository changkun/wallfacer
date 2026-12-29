// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gittree

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Changes returns the files that are others in one tree of the repository at worktree than in
// another: changed are those that before has as well, also when they are gone, and added those
// that it has not.
func Changes(ctx context.Context, worktree, before, after string) (changed, added []string, err error) {
	if before == after {
		return nil, nil, nil
	}
	out, err := run(exec.CommandContext(ctx, "git", "-C", worktree, "diff-tree", "-r", "-z", "--no-renames", "--name-status", before, after))
	if err != nil {
		return nil, nil, err
	}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for at := 0; at+1 < len(fields); at += 2 {
		if status, name := fields[at], fields[at+1]; status == "A" {
			added = append(added, name)
		} else {
			changed = append(changed, name)
		}
	}
	return changed, added, nil
}

// Restore gives files of the worktree the content that they have in a tree. What is staged
// stays as it is.
func Restore(ctx context.Context, worktree, tree string, files []string) error {
	if len(files) == 0 {
		return nil // git would take that for a mistake
	}
	cmd := exec.CommandContext(ctx, "git", "--literal-pathspecs", "-C", worktree, "restore", "--source="+tree, "--worktree",
		"--pathspec-from-file=-", "--pathspec-file-nul")
	cmd.Stdin = strings.NewReader(strings.Join(files, "\x00"))
	_, err := run(cmd)
	return err
}

func run(cmd *exec.Cmd) (string, error) {
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", strings.Join(cmd.Args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
