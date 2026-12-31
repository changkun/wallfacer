// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/envvar"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// repairWorktrees rebuilds the working copies that tasks under way have lost, in every open
// workspace, and notes it on the task. One whose work cannot be found stays as it is; the next
// run or commit of its task fails and says so.
func (r *Runner) repairWorktrees(ctx context.Context) {
	for _, h := range r.homes() {
		for _, task := range h.store.ListWork(ctx, store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusCommitting) {
			if task.BranchName == "" || !brokenWorktree(ctx, task) {
				continue
			}
			if _, _, err := r.EnsureTaskWorktrees(task.ID, task.WorktreePaths, task.BranchName); err != nil {
				logger.Runner.Warn("worktree health: restore failed", "task", task.ID, "error", err)
				continue
			}
			r.recordIn(h.store, task.ID).note("The working copy was damaged or missing and has been restored.")
			if r.reg != nil {
				r.reg.Counter("wallfacer_worktree_restorations_total",
					"Total number of task worktrees restored by the health watcher.").Inc(nil)
			}
		}
	}
}

// brokenWorktree reports whether the files of a working copy of the task are gone or have lost
// the link to their repository.
func brokenWorktree(ctx context.Context, task store.Task) bool {
	for _, dir := range task.WorktreePaths {
		switch (workcopy.Copy{Dir: dir}).State() {
		case workcopy.Here:
		case workcopy.Away: // on purpose, unless something works there
			if task.Status != store.TaskStatusWaiting {
				return true
			}
		case workcopy.Lost: // that of a folder without a repository has none beside it
			if !onDisk(dir) || !gitfolder.IsTop(ctx, dir) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// StartWorktreeHealthWatcher repairs worktrees at once and then every two
// minutes, until ctx ends.
func (r *Runner) StartWorktreeHealthWatcher(ctx context.Context) {
	r.repairWorktrees(ctx)
	r.every(ctx, "worktree-health", constants.DefaultWorktreeHealthInterval, r.repairWorktrees)
}

// every calls fn at each interval until ctx ends. Shutdown waits for it.
func (r *Runner) every(ctx context.Context, label string, interval time.Duration, fn func(context.Context)) {
	if !r.backgroundWg.Add(label) {
		return
	}
	defer r.backgroundWg.Done(label)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fn(ctx)
		}
	}
}

// collectAllWorktrees collects the worktrees of the tasks that are over, in
// every open workspace. A folder of a task that no open workspace knows stays:
// its workspace may be closed.
func (r *Runner) collectAllWorktrees(ctx context.Context) {
	for _, h := range r.homes() {
		r.collectWorktrees(ctx, h.store)
	}
}

// discardWork ends the previews of a workspace that is deleted, stops the agents of
// all its tasks and removes their worktrees and branches. The commit of a task
// that is being merged goes on, and removes its worktrees itself.
func (r *Runner) discardWork(workspace string, s *store.Store) {
	r.previews.StopOf(workspace)
	ctx := context.WithoutCancel(r.shutdownCtx)
	for _, task := range append(s.ListWork(ctx), s.ListDeletedWork(ctx)...) {
		switch task.Status {
		case store.TaskStatusCommitting:
			continue
		case store.TaskStatusInProgress:
			if err := s.CancelTask(ctx, task.ID); err != nil {
				logger.Runner.Warn("discard work: cancel the task", "task", task.ID, "error", err)
			}
			r.StopAgents(task.ID)
		}
		if len(task.WorktreePaths) > 0 {
			unlock := r.copies.Lock(task.ID)
			r.cleanupWorktrees(r.recordIn(s, task.ID), task.WorktreePaths, task.BranchName)
			unlock()
		}
	}
}

// collectWorktrees removes the worktrees of the tasks of one store that are
// over: cancelled and deleted ones, whose work was given up, and those done,
// unless a worktree holds work that is nowhere else. An archived task that
// failed keeps its worktrees, because it can come back.
func (r *Runner) collectWorktrees(ctx context.Context, s *store.Store) {
	entries, err := folderlist.Read(r.worktreesDir)
	if err != nil {
		logger.Runner.Warn("worktree collection: read the folder of worktrees", "error", err)
	}
	if len(entries) == 0 {
		return
	}
	deleted := s.ListDeletedWork(ctx)
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		id, err := uuid.Parse(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		if i := slices.IndexFunc(deleted, func(t store.Task) bool { return t.ID == id }); i >= 0 {
			unlock := r.copies.Lock(id)
			r.cleanupWorktrees(r.recordIn(s, id), deleted[i].WorktreePaths, deleted[i].BranchName)
			unlock()
			continue
		}
		r.collectTask(r.recordIn(s, id))
	}
}

// collectTask removes the worktrees of one task if it is over. The task is read
// under the lock that a run takes to set its worktrees up, so one that starts
// again keeps them.
func (r *Runner) collectTask(t taskRecord) {
	defer r.copies.Lock(t.id)()
	task, err := t.store.GetTask(t.ctx, t.id)
	if err != nil {
		return // a task of another workspace, the only reason not to find it
	}
	switch task.Status {
	case store.TaskStatusCancelled:
	case store.TaskStatusDone:
		for repo, dir := range task.WorktreePaths {
			err := checkSaved(t.ctx, *task, repo)
			if err == nil && !hasCopy(dir) && r.hasCopyOf(t.id, dir) {
				err = fmt.Errorf("the working copy of %s is not at %s, where the task has it", repo, dir)
			}
			if err != nil {
				logger.Runner.Warn("a worktree of a finished task holds work that is nowhere else and stays", "task", t.id, "error", err)
				return
			}
		}
	default:
		return
	}
	logger.Runner.Info("removing the worktrees of a finished task", "task", t.id, "status", task.Status)
	r.cleanupWorktrees(t, task.WorktreePaths, task.BranchName)
}

// onDisk reports whether path is there. A path that cannot be looked at counts
// as there, so that nobody takes its content for lost.
func onDisk(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

// hasCopy reports whether something of a working copy is at dir.
func hasCopy(dir string) bool {
	return onDisk(dir) || (workcopy.Copy{Dir: dir}).State() != workcopy.Lost
}

// hasCopyOf reports whether a task still has something of the working copy that it knows as dir. A
// path that does not lead to it any more, such as one through a link that is gone, is no proof that
// it is gone too.
func (r *Runner) hasCopyOf(task uuid.UUID, dir string) bool {
	return hasCopy(dir) || hasCopy(filepath.Join(r.copiesOf(task), filepath.Base(dir)))
}

// checkSaved returns the work that would be lost, if any, with the task's working copy of
// repo.
func checkSaved(ctx context.Context, task store.Task, repo string) error {
	c := workcopy.Copy{Folder: repo, Dir: task.WorktreePaths[repo]}
	switch c.State() {
	case workcopy.Here, workcopy.Unlinked:
		if err := checkClean(ctx, repo, c.Dir); err != nil {
			return err
		}
	case workcopy.Away: // what was not committed is a commit then
	default:
		if !onDisk(c.Dir) {
			return nil
		}
		if foldercopy.Is(c.Dir) {
			return checkCopied(ctx, task, repo)
		}
		return fmt.Errorf("the worktree of %s is of an earlier version and could not be taken over", repo)
	}
	head, err := c.Content(ctx)
	if err != nil {
		return err
	}
	if known, err := gitref.Tip(ctx, repo, head); err != nil {
		return err
	} else if known != "" {
		alone, err := gitbranch.Alone(ctx, repo, head)
		if err != nil || alone == 0 {
			return err
		}
	}
	return fmt.Errorf("no branch of %s has the commit %s", repo, head)
}

// checkClean returns an error for a worktree with uncommitted changes.
func checkClean(ctx context.Context, repo, worktree string) error {
	if err := checkWorktree(ctx, repo, worktree); err != nil {
		return err
	}
	changed, err := gitchanges.Any(ctx, worktree)
	if err != nil {
		return gitFailure("git status", repo, err, "")
	}
	if changed {
		return fmt.Errorf("the worktree of %s has uncommitted changes", repo)
	}
	return nil
}

// checkCopied returns an error when the copy of a folder that is no repository
// holds something that was not copied back.
func checkCopied(ctx context.Context, task store.Task, repo string) error {
	worktree := task.WorktreePaths[repo]
	if err := checkClean(ctx, repo, worktree); err != nil {
		return err
	}
	head, err := gitref.Tip(ctx, worktree, "HEAD")
	if err == nil && head == "" {
		err = errors.New("it has none")
	}
	if err != nil {
		return fmt.Errorf("read the commit of the copy of %s: %w", repo, err)
	}
	if head != task.CommitHashes[repo] {
		return fmt.Errorf("the changes to the copy of %s were not copied back", repo)
	}
	return nil
}

// StartWorktreeGC collects worktrees and puts idle files away once a day, or at the interval that
// WALLFACER_WORKTREE_GC_INTERVAL names (such as "6h"), until ctx ends.
func (r *Runner) StartWorktreeGC(ctx context.Context) {
	r.deleteRemoved()
	interval := envvar.Or("WALLFACER_WORKTREE_GC_INTERVAL", constants.DefaultWorktreeGCInterval, time.ParseDuration)
	r.every(ctx, "worktree-gc", interval, func(ctx context.Context) {
		r.collectAllWorktrees(ctx)
		for _, h := range r.homes() {
			r.putIdleFilesAway(ctx, h.store)
		}
	})
}
