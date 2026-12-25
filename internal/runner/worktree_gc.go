// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/envutil"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// repairWorktrees rebuilds the worktrees that tasks under way have lost, in
// every open workspace, and notes it on the task. A worktree whose work cannot
// be found stays as it is; the next run or commit of its task fails and says
// so.
func (r *Runner) repairWorktrees(ctx context.Context) {
	for _, h := range r.homes() {
		for _, status := range []store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusCommitting} {
			tasks, err := h.store.ListTasksByStatus(ctx, status)
			if err != nil {
				logger.Runner.Warn("worktree health: list tasks", "status", status, "error", err)
				continue
			}
			for _, task := range tasks {
				if task.BranchName == "" || !brokenWorktree(task) {
					continue
				}
				if _, _, err := r.EnsureTaskWorktrees(task.ID, task.WorktreePaths, task.BranchName); err != nil {
					logger.Runner.Warn("worktree health: restore failed", "task", task.ID, "error", err)
					continue
				}
				r.recordIn(h.store, task.ID).note("The working copy was damaged or missing and is restored.")
				if r.reg != nil {
					r.reg.Counter("wallfacer_worktree_restorations_total",
						"Total number of task worktrees restored by the health watcher.").Inc(nil)
				}
			}
		}
	}
}

// brokenWorktree reports whether a worktree of the task is gone or has lost its
// link to the repository.
func brokenWorktree(task store.Task) bool {
	for _, path := range task.WorktreePaths {
		if !onDisk(path) || !isWorktreeRoot(path) {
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

// CollectWorktrees collects the worktrees of the tasks that are over, in
// every open workspace. A folder of a task that no open workspace knows stays:
// its workspace may be closed.
func (r *Runner) CollectWorktrees() {
	r.collectAllWorktrees(r.shutdownCtx)
}

func (r *Runner) collectAllWorktrees(ctx context.Context) {
	for _, h := range r.homes() {
		r.collectWorktrees(ctx, h.store)
	}
}

// discardWork stops the agents of all tasks of a store and removes their
// worktrees and branches, for a workspace that is deleted. The commit of a task
// that is being merged goes on, and removes its worktrees itself.
func (r *Runner) discardWork(s *store.Store) {
	ctx := context.WithoutCancel(r.shutdownCtx)
	tasks, err := s.ListTasks(ctx, true)
	if err != nil {
		logger.Runner.Warn("discard work: list tasks", "error", err)
	}
	deleted, err := s.ListDeletedTasks(ctx)
	if err != nil {
		logger.Runner.Warn("discard work: list deleted tasks", "error", err)
	}
	for _, task := range append(tasks, deleted...) {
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
			r.worktreeMu.Lock()
			r.cleanupWorktrees(r.recordIn(s, task.ID), task.WorktreePaths, task.BranchName)
			r.worktreeMu.Unlock()
		}
	}
}

// collectWorktrees removes the worktrees of the tasks of one store that are
// over: cancelled and deleted ones, whose work was given up, and those done,
// unless a worktree holds work that is nowhere else. An archived task that
// failed keeps its worktrees, because it can come back.
func (r *Runner) collectWorktrees(ctx context.Context, s *store.Store) {
	entries, err := os.ReadDir(r.worktreesDir)
	if err != nil && !os.IsNotExist(err) {
		logger.Runner.Warn("worktree collection: read the folder of worktrees", "error", err)
	}
	if len(entries) == 0 {
		return
	}
	deleted, err := s.ListDeletedTasks(ctx)
	if err != nil {
		logger.Runner.Warn("worktree collection: list deleted tasks", "error", err)
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		id, err := uuid.Parse(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		if i := slices.IndexFunc(deleted, func(t store.Task) bool { return t.ID == id }); i >= 0 {
			r.worktreeMu.Lock()
			r.cleanupWorktrees(r.recordIn(s, id), deleted[i].WorktreePaths, deleted[i].BranchName)
			r.worktreeMu.Unlock()
			continue
		}
		r.collectTask(r.recordIn(s, id))
	}
}

// collectTask removes the worktrees of one task if it is over. The task is read
// under the lock that a run takes to set its worktrees up, so one that starts
// again keeps them.
func (r *Runner) collectTask(t taskRecord) {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()
	task, err := t.store.GetTask(t.ctx, t.id)
	if err != nil {
		return // a task of another workspace, the only reason not to find it
	}
	switch task.Status {
	case store.TaskStatusCancelled:
	case store.TaskStatusDone:
		for repo := range task.WorktreePaths {
			if err := checkSaved(*task, repo); err != nil {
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

// checkSaved returns the work that would be lost, if any, with the task's
// worktree and branch of repo.
func checkSaved(task store.Task, repo string) error {
	worktree := task.WorktreePaths[repo]
	if !gitutil.IsGitRepo(repo) || !gitutil.HasCommits(repo) {
		if !onDisk(worktree) {
			return nil
		}
		return checkCopied(task, repo)
	}
	var refs []string
	if onDisk(worktree) {
		if err := checkClean(repo, worktree); err != nil {
			return err
		}
		head, err := gitutil.GetCommitHash(worktree)
		if err != nil {
			return fmt.Errorf("read the commit of the worktree of %s: %w", repo, err)
		}
		refs = append(refs, head)
	}
	if cmdexec.Git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+task.BranchName).Run() == nil {
		refs = append(refs, "refs/heads/"+task.BranchName)
	}
	for _, ref := range refs {
		out, err := cmdexec.Git(repo, "rev-list", "--count", ref, "--not", "--exclude="+task.BranchName, "--branches", "--remotes").Output()
		if err != nil {
			return gitFailure("git rev-list", repo, err, out)
		}
		if out != "0" {
			return fmt.Errorf("no other branch of %s has the %s commit(s) of %s", repo, out, ref)
		}
	}
	return nil
}

// checkClean returns an error for a worktree with uncommitted changes.
func checkClean(repo, worktree string) error {
	if err := checkWorktree(repo, worktree); err != nil {
		return err
	}
	out, err := cmdexec.Git(worktree, "status", "--porcelain").Combined()
	if err != nil {
		return gitFailure("git status", repo, err, out)
	}
	if out != "" {
		return fmt.Errorf("the worktree of %s has uncommitted changes", repo)
	}
	return nil
}

// checkCopied returns an error when the copy of a folder that is no repository
// holds something that was not copied back.
func checkCopied(task store.Task, repo string) error {
	worktree := task.WorktreePaths[repo]
	if err := checkClean(repo, worktree); err != nil {
		return err
	}
	head, err := gitutil.GetCommitHash(worktree)
	if err != nil {
		return fmt.Errorf("read the commit of the copy of %s: %w", repo, err)
	}
	if head != task.CommitHashes[repo] {
		return fmt.Errorf("the changes to the copy of %s were not copied back", repo)
	}
	return nil
}

// StartWorktreeGC collects worktrees once a day, or at the interval that
// WALLFACER_WORKTREE_GC_INTERVAL names (such as "6h"), until ctx ends.
func (r *Runner) StartWorktreeGC(ctx context.Context) {
	interval := envutil.Duration("WALLFACER_WORKTREE_GC_INTERVAL", constants.DefaultWorktreeGCInterval)
	r.every(ctx, "worktree-gc", interval, r.collectAllWorktrees)
}
