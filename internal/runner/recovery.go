// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
)

// RecoverOrphanedTasks settles the tasks of a store that were under way when
// the server stopped. Their agents ended with it.
//
//   - A task in progress waits for its user, who sees what there is. Without
//     its worktree it fails.
//   - A task that was landing stays in the line, see [Runner.KeepLine].
//
// The worktrees of tasks that are over are collected at the end.
func (r *Runner) RecoverOrphanedTasks(ctx context.Context, s *store.Store) {
	tasks := s.ListTasks(ctx, true)
	for _, task := range tasks {
		if task.Status == store.TaskStatusInProgress {
			recoverRun(ctx, r.recordIn(s, task.ID), task)
		}
	}
	r.collectWorktrees(ctx, s)
}

func recoverRun(ctx context.Context, t taskRecord, task store.Task) {
	if missing := missingWorktrees(task); len(missing) > 0 {
		t.check("the failure category", t.store.SetTaskFailureCategory(t.ctx, task.ID, store.FailureCategoryWorktree))
		t.event(store.EventTypeError, map[string]string{"error": "The server was restarted, and the working copy of the task is gone for " + strings.Join(missing, ", ") + "."})
		_ = t.force(store.TaskStatusFailed, store.TriggerRecovery) // logged; the next start tries again
		return
	}
	for _, worktree := range task.WorktreePaths {
		if !foldercopy.Is(worktree) { // a sync may have stopped in the middle
			t.check("the end of a sync", errors.Join(gitbranch.Unlock(ctx, worktree), gitbranch.Unpark(ctx, worktree)))
		}
	}
	if task.IsTestRun {
		// It ended without a verdict, and can be started again.
		t.check("the end of a test", t.store.UpdateTaskTestRun(t.ctx, task.ID, false, ""))
	}
	if t.force(store.TaskStatusWaiting, store.TriggerRecovery) == nil {
		t.note("The server was restarted while the agent worked. The agent has ended; read what it did, then reply to it or finish the task.")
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
