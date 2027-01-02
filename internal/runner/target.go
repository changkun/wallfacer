// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"slices"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
)

// onto is called before the work of a task in a repository is put on the commit base, and what it
// returns once it is there: a review of the work counts for it there too, and has not seen what
// came in. That a review counts no more is no reason to stop.
func (t taskRecord) onto(ctx context.Context, code place.Place, task *store.Task, repo, base string) (there func()) {
	var reviewed []string // the files of the reviews
	for _, r := range task.Hooks {
		if tree := r.Trees[repo]; r.Kind == hooks.Review && tree != "" {
			reviewed = append(reviewed, tree)
		}
	}
	if len(reviewed) == 0 {
		return func() {}
	}
	copied := code.Copy(repo, task.WorktreePaths[repo])
	lost := func(err error) {
		if err != nil {
			logger.Runner.Warn("a review counts no more", "task", t.id, "repo", repo, "error", err)
		}
	}
	from, err := copied.Snapshot(ctx)
	if err != nil || !slices.Contains(reviewed, from) {
		lost(err)
		return func() {}
	}
	fork, err := computer.ForkPoint(ctx, task, repo)
	if err != nil {
		lost(err)
		return func() {}
	}
	return func() {
		_, came, err := gitbranch.Apart(ctx, repo, fork, base)
		if err == nil && came > 0 {
			var to string
			if to, err = copied.Snapshot(ctx); err == nil {
				err = t.store.ReviewMoved(t.ctx, t.id, repo, from, to, came) //nolint:contextcheck // see [taskRecord]
			}
		}
		lost(err)
	}
}
