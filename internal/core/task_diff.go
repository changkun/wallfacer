// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// FailTaskDiff is a task whose changes git cannot tell.
var FailTaskDiff = failure.New(failure.Fault, "task_diff_failed",
	"The changes of this task could not be loaded. Check that its working copy is intact.")

// taskPatch is what a task changed in one of its workspaces.
type taskPatch struct {
	workspace string
	diff      string
}

// taskPatches returns what the task changed in each workspace, in the order of
// their paths and without those it left as they were. While a worktree exists
// this is its content against the commit the task began from, whether committed
// or not; afterwards it is what was recorded when the task ended.
func taskPatches(ctx context.Context, task *store.Task) ([]taskPatch, error) {
	var patches []taskPatch
	for workspace, worktree := range task.WorktreePaths {
		diff, err := workspaceDiff(ctx, task, workspace, worktree)
		if err != nil {
			return nil, fmt.Errorf("diff of %s: %w", workspace, err)
		}
		if diff != "" {
			patches = append(patches, taskPatch{workspace, diff})
		}
	}
	// A git command that was cut short leaves a diff with a part missing.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(patches, func(a, b taskPatch) int { return cmp.Compare(a.workspace, b.workspace) })
	return patches, nil
}

func workspaceDiff(ctx context.Context, task *store.Task, workspace, worktree string) (string, error) {
	info, _ := os.Stat(worktree)
	c := workcopy.Copy{Folder: workspace, Dir: worktree}
	switch exists, isRepo, away := info != nil, gitfolder.IsIn(workspace), c.State() == workcopy.Away; {
	case isRepo && (!exists && !away || hasLanded(ctx, task, workspace, workcopy.At(worktree))):
		return landedDiff(ctx, workspace, task), nil
	case away:
		return awayDiff(ctx, task, c)
	case isRepo:
		base, err := computer.WorkBegins(ctx, task, workspace)
		if err != nil {
			base = "HEAD" // the branch is gone, and what is not committed can still be shown
		}
		return worktreeDiff(ctx, worktree, base)
	case exists && gitfolder.IsIn(worktree): // a copy of a plain folder
		base, err := computer.WorkBegins(ctx, task, workspace)
		if err != nil {
			return "", err
		}
		return worktreeDiff(ctx, worktree, base)
	default:
		return task.SnapshotDiffs[workspace], nil
	}
}

// awayDiff is worktreeDiff for a working copy whose files are away.
func awayDiff(ctx context.Context, task *store.Task, c workcopy.Copy) (string, error) {
	base, err := computer.WorkBegins(ctx, task, c.Folder)
	if err != nil {
		return "", err
	}
	content, err := c.Content(ctx)
	if err != nil {
		return "", err
	}
	out, err := cmdexec.Git(workcopy.At(c.Dir), gitpatch.Args("diff", base, content, "--")...).WithContext(ctx).OutputBytes()
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	return string(out), nil
}

// hasLanded reports whether the work in a worktree is merged and recorded. The
// worktree is of no use from then on: nothing in it differs from the
// target, and it is about to be removed or already half gone.
func hasLanded(ctx context.Context, task *store.Task, workspace, worktree string) bool {
	hash := task.CommitHashes[workspace]
	if hash == "" || task.Status != store.TaskStatusCommitting && task.Status != store.TaskStatusDone {
		return false
	}
	err := cmdexec.Git(worktree, "merge-base", "--is-ancestor", "HEAD", hash).WithContext(ctx).Run()
	exit := (*exec.ExitError)(nil)
	return !errors.As(err, &exit) || exit.ExitCode() != 1 // 1: it holds work that is not merged
}

// worktreeDiff returns the difference between base and the files of the
// worktree, untracked ones included.
func worktreeDiff(ctx context.Context, worktree, base string) (string, error) {
	diff := func(args ...string) ([]byte, error) {
		return cmdexec.Git(worktree, gitpatch.Args("diff", args...)...).
			WithContext(ctx).OutputBytes()
	}
	tracked, err := diff(base, "--")
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	// Separated by NUL, because git quotes unusual names in a list by line.
	untracked, err := cmdexec.Git(worktree, "ls-files", "-z", "--others", "--exclude-standard").
		WithContext(ctx).OutputBytes()
	if err != nil {
		return "", fmt.Errorf("git ls-files: %w", err)
	}
	var out strings.Builder
	out.Write(tracked)
	for name := range strings.SplitSeq(string(untracked), "\x00") {
		if name == "" || strings.HasSuffix(name, "/") { // a repository inside the worktree
			continue
		}
		added, err := diff("--no-index", "--", os.DevNull, name)
		if gitrun.SaidNo(ctx, err) {
			err = nil // the two differ
		}
		if err != nil {
			if _, statErr := os.Lstat(filepath.Join(worktree, name)); errors.Is(statErr, os.ErrNotExist) {
				continue // the agent has removed it meanwhile
			}
			return "", fmt.Errorf("git diff of %s: %w", name, err)
		}
		out.Write(added)
	}
	return out.String(), nil
}

// readPatches is taskPatches for a task that may be changed meanwhile: its
// worktree can go while git reads it. It returns the task that the patches are
// of.
func readPatches(ctx context.Context, s *store.Store, task *store.Task) (*store.Task, []taskPatch, error) {
	for {
		patches, err := taskPatches(ctx, task)
		if err == nil {
			return task, patches, nil
		}
		now, getErr := s.GetTask(ctx, task.ID)
		if getErr != nil || now.UpdatedAt.Equal(task.UpdatedAt) {
			return task, nil, err
		}
		task = now
	}
}
