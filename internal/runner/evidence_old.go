// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
)

// haveChanged reports whether an agent has changed files since its last turn. That commits of the
// target have come in is no change of the work, as long as they fit.
func (x *taskRun) haveChanged(ctx context.Context, files trees) bool {
	s := &x.shows
	if !files.differ(s.files) {
		return false
	}
	task, err := x.read()
	if err != nil {
		x.check("whether files have changed", err)
		return true
	}
	for folder, tree := range files {
		if tree == s.files[folder] {
			continue
		}
		only, err := onlyMerged(ctx, task, folder, s.heads[folder], s.files[folder], tree)
		if err != nil {
			logger.Runner.Warn("what has come into a working copy counts as a change of its agent", "task", x.id, "folder", folder, "error", err)
		}
		if !only {
			return true
		}
	}
	return false
}

// checkedLast reports whether the agent has written its evidence after its last change of a file.
// It has seen the work as it is then, and what it left as it was still stands. An answer to the
// contrary costs a whole turn, so nothing that is not known counts as checked.
func (x *taskRun) checkedLast(ctx context.Context) bool {
	written, err := os.Stat(x.evidenceFile())
	if err != nil {
		return false // it is missing, which the agent is told
	}
	task, err := x.read()
	if err != nil {
		x.check("whether files have changed since they were checked", err)
		return false
	}
	for folder, worktree := range task.WorktreePaths {
		files, err := x.r.place.Work(task).Changed(ctx, folder)
		if err != nil {
			logger.Runner.Warn("the evidence counts as older than the files", "task", x.id, "folder", folder, "error", err)
			return false
		}
		for _, file := range files {
			if changed, err := lastChange(filepath.Join(worktree, filepath.FromSlash(file))); err != nil || changed.After(written.ModTime()) {
				return false
			}
		}
	}
	return true
}

// lastChange returns when a file was written, or for one that is deleted when the folder in which
// it was has changed.
func lastChange(file string) (time.Time, error) {
	info, err := os.Lstat(file)
	for errors.Is(err, fs.ErrNotExist) && filepath.Dir(file) != file {
		file = filepath.Dir(file)
		info, err = os.Stat(file)
	}
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// onlyMerged reports whether the files of a working copy have gone from one tree to another only
// because the work is built on a later commit of its target now. head is the last commit that the
// work had before.
func onlyMerged(ctx context.Context, task *store.Task, folder, head, before, after string) (bool, error) {
	worktree := task.WorktreePaths[folder]
	if foldercopy.Is(worktree) || head == "" {
		return false, nil
	}
	on, err := computer.ForkPoint(ctx, task, folder)
	if err != nil {
		return false, err
	}
	if had, err := gitbranch.Has(ctx, worktree, head, on); err != nil || had {
		return false, err
	}
	return gitbranch.OnlyMerged(ctx, worktree, head, before, on, after)
}

// readHeads returns the last commit of each working copy. One that is not known is left out.
func readHeads(ctx context.Context, code place.Place, worktrees map[string]string) map[string]string {
	heads := map[string]string{}
	for folder, worktree := range worktrees {
		head, err := code.Repository(worktree).Commit(ctx, "HEAD")
		if err != nil {
			logger.Runner.Warn("read the last commit of a worktree", "worktree", worktree, "error", err)
			continue
		}
		heads[folder] = head
	}
	return heads
}

// othersChanged marks what was shown as old after somebody else has changed the work of the
// agent that has shown it. Then this is missing, so that the agent can be asked for it.
func (x *taskRun) othersChanged(files trees) {
	x.evidenceIsOld()
	s := &x.shows
	if s.maker == nil {
		return // no agent of this run has shown anything
	}
	entries, err := x.store.Evidence(x.id)
	x.check("the evidence of a task", err)
	s.entries, s.missing = entries, evidence.ToRepeat(entries)
	s.files, s.heads, s.changed = files, readHeads(x.ctx, x.r.place, x.worktrees), true
	x.markOld()
}

// markOld has the file of the agents say which of its entries are old, so that they take the mark
// away from what they check again.
func (x *taskRun) markOld() {
	s := &x.shows
	if !slices.ContainsFunc(s.entries, func(e evidence.Entry) bool { return e.Old }) {
		return
	}
	if err := markOld(x.r.folderOf(x.id).evidence(), s.given, s.entries); err != nil {
		logger.Runner.Warn("an agent does not see which evidence is old", "task", x.id, "error", err)
	}
}

func markOld(folder string, given []string, entries []evidence.Entry) error {
	content, err := readFileIn(folder, evidence.FileName, mostEvidenceFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // it is written with the marks when an agent goes on
	}
	if err != nil {
		return err
	}
	marked, err := evidence.Mark(content, given, entries)
	if err != nil || bytes.Equal(marked, content) {
		return err
	}
	return wholefile.Write(filepath.Join(folder, evidence.FileName), marked, 0o644)
}
