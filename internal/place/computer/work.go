// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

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

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// work is what was done for a task on this computer.
type work struct {
	task  *store.Task
	rooms string // see [computer]
}

// Patches has the content of a working copy against the commit that the work begins from, whether
// it is committed or not.
func (w work) Patches(ctx context.Context) ([]place.Patch, error) {
	var patches []place.Patch
	for folder, worktree := range w.task.WorktreePaths {
		diff, err := workspaceDiff(ctx, w.task, folder, worktree)
		if err != nil {
			return nil, fmt.Errorf("diff of %s: %w", folder, err)
		}
		if diff != "" {
			patches = append(patches, place.Patch{Folder: folder, Diff: diff})
		}
	}
	// A git command that was cut short leaves a diff with a part missing.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(patches, func(a, b place.Patch) int { return cmp.Compare(a.Folder, b.Folder) })
	return patches, nil
}

func (w work) Has(folder string) bool {
	_, err := os.Stat(workcopy.At(w.task.WorktreePaths[folder]))
	return err == nil && gitfolder.IsIn(folder)
}

func (w work) Lost() []string {
	var lost []string
	for folder, worktree := range w.task.WorktreePaths {
		if isLost(worktree) {
			lost = append(lost, folder)
		}
	}
	return lost
}

// isLost reports whether nothing is left of a working copy, or nothing that git can read.
func isLost(worktree string) bool {
	if worktree == "" {
		return true // git would look at the folder the server runs in
	}
	at := workcopy.At(worktree) // the files can be away, and are written when they are needed
	_, err := os.Stat(at)
	return err != nil || !gitfolder.IsIn(at)
}

// Unfinished passes over a copy that is not there or that git cannot read.
func (w work) Unfinished(ctx context.Context) (bool, error) {
	for _, worktree := range w.task.WorktreePaths {
		if copied := repository(worktree); copied.Exists() {
			if unfinished, err := copied.Unfinished(ctx); err != nil || unfinished {
				return unfinished, err
			}
		}
	}
	return false, nil
}

// InConflict asks no copy whose files are away: with a conflict they would have stayed.
func (w work) InConflict(ctx context.Context) ([]string, error) {
	var all []string
	for folder, worktree := range w.task.WorktreePaths {
		if (workcopy.Copy{Folder: folder, Dir: worktree}).State() == workcopy.Away {
			continue
		}
		files, err := gitbranch.Unmerged(ctx, worktree)
		if err != nil {
			return nil, fmt.Errorf("the conflicts in %s: %w", worktree, err)
		}
		all = append(all, files...)
	}
	return all, nil
}

func (w work) Behind(ctx context.Context, folder string, land shipchoice.Land) (int, error) {
	return Behind(ctx, w.task, folder, land)
}

func (w work) Dir(folder string) string {
	if dir := w.task.WorktreePaths[folder]; workcopy.At(dir) == dir {
		return dir
	}
	return ""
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
		base, err := WorkBegins(ctx, task, workspace)
		if err != nil {
			base = "HEAD" // the branch is gone, and what is not committed can still be shown
		}
		return worktreeDiff(ctx, worktree, base)
	case exists && gitfolder.IsIn(worktree): // a copy of a plain folder
		base, err := WorkBegins(ctx, task, workspace)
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
	base, err := WorkBegins(ctx, task, c.Folder)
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

// landedDiff returns what a task has brought into a repository, from the commits on record.
func landedDiff(ctx context.Context, repoPath string, task *store.Task) string {
	commit := task.CommitHashes[repoPath]
	if commit == "" {
		return ""
	}
	args := gitpatch.Args("show", commit)
	if base := task.BaseCommitHashes[repoPath]; base != "" {
		args = gitpatch.Args("diff", base, commit)
	}
	out, err := cmdexec.Git(repoPath, args...).WithContext(ctx).Output()
	if err != nil {
		logger.Git.Debug("read what a task has landed", "repo", repoPath, "error", err)
	}
	return out
}
