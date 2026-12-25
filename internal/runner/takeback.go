// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
)

// TakenBack is what git could do to take work back.
type TakenBack struct {
	store.Work // empty when there was nothing left to undo
	// Conflicts has the files that later work has changed as well, by folder. In
	// these folders nothing is undone yet.
	Conflicts map[string][]string
}

// TakeBack undoes the work that a task has landed, in worktrees for a new task with
// the given ID that the caller creates. No agent runs, and nothing outside of the
// worktrees changes. A folder counts when it is in the workspace and its branch still
// has the work.
func (r *Runner) TakeBack(ctx context.Context, id uuid.UUID, task *store.Task) (TakenBack, error) {
	done := TakenBack{Conflicts: map[string][]string{}, Work: store.Work{
		Branch: branchOf(id), Worktrees: map[string]string{}, Targets: map[string]string{},
	}}
	h, undone := r.homeOf(task.ID), false
	for folder, worktree := range r.planWorktrees(id, h.folders) {
		did, err := r.takeBackIn(ctx, h, task, folder, worktree, done)
		if err != nil {
			r.CleanupWorktrees(id, done.Worktrees, done.Branch)
			return TakenBack{}, fmt.Errorf("take back the work in %s: %w", folder, err)
		}
		undone = undone || did
	}
	if !undone && len(done.Conflicts) == 0 {
		r.CleanupWorktrees(id, done.Worktrees, done.Branch)
		return TakenBack{}, nil
	}
	return done, nil
}

// takeBackIn undoes the work in one folder, adds to done what is there afterwards,
// and reports whether there was something to undo.
func (r *Runner) takeBackIn(ctx context.Context, h home, task *store.Task, folder, worktree string, done TakenBack) (bool, error) {
	target, start, err := r.whereToTakeBack(ctx, h, task, folder)
	if err != nil || start == "" {
		return false, err
	}
	done.Worktrees[folder], done.Targets[folder] = worktree, target
	if err := r.beginAt(ctx, folder, worktree, done.Branch, start); err != nil {
		return false, err
	}
	from, to := task.BaseCommitHashes[folder], task.CommitHashes[folder]
	message := fmt.Sprintf("Revert %q\n\nThis takes back the commits after %s up to %s.", task.Label(), short(from), short(to))
	did, err := gitbranch.Undo(ctx, worktree, from, to, message)
	if conflict, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		done.Conflicts[folder] = conflict.Files
		return false, nil
	}
	return did, err
}

// whereToTakeBack returns the branch that has the work of a task in a folder, and
// the commit to begin at, or "" when there is nothing to take back.
func (r *Runner) whereToTakeBack(ctx context.Context, h home, task *store.Task, folder string) (target, start string, err error) {
	from, to := task.BaseCommitHashes[folder], task.CommitHashes[folder]
	if from == "" || from == to || !gitutil.IsGitRepo(folder) {
		return "", "", nil
	}
	if target, err = Target(task, folder); err != nil {
		return "", "", err
	}
	at, err := readTips(ctx, folder, target)
	if err != nil {
		return "", "", err
	}
	if known, err := gitbranch.Tip(ctx, folder, to); err != nil || known == "" {
		return "", "", err // the history was written anew
	}
	// The remote first, where the way back has to go. It can be behind this computer.
	for _, tip := range slices.Backward(at.that(r.wayOf(h, folder))) {
		if has, err := gitbranch.Has(ctx, folder, tip, to); err != nil || has {
			return target, tip, err
		}
	}
	return "", "", nil
}

// beginAt makes a worktree on a new branch that starts at a commit, whatever the
// repository has checked out.
func (r *Runner) beginAt(ctx context.Context, folder, worktree, branch, commit string) error {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()
	if err := gitbranch.Create(ctx, folder, branch, commit); err != nil {
		return err
	}
	_, err := ensureWorktree(folder, worktree, branch, false)
	return err
}
