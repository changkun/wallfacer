// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// RecoverOrphanedTasks settles the tasks of a store that were under way when
// the server stopped. Their agents ended with it.
//
//   - A task in progress waits for its user, who sees what there is. Without
//     its worktree it fails.
//   - A task that was committing is done when every repository holds its work,
//     and fails otherwise. Its worktrees stay, and the commit can run again.
//
// The worktrees of tasks that are over are collected at the end.
func (r *Runner) RecoverOrphanedTasks(ctx context.Context, s *store.Store) {
	tasks, err := s.ListTasks(ctx, true)
	if err != nil {
		logger.Recovery.Error("list tasks", "error", err)
		return
	}
	for _, task := range tasks {
		switch task.Status {
		case store.TaskStatusCommitting:
			recoverCommit(r.recordIn(s, task.ID), task)
		case store.TaskStatusInProgress:
			recoverRun(r.recordIn(s, task.ID), task)
		}
	}
	r.collectWorktrees(ctx, s)
}

func recoverRun(t taskRecord, task store.Task) {
	if missing := missingWorktrees(task); len(missing) > 0 {
		t.check("the failure category", t.store.SetTaskFailureCategory(t.ctx, task.ID, store.FailureCategoryWorktree))
		t.event(store.EventTypeError, map[string]string{"error": "The server was restarted, and the working copy of the task is gone for " + strings.Join(missing, ", ") + "."})
		_ = t.force(store.TaskStatusFailed, store.TriggerRecovery) // logged; the next start tries again
		return
	}
	if task.IsTestRun {
		// It ended without a verdict, and can be started again.
		t.check("the end of a test", t.store.UpdateTaskTestRun(t.ctx, task.ID, false, ""))
	}
	if t.force(store.TaskStatusWaiting, store.TriggerRecovery) == nil {
		t.note("The server was restarted while the agent worked. The agent has ended; read what it did, then reply to it or finish the task.")
	}
}

func recoverCommit(t taskRecord, task store.Task) {
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		if err := checkLanded(task, repo); err != nil {
			t.event(store.EventTypeError, map[string]string{"error": "The server was restarted during the commit: " + err.Error()})
			_ = t.force(store.TaskStatusFailed, store.TriggerRecovery) // logged; the next start tries again
			return
		}
	}
	if t.force(store.TaskStatusDone, store.TriggerRecovery) == nil {
		t.note("The server was restarted after the work was merged.")
	}
}

// missingWorktrees returns the repositories whose worktree is not on disk.
func missingWorktrees(task store.Task) []string {
	var missing []string
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		if !onDisk(task.WorktreePaths[repo]) {
			missing = append(missing, repo)
		}
	}
	return missing
}

// checkLanded returns why the work of a task is not, or not provably, on the
// main branch of repo.
func checkLanded(task store.Task, repo string) error {
	worktree := task.WorktreePaths[repo]
	if !onDisk(worktree) {
		// A commit removes the worktrees after it stored what it merged.
		if task.CommitHashes[repo] == "" && task.BaseCommitHashes[repo] == "" {
			return fmt.Errorf("the worktree of %s is gone and no merge is on record", repo)
		}
		return nil
	}
	if !gitutil.IsGitRepo(repo) || !gitutil.HasCommits(repo) {
		return checkCopied(task, repo)
	}
	if err := checkClean(repo, worktree); err != nil {
		return err
	}
	main, err := gitutil.DefaultBranch(repo)
	if err != nil {
		return fmt.Errorf("the main branch of %s: %w", repo, err)
	}
	ahead, err := gitutil.HasCommitsAheadOf(worktree, main)
	if err != nil {
		return fmt.Errorf("compare the work with %s in %s: %w", main, repo, err)
	}
	if ahead {
		return fmt.Errorf("%s in %s does not have the work yet", main, repo)
	}
	return nil
}
