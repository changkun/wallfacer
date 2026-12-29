// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Why the files of a task stay where they are.
var (
	ErrFilesInUse = errors.New("something works with the files of the task")
	// The copy of a folder without git has no repository that its files could come from again.
	ErrFilesOnlyHere = errors.New("the files of the task are nowhere else")
)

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
// is lost. The error is an [Unfinished] or a [Nested] when they could not bring the rest back.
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
	dir := r.copiesOf(t.id)
	if task.Status.IsAtWork() || r.uses.any(t.id) || r.previews.RunsIn(dir) {
		return ErrFilesInUse
	}
	here := filesHere(task)
	for _, c := range here {
		if foldercopy.Is(c.Dir) || !isRepository(c.Folder) {
			return ErrFilesOnlyHere
		}
		if err := canBeCommitted(ctx, c.Folder, c.Dir); err != nil {
			return err
		}
	}
	if len(here) == 0 {
		return nil
	}
	aside, err := os.MkdirTemp(r.worktreesDir, removedPrefix)
	if err != nil {
		return err
	}
	defer r.deleteInBackground(aside)
	for _, c := range here {
		if err := c.PutAway(ctx, aside); err != nil {
			return err
		}
	}
	r.previews.StopIn(dir) // none runs; what was installed for them is gone
	t.note("The files of the working copy were deleted to free disk space. The changes are kept and restored when the task continues. Files that git ignores, such as installed packages, are not.")
	return nil
}

// copiesOf returns the folder that has everything of a task's working copies.
func (r *Runner) copiesOf(task uuid.UUID) string {
	return filepath.Join(r.worktreesDir, task.String())
}

// filesHere returns the working copies of a task whose files are on the disk.
func filesHere(task *store.Task) []workcopy.Copy {
	var here []workcopy.Copy
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		if dir := task.WorktreePaths[folder]; onDisk(dir) {
			here = append(here, workcopy.Copy{Folder: folder, Dir: dir})
		}
	}
	return here
}

// StartPuttingFilesAway puts away the files that nobody has needed for long when a workspace
// is opened, until ctx ends. The daily collection does so as well.
func (r *Runner) StartPuttingFilesAway(ctx context.Context) {
	r.atEveryOpening(ctx, func(h home) { r.putIdleFilesAway(ctx, h.store) })
}

// putIdleFilesAway puts away the files of the tasks of a store that are archived or with which
// nothing has happened for constants.FilesStayFor, unless something seems to be only there.
func (r *Runner) putIdleFilesAway(ctx context.Context, s *store.Store) {
	for _, listed := range s.ListTasks(ctx, true) {
		if ctx.Err() != nil {
			return
		}
		if len(filesHere(&listed)) == 0 {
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
			case errors.Is(err, ErrFilesInUse), errors.Is(err, ErrFilesOnlyHere):
			default:
				logger.Runner.Info("the files of an idle task stay", "task", task.ID, "why", err)
			}
		}()
	}
}

// nothingOnlyHere fails when a copy has files that would be lost with it. Nobody has asked for
// these files to go, so a doubt keeps them.
func (r *Runner) nothingOnlyHere(ctx context.Context, task *store.Task) error {
	for _, c := range filesHere(task) {
		if foldercopy.Is(c.Dir) {
			return ErrFilesOnlyHere
		}
		only, err := c.OnlyHere(ctx)
		if err != nil {
			return fmt.Errorf("look for files that are only in the working copy of %s: %w", c.Folder, err)
		}
		if len(only) > 0 {
			return fmt.Errorf("only in the working copy of %s: %s", c.Folder, strings.Join(only, ", "))
		}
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
	entries, err := folderlist.Read(r.worktreesDir)
	if err != nil {
		return nil, 0, err
	}
	sizes := make([]int64, len(entries))
	var reads errgroup.Group
	reads.SetLimit(8) // as many as a disk answers well
	for i, entry := range entries {
		reads.Go(func() (err error) {
			sizes[i], err = sizeOf(ctx, filepath.Join(r.worktreesDir, entry.Name()))
			return err
		})
	}
	if err := reads.Wait(); err != nil {
		return nil, 0, err
	}
	for i, entry := range entries {
		id, err := uuid.Parse(entry.Name())
		if err != nil {
			others += sizes[i]
			continue
		}
		task, err := r.homeOf(id).store.GetTask(ctx, id)
		if err != nil {
			others += sizes[i]
			continue
		}
		here := filesHere(task)
		known = append(known, TaskFiles{Task: id, Bytes: sizes[i], Here: slices.ContainsFunc(here, func(c workcopy.Copy) bool { return !foldercopy.Is(c.Dir) })})
	}
	return known, others, nil
}

// sizeOf adds up the files below a folder. One that goes meanwhile or cannot be read does not
// count.
func sizeOf(ctx context.Context, dir string) (int64, error) {
	var bytes int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var info fs.FileInfo
		if err == nil && !d.IsDir() {
			info, err = d.Info()
		}
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if info != nil {
			bytes += info.Size()
		}
		return err
	})
	return bytes, err
}
