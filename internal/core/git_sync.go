// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"fmt"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// FailGitFetch is a remote that cannot be asked for what is new.
var FailGitFetch = failure.New(failure.Fault, "git_fetch_failed",
	"The fetch failed. Check your connection and your access to the remote repository.")

// SyncBranch does what the person has asked for with one press. It goes on when the page is closed.
func (b *Board) SyncBranch(ctx context.Context, do func(context.Context, runner.BranchSync) (runner.Synced, error), s runner.BranchSync) (runner.Synced, error) {
	s.Workspace = b.key
	s.Begin = func(ctx context.Context, conflict runner.SyncWork) error {
		return b.resolveInTask(ctx, conflict)
	}
	return do(context.WithoutCancel(ctx), s)
}

// resolveInTask makes the task for a branch that conflicts with its remote. Pressing Sync has
// accepted it: it is merged by itself unless its agent finds something that a person has to decide.
func (b *Board) resolveInTask(ctx context.Context, conflict runner.SyncWork) error {
	branch, onto := conflict.Syncs.Branch, conflict.Syncs.Remote()
	opts := store.TaskCreateOptions{
		ID: conflict.ID, Work: conflict.Work, Syncs: &conflict.Syncs, Project: project.First, CreatedBy: PersonIn(ctx),
		Title: fmt.Sprintf("Sync %s with %s", branch, onto),
		// The agent would otherwise try to bring the branch of the person up to date itself.
		Prompt: fmt.Sprintf("%[1]s of %[2]s and %[3]s have both changed, with conflicts. The branch that is checked out here has the commits that only this computer has. "+
			"They go on top of %[3]s, with the conflicts resolved.\n\nStay on this branch, and do not push. %[1]s and the remote are updated when this task is merged.",
			branch, filepath.Base(conflict.Syncs.Folder), onto),
	}
	_, err := b.createWithWork(ctx, work.Accept, opts)
	return err
}
