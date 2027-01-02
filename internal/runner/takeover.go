// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// TakeOver makes a worktree in which a new task with the given ID goes on with an
// open pull request that somebody else has made for the branch target. The caller
// creates the task. It has a branch of its own on this computer, where the person may
// have one with the name of that of the pull request.
func (r *Runner) TakeOver(ctx context.Context, id uuid.UUID, folder, target string, pull github.Pull) (store.Work, error) {
	if _, err := r.place.Repository(folder).Bring(ctx, pull.Head, place.Source{Pull: pull.Number}); err != nil {
		return store.Work{}, err
	}
	planned, err := r.place.Plan(id.String(), []string{folder})
	if err != nil {
		return store.Work{}, err
	}
	work := store.Work{
		Branch: branchOf(id), Worktrees: planned, Targets: map[string]string{folder: target},
		Pulls: map[string]store.PullRef{folder: {ID: pull.ID, Number: pull.Number, URL: pull.URL, Branch: pull.Branch, Wanted: true}},
	}
	if _, err := r.place.Copy(folder, work.Worktrees[folder]).Make(ctx, place.Origin{Branch: work.Branch}, pull.Head); err != nil {
		r.CleanupWorktrees(id, work.Worktrees, work.Branch)
		return store.Work{}, err
	}
	return work, nil
}
