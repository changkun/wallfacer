// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// SyncWork are the commits of a branch that only this computer has, in the copy of a task with
// this ID. The task puts them on those of the remote when it lands.
type SyncWork struct {
	store.Work

	ID    uuid.UUID
	Syncs store.Syncs
}

// handOver makes a task for a branch that conflicts with its remote, or finds the one that is at
// work on it since the last time. The task lands like all others, so its agent resolves the
// conflict, and a person sees what it does, can end it, and is asked when they have to look.
func (x *branchSync) handOver(ctx context.Context, did place.Exchange) (uuid.UUID, error) {
	at := *did.Apart
	if task, err := x.isHandedOver(ctx, at); err != nil || task != uuid.Nil {
		return task, err
	}
	id := uuid.New()
	planned, err := x.r.place.Plan(id.String(), []string{x.Folder})
	if err != nil {
		return uuid.Nil, err
	}
	work := SyncWork{
		ID:     id,
		Syncs:  at,
		Branch: branchOf(id), Worktrees: planned, Targets: map[string]string{x.Folder: at.Branch},
	}
	// The work begins where both sides part, which is what a person sees as its changes.
	of := place.Origin{Branch: work.Branch, Begins: did.Fork}
	if _, err := x.r.place.Copy(x.Folder, planned[x.Folder]).Make(ctx, of, at.Commit); err != nil {
		x.r.dropCopies(context.WithoutCancel(ctx), work.Worktrees, work.Branch)
		return uuid.Nil, err
	}
	if err := x.Begin(ctx, work); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// isHandedOver returns the task that brings the same two sides together.
func (x *branchSync) isHandedOver(ctx context.Context, at store.Syncs) (uuid.UUID, error) {
	task := store.SyncOf(x.r.homeAt(x.Workspace).store.ListWork(ctx), x.Folder)
	if task == nil || task.Syncs.Onto != at.Onto {
		return uuid.Nil, nil
	}
	has, err := x.r.place.Repository(x.Folder).IsPartOf(ctx, task.Syncs.Commit, at.Commit)
	if err != nil || !has {
		return uuid.Nil, err
	}
	return task.ID, nil
}

// toSync returns what a task still has to bring together in a folder whose target is at the commit
// here, and the commit that the work goes on. It is nil for all other tasks, and when the person
// has moved the branch elsewhere: then the work lands on it like any other.
func (r *Runner) toSync(ctx context.Context, task *store.Task, folder, here string) (*store.Syncs, string, error) {
	if task.Syncs == nil || here == "" {
		return nil, "", nil
	}
	onto, err := gitref.Tip(ctx, folder, task.Syncs.Onto)
	if err != nil || onto == "" {
		return nil, "", err
	}
	if has, err := gitbranch.Has(ctx, folder, here, task.Syncs.Commit); err != nil || !has {
		return nil, "", err
	}
	if has, err := gitbranch.Has(ctx, folder, here, onto); err != nil || has {
		return nil, "", err
	}
	return task.Syncs, onto, nil
}
