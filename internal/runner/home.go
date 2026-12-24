// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// home is an open workspace: its store and its folders. Several can be open at
// once, because a workspace whose tasks are not finished stays open when
// another one is shown. What acts on a task uses the home of that task.
type home struct {
	key     string
	store   *store.Store
	folders []string
}

func homeOfSnapshot(s workspace.Snapshot) home {
	return home{key: s.Key, store: s.Store, folders: s.Workspaces}
}

// shown is the workspace on screen.
func (r *Runner) shown() home {
	if r.workspaceManager == nil {
		return r.fixed
	}
	return homeOfSnapshot(r.workspaceManager.Snapshot())
}

// homes returns every open workspace that has a store.
func (r *Runner) homes() []home {
	if r.workspaceManager == nil {
		if r.fixed.store == nil {
			return nil
		}
		return []home{r.fixed}
	}
	var out []home
	for _, snap := range r.workspaceManager.AllActiveSnapshots() {
		if snap.Store != nil {
			out = append(out, homeOfSnapshot(snap))
		}
	}
	return out
}

// homeOf returns the workspace that holds the task, or the one on screen when
// no open workspace knows it.
func (r *Runner) homeOf(taskID uuid.UUID) home {
	for _, h := range r.homes() {
		if _, err := h.store.GetTask(r.shutdownCtx, taskID); err == nil {
			return h
		}
	}
	return r.shown()
}

// taskStore returns the store that holds the task.
func (r *Runner) taskStore(taskID uuid.UUID) *store.Store {
	return r.homeOf(taskID).store
}

// holdHome keeps the task's workspace open until release is called. Without it
// a workspace closes its store once another one is shown and none of its tasks
// is under way, and what still runs for a finished task has nowhere to write.
func (r *Runner) holdHome(taskID uuid.UUID) (release func()) {
	if r.workspaceManager == nil {
		return func() {}
	}
	key := r.homeOf(taskID).key
	r.workspaceManager.IncrementTaskCount(key)
	return func() { r.workspaceManager.DecrementAndCleanup(key) }
}

// workDir is the folder an agent of the task starts in: the worktree of the
// first workspace folder that has one. A workspace folder itself is the answer
// only when there are no worktrees at all.
func (h home) workDir(worktrees map[string]string) string {
	for _, folder := range h.folders {
		if wt := worktrees[folder]; wt != "" {
			return wt
		}
	}
	for _, repo := range slices.Sorted(maps.Keys(worktrees)) {
		return worktrees[repo]
	}
	if len(h.folders) > 0 {
		return h.folders[0]
	}
	return ""
}

// Workspaces returns the folders of the workspace on screen.
func (r *Runner) Workspaces() []string {
	return r.shown().folders
}
