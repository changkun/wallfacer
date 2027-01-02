// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// ErrFilesInUse is why the files of a task stay where they are, as one of [place.CopiedWork] is.
var ErrFilesInUse = errors.New("something works with the files of the task")

// uses counts who works with the files of a task outside of its runs, which its status tells.
type uses struct {
	mu sync.Mutex
	of map[uuid.UUID]int
}

func (u *uses) add(task uuid.UUID, n int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.of == nil {
		u.of = map[uuid.UUID]int{}
	}
	if u.of[task] += n; u.of[task] == 0 {
		delete(u.of, task)
	}
}

func (u *uses) any(task uuid.UUID) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.of[task] > 0
}

// UseFiles has the files of a task on the disk until release is called.
func (r *Runner) UseFiles(task *store.Task) (release func(), err error) {
	if len(task.WorktreePaths) == 0 {
		return func() {}, nil
	}
	r.uses.add(task.ID, 1) // first, so that they do not go in between
	release = sync.OnceFunc(func() { r.uses.add(task.ID, -1) })
	if _, _, err := r.EnsureTaskWorktrees(task.ID, task.WorktreePaths, task.BranchName); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// PutFilesAway deletes the files of a task's working copies until something needs them again.
// The repositories of the copies stay, with what was not committed, and only what git ignores
// is lost. The error is a [place.Unfinished] or a [place.Nested] when they could not bring the rest back.
func (r *Runner) PutFilesAway(ctx context.Context, taskID uuid.UUID) error {
	defer r.copies.Lock(taskID)()
	t := r.record(taskID)
	task, err := t.read()
	if err != nil {
		return err
	}
	return r.putFilesAway(ctx, t, task)
}

// putFilesAway is PutFilesAway for a caller that holds the lock of the task.
func (r *Runner) putFilesAway(ctx context.Context, t taskRecord, task *store.Task) error {
	dir := r.place.Room(t.id.String())
	if task.Status.IsAtWork() || r.uses.any(t.id) || r.previews.RunsIn(dir) {
		return ErrFilesInUse
	}
	left, err := r.place.Work(task).PutAway(ctx)
	defer r.deleteInBackground(ctx, left)
	if err != nil || left == "" {
		return err
	}
	r.previews.StopIn(dir) // none runs; what was installed for them is gone
	t.note("The files of the working copy were deleted to free disk space. The changes are kept and restored when the task continues. Files that git ignores, such as installed packages, are not.")
	return nil
}

// StartPuttingFilesAway puts away the files that nobody has needed for long when a workspace
// is opened, until ctx ends. The daily collection does so as well.
func (r *Runner) StartPuttingFilesAway(ctx context.Context) {
	r.atEveryOpening(ctx, func(h home) { r.putIdleFilesAway(ctx, h.store) })
}

// putIdleFilesAway puts away the files of the tasks of a store that are archived or with which
// nothing has happened for constants.FilesStayFor, unless something seems to be only there.
func (r *Runner) putIdleFilesAway(ctx context.Context, s *store.Store) {
	for _, listed := range s.ListWork(ctx) {
		if ctx.Err() != nil {
			return
		}
		if !r.place.Work(&listed).CanGo() {
			continue
		}
		func() {
			defer r.copies.Lock(listed.ID)()
			task, err := s.GetTask(ctx, listed.ID) // as it is under the lock
			if err != nil || !task.Archived && time.Since(task.UpdatedAt) < constants.FilesStayFor {
				return
			}
			err = r.nothingOnlyHere(ctx, task)
			if err == nil {
				err = r.putFilesAway(ctx, r.recordIn(s, task.ID), task)
			}
			switch {
			case err == nil:
				logger.Runner.Info("the files of an idle task are put away", "task", task.ID)
			case errors.Is(err, ErrFilesInUse), errors.Is(err, place.ErrFilesOnlyHere):
			default:
				logger.Runner.Info("the files of an idle task stay", "task", task.ID, "why", err)
			}
		}()
	}
}

// nothingOnlyHere fails when a copy has files that would be lost with it. Nobody has asked for
// these files to go, so a doubt keeps them.
func (r *Runner) nothingOnlyHere(ctx context.Context, task *store.Task) error {
	only, err := r.place.Work(task).OnlyHere(ctx)
	if err != nil {
		return err
	}
	for _, folder := range slices.Sorted(maps.Keys(only)) {
		return fmt.Errorf("only in the working copy of %s: %s", folder, strings.Join(only[folder], ", "))
	}
	return nil
}

// TaskFiles is what the working copies of a task take on the disk.
type TaskFiles struct {
	Task  uuid.UUID
	Bytes int64
	Here  bool // files are there that could be put away; else what is left is their repository
}

// DiskUse returns what the working copies of each task take, and what belongs to tasks that no
// open workspace knows. It reads every folder, which can take a few seconds.
func (r *Runner) DiskUse(ctx context.Context) (known []TaskFiles, others int64, err error) {
	sizes, others, err := r.place.Sizes(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, id := range slices.SortedFunc(maps.Keys(sizes), func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }) {
		task, err := r.homeOf(id).store.GetTask(ctx, id)
		if err != nil {
			others += sizes[id]
			continue
		}
		known = append(known, TaskFiles{Task: id, Bytes: sizes[id], Here: r.place.Work(task).CanGo()})
	}
	return known, others, nil
}
