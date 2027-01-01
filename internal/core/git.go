// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/store"
)

// FolderGit is what git says about a folder of the workspace.
//
//ts:export FolderGit
type FolderGit struct {
	Path            string `json:"path"`
	Name            string `json:"name"`
	IsGitRepo       bool   `json:"is_git_repo"`
	Branch          string `json:"branch,omitempty"` // empty when no branch is checked out
	RemoteURL       string `json:"remote_url,omitempty"`
	HasRemote       bool   `json:"has_remote"` // whether the branch follows one of a remote
	AheadCount      int    `json:"ahead_count"`
	BehindCount     int    `json:"behind_count"`
	MainBranch      string `json:"main_branch,omitempty"` // the default branch of the remote
	BehindMainCount int    `json:"behind_main_count"`
	// Syncing is set while git brings the branch and that of the remote together.
	Syncing bool `json:"syncing,omitzero"`
}

// CollectGitStatuses fetches git status for all workspaces concurrently,
// capping parallelism at 4 to avoid overwhelming the system with git subprocesses.
func (b *Board) CollectGitStatuses(ctx context.Context) []FolderGit {
	workspaces := b.Folders()
	results := make([]FolderGit, len(workspaces))
	var g errgroup.Group
	g.SetLimit(4) // at most 4 git processes, and at most 4 goroutines
	for i, ws := range workspaces {
		g.Go(func() error {
			results[i] = b.gitOf(ctx, ws)
			results[i].Syncing = b.Runner.Syncing(ctx, ws)
			return nil
		})
	}
	_ = g.Wait() // every task returns nil
	return results
}

// gitOf says about a folder as much as can be read. It is asked every few seconds. What cannot be
// read is left out: the page shows the rest, and a press on one of its buttons shows what is wrong.
func (a *App) gitOf(ctx context.Context, folder string) FolderGit {
	now, is := a.place.Repository(folder).State(ctx)
	return FolderGit{
		Path: folder, Name: filepath.Base(folder), IsGitRepo: is,
		Branch: now.Branch, RemoteURL: now.Remote, HasRemote: now.Follows, AheadCount: now.Ahead, BehindCount: now.Behind,
		MainBranch: now.Main, BehindMainCount: now.BehindMain,
	}
}

// TaskDiff is what a task changed, as one patch over all its repositories.
//
//ts:export TaskDiff
type TaskDiff struct {
	Diff string `json:"diff"`
	// BehindCounts is the number of commits each repository's task branch is
	// behind its target, by the name of the folder. Those up to date are left
	// out.
	BehindCounts map[string]int `json:"behind_counts"`
}

// DiffOf returns what a task has changed. It is kept: that of a task that has ended for good
// (done, cancelled or archived) for ever, and that of any other one for constants.DiffCacheTTL
// (10 s), and both only until the task changes.
func (b *Board) DiffOf(ctx context.Context, id uuid.UUID) (DiffCacheEntry, *Refusal) {
	task, err := b.Store.GetTask(ctx, id)
	if err != nil {
		return DiffCacheEntry{}, &Refusal{Failure: FailTaskNotFound, Cause: err}
	}
	if len(task.WorktreePaths) == 0 {
		return newDiffCacheEntry(TaskDiff{BehindCounts: map[string]int{}}, task), nil
	}

	if entry, ok := b.diffCache.get(id, task.UpdatedAt); ok {
		return entry, nil
	}

	task, patches, err := b.readPatches(ctx, task)
	if err != nil {
		return DiffCacheEntry{}, &Refusal{Failure: FailTaskDiff, Cause: err}
	}
	var combined strings.Builder
	for _, p := range patches {
		if len(task.WorktreePaths) > 1 {
			fmt.Fprintf(&combined, "=== %s ===\n", filepath.Base(p.Folder))
		}
		combined.WriteString(p.Diff)
	}
	behindCounts := make(map[string]int)
	for repoPath := range task.WorktreePaths {
		if n, err := b.CountBehind(ctx, task, repoPath); err == nil && n > 0 {
			behindCounts[filepath.Base(repoPath)] = n
		}
	}

	entry := newDiffCacheEntry(TaskDiff{Diff: combined.String(), BehindCounts: behindCounts}, task)
	// The worktrees of a task that works, or is being synced, change all the time.
	if task.Status != store.TaskStatusInProgress {
		b.diffCache.set(id, entry)
	}
	return entry, nil
}

// HasFolder reports whether a path is one of the folders of the workspace. A
// request names the folder it is about, and may not name any other.
func (b *Board) HasFolder(path string) bool {
	return slices.Contains(b.Folders(), path)
}
