// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// home is an open workspace: its store and its folders. Several are open at
// once. What acts on a task uses the home of that task.
type home struct {
	id      string // of the workspace; empty without a workspace manager
	key     string
	store   *store.Store
	folders []string
}

// choicesOf returns what is chosen for a workspace. One that is not known any more
// has no choice of its own.
func (r *Runner) choicesOf(h home) workspace.Workspace {
	if r.workspaceManager == nil {
		return workspace.Workspace{}
	}
	w, _, err := r.workspaceManager.WorkspaceByID(h.id)
	if err != nil {
		logger.Runner.Error("read the choices of a workspace; the defaults count, and its work lands on this computer", "workspace", h.id, "error", err)
	}
	return w
}

// shippingFor returns how the work in a folder gets to others.
func (r *Runner) shippingFor(h home, folder string) shipchoice.Shipping {
	return r.choicesOf(h).ShippingFor(folder)
}

// homes returns every open workspace.
func (r *Runner) homes() []home {
	if r.workspaceManager == nil {
		if r.fixed.store == nil {
			return nil
		}
		return []home{r.fixed}
	}
	var out []home
	for _, s := range r.workspaceManager.Opened() {
		out = append(out, home{id: s.WorkspaceID, key: s.Key, store: s.Store, folders: s.Workspaces})
	}
	return out
}

// atEveryOpening calls do for every open workspace, and does so again each time
// that one is opened. It returns when ctx ends.
func (r *Runner) atEveryOpening(ctx context.Context, do func(home)) {
	var opened <-chan struct{} // none without a manager
	if r.workspaceManager != nil {
		id, ch := r.workspaceManager.Subscribe()
		defer r.workspaceManager.Unsubscribe(id)
		opened = ch
	}
	for {
		for _, h := range r.homes() {
			do(h)
		}
		select {
		case <-ctx.Done():
			return
		case <-opened:
		}
	}
}

// homeOf returns the workspace that holds the task. For a task that no open
// workspace knows it is one without folders, whose store has no task.
func (r *Runner) homeOf(taskID uuid.UUID) home {
	if r.workspaceManager == nil {
		return r.fixed
	}
	for _, h := range r.homes() {
		if h.store.Knows(taskID) {
			return h
		}
	}
	return home{store: store.None()}
}

// homeAt returns the open workspace with this data key, or one like that of an
// unknown task.
func (r *Runner) homeAt(key string) home {
	if r.workspaceManager == nil {
		return r.fixed
	}
	for _, h := range r.homes() {
		if h.key == key {
			return h
		}
	}
	return home{store: store.None()}
}

// taskStore returns the store that holds the task.
func (r *Runner) taskStore(taskID uuid.UUID) *store.Store {
	return r.homeOf(taskID).store
}

// holdHome keeps the task's workspace open until release is called. Without it
// a workspace closes when nobody looks at it and no task of it is under way, and
// what still runs for a finished task has nowhere to write.
func (r *Runner) holdHome(taskID uuid.UUID) (release func()) {
	if r.workspaceManager == nil {
		return func() {}
	}
	return r.workspaceManager.Hold(r.homeOf(taskID).key)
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
