// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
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
	if task.Status == store.TaskStatusDone || task.Status == store.TaskStatusCancelled {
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
		files, err := changedIn(ctx, task, folder)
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

// changedIn lists the files of a worktree that differ from what the work is built
// on, committed or not.
func changedIn(ctx context.Context, task *store.Task, folder string) ([]string, error) {
	worktree := task.WorktreePaths[folder]
	c := workcopy.Copy{Folder: folder, Dir: worktree}
	var base string
	var err error
	if foldercopy.Is(worktree) { // its first commit is the folder as the task found it
		base, err = cmdexec.Git(worktree, "rev-list", "--max-parents=0", "HEAD").WithContext(ctx).Output()
	} else {
		base, err = ForkPoint(ctx, task, folder)
	}
	if err != nil {
		return nil, fmt.Errorf("find what the work is built on: %w", err)
	}
	reads := [][]string{
		{"diff", "--name-only", "-z", "--no-renames", base, "--"},
		{"ls-files", "-z", "--others", "--exclude-standard"},
	}
	if c.State() == workcopy.Away {
		content, err := c.Content(ctx)
		if err != nil {
			return nil, err
		}
		reads = [][]string{{"diff", "--name-only", "-z", "--no-renames", base, content, "--"}}
	}
	var files []string
	for _, args := range reads {
		// Separated by NUL, because git quotes unusual names in a list by line.
		out, err := cmdexec.Git(workcopy.At(worktree), args...).WithContext(ctx).OutputBytes()
		if err != nil {
			return nil, fmt.Errorf("git %s: %w", args[0], err)
		}
		for name := range strings.SplitSeq(string(out), "\x00") {
			if name != "" && !strings.HasSuffix(name, "/") { // a repository inside the worktree
				files = append(files, name)
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

// tellOfSharedFiles tells a task that works, and every other one that works, which
// files both of them change. That is the earliest sign of a conflict.
func (r *Runner) tellOfSharedFiles(ctx context.Context, h home, id uuid.UUID, fresh bool) {
	all := neighbours(ctx, h.store, id, false)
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
