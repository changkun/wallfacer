// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskDiff = newFailure(http.StatusInternalServerError, "task_diff_failed",
	"The changes of this task could not be read. Check that its worktree is intact, then try again.")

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
	switch exists, isRepo := info != nil, gitutil.IsGitRepo(workspace); {
	case isRepo && (!exists || hasLanded(ctx, task, workspace, worktree)):
		return diffFromStoredRefs(ctx, workspace, task), nil
	case isRepo:
		return worktreeDiff(ctx, worktree, taskBase(ctx, task, workspace))
	case exists && gitutil.IsGitRepo(worktree):
		// The worktree is a copy of a plain folder, and its first commit is
		// the folder as the task found it.
		base, err := cmdexec.Git(worktree, "rev-list", "--max-parents=0", "HEAD").WithContext(ctx).Output()
		if err != nil {
			return "", fmt.Errorf("find the first commit: %w", err)
		}
		return worktreeDiff(ctx, worktree, base)
	default:
		return task.SnapshotDiffs[workspace], nil
	}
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

// taskBase returns the commit that a task's changes in repo begin after, or the
// target when the two share no history.
func taskBase(ctx context.Context, task *store.Task, repo string) string {
	if base, err := runner.ForkPoint(ctx, task, repo); err == nil {
		return base
	}
	if target, err := runner.Target(task, repo); err == nil {
		return target
	}
	return "HEAD"
}

// worktreeDiff returns the difference between base and the files of the
// worktree, untracked ones included.
func worktreeDiff(ctx context.Context, worktree, base string) (string, error) {
	diff := func(args ...string) ([]byte, error) {
		return cmdexec.Git(worktree, append([]string{"diff", "--no-color", "--no-ext-diff"}, args...)...).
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
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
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

// taskDiffForAgent returns the changes of a task for a prompt, cut to the length
// a prompt has room for.
func taskDiffForAgent(ctx context.Context, task *store.Task) (string, error) {
	patches, err := taskPatches(ctx, task)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(patches))
	for _, p := range patches {
		if len(task.WorktreePaths) > 1 {
			p.diff = "# " + filepath.Base(p.workspace) + "\n" + p.diff
		}
		parts = append(parts, p.diff)
	}
	diff := strings.Join(parts, "\n")
	if len(diff) > constants.MaxDiffBytes {
		diff = strings.ToValidUTF8(diff[:constants.MaxDiffBytes], "") + "\n... (diff truncated)"
	}
	return diff, nil
}
