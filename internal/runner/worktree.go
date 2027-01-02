// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// errWorkLost is a recorded working copy that is gone together with what it could be made from.
var errWorkLost = errors.New("the work of the task is gone")

// A task has a working copy of each folder of its workspace, see [place.Copies]. The lock of the task
// in r.copies is held while they are made, repaired or removed.

// EnsureTaskWorktrees makes the recorded working copies of a task usable again. One that is
// in order stays as it is, one that lost its link to its repository is linked again with its
// files in place, and one whose files are gone gets them from its repository. When that is
// gone too, the work is lost, and that is an error rather than a fresh copy.
func (r *Runner) EnsureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string) (map[string]string, string, error) {
	return r.ensureTaskWorktrees(taskID, existing, branchName, len(existing) == 0)
}

// ensureTaskWorktrees sets up or repairs the working copies in existing, or one for each
// folder of the workspace when existing is empty. startOver allows a copy that is gone to
// begin again: at the head of the repository, or at the target of a task whose work has
// landed there. That is right for a task that runs from its first turn, and for one that goes
// on after a landing.
//
// When one fails, those that this call has made are removed again and all others stay.
func (r *Runner) ensureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string, startOver bool) (map[string]string, string, error) {
	defer r.copies.Lock(taskID)()

	if branchName == "" {
		branchName = branchOf(taskID)
	}
	planned, t := existing, r.record(taskID)
	task, err := t.read()
	if err != nil {
		return nil, "", fmt.Errorf("read where the work begins: %w", err)
	}
	folders, begins, err := r.whereItBegins(t, task, len(existing) == 0)
	if err != nil {
		return nil, "", err
	}
	if len(planned) == 0 {
		if planned, err = r.place.Plan(taskID.String(), folders); err != nil {
			return nil, "", err
		}
		// What is there was made and not recorded, so no agent has worked in it. It would
		// begin at the commit of that day.
		r.dropCopies(t.ctx, planned, branchName)
	}
	targets, made := map[string]string{}, map[string]string{}
	err = func() error {
		for _, folder := range slices.Sorted(maps.Keys(planned)) {
			of := place.Origin{Branch: branchName, Target: task.Targets[folder], From: begins[folder].from, Begins: begins[folder].after}
			isNew, target, err := r.ensureCopy(t.ctx, folder, planned[folder], of, begins[folder], startOver)
			if err != nil {
				return err
			}
			if isNew {
				made[folder] = planned[folder]
			}
			if target != "" {
				targets[folder] = target
			}
		}
		if len(targets) == 0 {
			return nil
		}
		if err := t.store.SetTargets(t.ctx, taskID, targets); err != nil {
			return fmt.Errorf("store the branches that the work goes back onto: %w", err)
		}
		return nil
	}()
	if err != nil {
		r.dropCopies(t.ctx, made, branchName)
		return nil, "", err
	}
	return maps.Clone(planned), branchName, nil
}

// branchOf returns the name of the branch that a new task works on.
func branchOf(taskID uuid.UUID) string { return "task/" + taskID.String()[:8] }

// A beginning is where new work starts, and the branch that it goes back onto. The
// zero value is what the person has checked out.
type beginning struct {
	target, commit string
	from           string // the copy whose files a folder without a repository begins with; empty: the folder
	after          string // the commits up to commit that come after this one are work already; empty: none is
}

// whereItBegins returns the folders in which a task works, and where its work begins in those
// that are named. All of it is needed for new copies. A part needs it also to repair one, because
// it does not begin with what the person has.
func (r *Runner) whereItBegins(t taskRecord, task *store.Task, isNew bool) (folders []string, begins map[string]beginning, err error) {
	switch {
	case task.IsPart():
		begins, err = r.whereItsLeadIs(t, task)
		return slices.Sorted(maps.Keys(begins)), begins, err
	case !isNew:
		return nil, nil, nil
	}
	if task.Syncs != nil {
		begin, err := r.whereItSyncs(t.ctx, task.Syncs)
		return []string{task.Syncs.Folder}, map[string]beginning{task.Syncs.Folder: begin}, err
	}
	begins, err = r.whereItLanded(t, task)
	return r.homeOf(t.id).folders, begins, err
}

// whereItSyncs returns where a task begins that brings a branch and that of its remote together: at the
// last commit that only this computer has. All of those are its work, also when the person has taken
// them out of the branch meanwhile. Without the branch of the remote nothing says which they are.
func (r *Runner) whereItSyncs(ctx context.Context, s *store.Syncs) (beginning, error) {
	repo, begin := r.place.Repository(s.Folder), beginning{target: s.Branch, commit: s.Commit}
	there, err := repo.Commit(ctx, s.Onto)
	if err == nil && there != "" {
		begin.after, err = repo.Fork(ctx, s.Commit, there)
	}
	if err != nil {
		return beginning{}, fmt.Errorf("find where %s and its remote part: %w", s.Branch, err)
	}
	return begin, nil
}

// whereItsLeadIs returns where a part begins in each folder: at the last commit that the task has
// there which it is a part of. The repository of the person gets to have that commit, because the
// copy of the part borrows from it.
func (r *Runner) whereItsLeadIs(t taskRecord, part *store.Task) (map[string]beginning, error) {
	lead, err := t.store.GetTask(t.ctx, part.Part.Lead)
	if err != nil {
		return nil, fmt.Errorf("read the task that the part is of: %w", err)
	}
	if len(lead.WorktreePaths) == 0 {
		return nil, fmt.Errorf("%w: the task that the part is of has no working copy", errWorkLost)
	}
	// Whoever holds the locks of both has taken that of the part first.
	defer r.copies.Lock(lead.ID)()
	begins := map[string]beginning{}
	for folder, dir := range lead.WorktreePaths {
		begin := beginning{target: lead.Targets[folder], from: dir}
		if c := r.place.Copy(folder, dir); !c.Plain() {
			if begin.commit, err = c.Deliver(t.ctx); err != nil {
				return nil, err
			}
		}
		begins[folder] = begin
	}
	return begins, nil
}

// whereItLanded returns, by repository, where a task begins that goes on after its
// work has landed. That is a commit with this work, which only the remote has when the
// host has merged it and this computer is behind. There is none for any other task:
// when it starts anew, it begins at the branch that its person has checked out now.
func (r *Runner) whereItLanded(t taskRecord, task *store.Task) (map[string]beginning, error) {
	begins := map[string]beginning{}
	if len(task.Merges) == 0 {
		return begins, nil
	}
	h, landed := r.homeOf(t.id), task.LandedCommits()
	for repo, target := range task.Targets {
		at, err := r.place.Work(task).Target(t.ctx, repo)
		commit := ""
		if err == nil {
			commit, err = r.tipWith(t.ctx, h, task, repo, at, landed[repo])
		}
		if err != nil {
			return nil, fmt.Errorf("find where the work has landed in %s: %w", repo, err)
		}
		if commit = cmp.Or(commit, at.Here); commit != "" {
			begins[repo] = beginning{target: target, commit: commit}
		}
	}
	return begins, nil
}

// ensureCopy makes the copy of a folder at dir usable. A new one begins at begin, and target is the
// branch that its work goes back onto.
func (r *Runner) ensureCopy(ctx context.Context, folder, dir string, of place.Origin, begin beginning, startOver bool) (isNew bool, target string, err error) {
	c := r.place.Copy(folder, dir)
	err = c.Open(ctx, of)
	switch {
	case !errors.Is(err, place.ErrLost):
		return false, "", err
	case startOver:
		of.Target = begin.target
		target, err = c.Make(ctx, of, begin.commit)
		return err == nil, target, err
	case c.Plain():
		return false, "", fmt.Errorf("%w: the copy of %s is not at %s", errWorkLost, folder, dir)
	default:
		return false, "", fmt.Errorf("%w: %s has nothing of the working copy %s", errWorkLost, folder, dir)
	}
}

// refreshCopy readies a copy in which nothing works for what comes next: locks that a killed git
// has left go, its files are there, and it hears what is new in the folder of the person.
func (r *Runner) refreshCopy(t taskRecord, task *store.Task, folder string) error {
	defer r.copies.Lock(t.id)()
	return r.readyCopy(t, task, folder)
}

// readyCopy is refreshCopy for a caller that holds the lock of the task.
func (r *Runner) readyCopy(t taskRecord, task *store.Task, folder string) error {
	of := place.Origin{Branch: task.BranchName, Target: task.Targets[folder]}
	return r.place.Copy(folder, task.WorktreePaths[folder]).Refresh(t.ctx, of)
}

// adoptWorktrees makes working copies of all worktrees that the tasks of a store have from an
// earlier version, before anything works with them. The branches that such a version has left
// in the same repositories go too, unless they have the only copy of something.
func (r *Runner) adoptWorktrees(ctx context.Context, s *store.Store) {
	folders := map[string]bool{}
	for _, task := range s.ListTasks(ctx, true) {
		for folder, dir := range task.WorktreePaths {
			folders[folder] = true
			unlock := r.copies.Lock(task.ID)
			err := r.place.Copy(folder, dir).TakeOver(context.WithoutCancel(ctx), place.Origin{Branch: task.BranchName, Target: task.Targets[folder]})
			unlock()
			if err != nil {
				logger.Runner.Warn("a worktree of an earlier version stays as it is", "task", task.ID, "folder", folder, "error", err)
			}
		}
	}
	for folder := range folders {
		stay, err := r.place.DropBranches(ctx, folder)
		if err != nil {
			logger.Runner.Warn("the branches of an earlier version stay", "folder", folder, "error", err)
		}
		if len(stay) > 0 {
			logger.Runner.Info("branches of an earlier version have work that is nowhere else, and stay", "folder", folder, "branches", stay)
		}
	}
}

// CleanupWorktrees removes the working copies of a task with whatever they hold. A repository
// that git refuses to clean up is logged.
func (r *Runner) CleanupWorktrees(taskID uuid.UUID, worktreePaths map[string]string, branchName string) {
	defer r.copies.Lock(taskID)()
	r.cleanupWorktrees(r.record(taskID), worktreePaths, branchName)
}

// cleanupWorktrees is CleanupWorktrees for a caller that holds the lock of the task.
func (r *Runner) cleanupWorktrees(t taskRecord, worktreePaths map[string]string, branchName string) {
	if _, err := t.read(); err == nil { // one that was deleted, or not made after all, has no timeline
		defer t.span("worktree_cleanup", "worktree_cleanup")()
	}
	owner := t.id.String()
	// Before its files go, which fails on Windows while a program is in it.
	r.previews.StopIn(r.place.Room(owner))
	r.closeCopies(t.ctx, owner, worktreePaths, branchName)
}

// closeCopies removes the room of an owner. Its files are deleted in the background, which can take
// long.
func (r *Runner) closeCopies(ctx context.Context, owner string, copies map[string]string, branch string) {
	left, err := r.place.Close(ctx, owner, copies, branch)
	if err != nil {
		logger.Runner.Warn("something of the working copies stays", "of", owner, "error", err)
	}
	r.deleteInBackground(ctx, left)
}

// dropCopies removes some of the working copies of a task, whose others stay.
func (r *Runner) dropCopies(ctx context.Context, copies map[string]string, branch string) {
	for folder, dir := range copies {
		if err := r.place.Copy(folder, dir).Drop(ctx, branch); err != nil {
			logger.Runner.Warn("remove a working copy", "path", dir, "error", err)
		}
	}
}

// deleteInBackground deletes what is left of working copies, if anything is.
func (r *Runner) deleteInBackground(ctx context.Context, left place.Leftover) {
	const label = "remove-files"
	if left == "" || !r.backgroundWg.Add(label) {
		return // the server stops, and the next start deletes them
	}
	go func() {
		defer r.backgroundWg.Done(label)
		r.deleteLeftover(ctx, left)
	}()
}

// deleteLeftover goes on when the server stops, which waits for it.
func (r *Runner) deleteLeftover(ctx context.Context, left place.Leftover) {
	if err := r.place.Delete(context.WithoutCancel(ctx), left); err != nil {
		logger.Runner.Warn("files of a working copy could not be deleted, which the next start tries again", "folder", left, "error", err)
	}
}

// deleteRemoved deletes what a server has not come to before it stopped.
func (r *Runner) deleteRemoved(ctx context.Context) {
	all, err := r.place.Leftovers(ctx)
	if err != nil {
		logger.Runner.Warn("list the working copies that are to be deleted", "error", err)
	}
	for _, left := range all {
		r.deleteLeftover(ctx, left)
	}
}

// dropFolderWithoutWorktrees removes the folder of a task after a run in which its working
// copies were removed: the task was cancelled, or deleted with its workspace. The run may have
// described the board there once more, which nobody would remove.
func (r *Runner) dropFolderWithoutWorktrees(task uuid.UUID, worktrees map[string]string) {
	defer r.copies.Lock(task)()
	if owner := task.String(); !r.place.Has(owner, worktrees) {
		r.closeCopies(r.shutdownCtx, owner, nil, "")
	}
}
