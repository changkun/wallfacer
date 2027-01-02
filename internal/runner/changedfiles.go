// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// changedFiles remembers which files each task has changed, because git reads a
// whole worktree to tell. Every task that is at work asks for all others.
type changedFiles struct {
	mu sync.Mutex
	of map[uuid.UUID]changedAt
}

type changedAt struct {
	updated time.Time // the task, when git was asked
	asked   time.Time
	files   []string
}

// filesOf returns the files that a task has changed and that are not merged, with
// the name of their folder when the workspace has several. fresh asks git again
// for a task whose agent works.
func (r *Runner) filesOf(ctx context.Context, h home, task *store.Task, fresh bool) []string {
	c := &r.changed
	c.mu.Lock()
	known, ok := c.of[task.ID]
	if task.Status.IsFinished() {
		delete(c.of, task.ID)
	}
	c.mu.Unlock()
	switch task.Status {
	case store.TaskStatusDone, store.TaskStatusCancelled, store.TaskStatusBacklog:
		return nil
	case store.TaskStatusInProgress:
		ok = ok && !fresh && time.Since(known.asked) < constants.ChangedFilesInterval
	default:
		ok = ok && known.updated.Equal(task.UpdatedAt)
	}
	if ok {
		return known.files
	}
	now := changedAt{updated: task.UpdatedAt, asked: time.Now()}
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		files, err := r.place.Work(task).Changed(ctx, folder)
		if err != nil {
			// The worktree can go or be moved by a rebase while git reads it. The
			// next look finds it in order.
			logger.Runner.Debug("list the files that a task has changed", "task", task.ID, "folder", folder, "error", err)
			continue
		}
		for _, file := range files {
			if len(h.folders) > 1 {
				file = filepath.Base(folder) + "/" + file
			}
			now.files = append(now.files, file)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.of == nil {
		c.of = map[uuid.UUID]changedAt{}
	}
	c.of[task.ID] = now
	return now.files
}

// tellOfSharedFiles tells a task that works, and every other one that works, which
// files both of them change. That is the earliest sign of a conflict.
func (r *Runner) tellOfSharedFiles(ctx context.Context, h home, id uuid.UUID, fresh bool) {
	all := h.store.ListTasks(ctx, false)
	self := slices.IndexFunc(all, func(t store.Task) bool { return t.ID == id })
	if self < 0 {
		return
	}
	for i := range all {
		other := &all[i]
		if i == self || other.Status != store.TaskStatusInProgress {
			continue
		}
		mine := r.filesOf(ctx, h, &all[self], fresh)
		theirs := r.filesOf(ctx, h, other, fresh)
		fresh = false // git was asked just now
		both := slices.DeleteFunc(slices.Clone(mine), func(file string) bool { return !slices.Contains(theirs, file) })
		if len(both) == 0 {
			continue
		}
		r.recordIn(h.store, id).sharesFiles(other, both)
		r.recordIn(h.store, other.ID).sharesFiles(&all[self], both)
	}
}
