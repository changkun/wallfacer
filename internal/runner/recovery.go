// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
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
	r.adoptWorktrees(ctx, s)
	tasks := s.ListTasks(ctx, true)
	for _, task := range tasks {
		if task.Status == store.TaskStatusInProgress {
			r.movePictures(task.ID, task.WorktreePaths)
			recoverRun(ctx, r.recordIn(s, task.ID), task)
		}
	}
	r.sendWhatIsLeft(tasks, s)
	r.collectWorktrees(ctx, s)
}

func recoverRun(ctx context.Context, t taskRecord, task store.Task) {
	t.cutOff()
	if !task.IsTestRun {
		t.evidenceIsOld()
	}
	if missing := missingWorktrees(task); len(missing) > 0 {
		t.failsFor(store.FailureCategoryWorktree)
		t.event(store.EventTypeError, map[string]string{"error": "The server was restarted, and the working copy of the task is gone for " + strings.Join(missing, ", ") + "."})
		_ = t.force(store.TaskStatusFailed, store.TriggerRecovery) // logged; the next start tries again
		return
	}
	for folder, dir := range task.WorktreePaths {
		if c := (workcopy.Copy{Folder: folder, Dir: dir}); c.State() != workcopy.Lost { // a sync may have stopped in the middle
			t.check("the end of a sync", errors.Join(c.Open(ctx), workcopy.Unlock(ctx, dir), gitbranch.Unpark(ctx, dir)))
		}
	}
	if task.IsTestRun {
		// It ended without a verdict, and can be started again.
		t.endTest()
	}
	if t.force(store.TaskStatusWaiting, store.TriggerRecovery) == nil {
		t.note("The server restarted while the agent was working, and the agent was stopped. Check its work, then message it or accept the task.")
	}
}

// missingWorktrees returns the folders whose working copy is gone.
func missingWorktrees(task store.Task) []string {
	var missing []string
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		dir := task.WorktreePaths[repo]
		if !onDisk(dir) && (workcopy.Copy{Folder: repo, Dir: dir}).State() == workcopy.Lost {
			missing = append(missing, repo)
		}
	}
	return missing
}
