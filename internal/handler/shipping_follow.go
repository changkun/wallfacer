// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"slices"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// How a task follows the pull requests that its work is in. Their host decides
// about them, and says nothing by itself: whoever asks it, for a page or at regular
// intervals, passes on here what it has said.

// pullsIn returns the IDs of the pull requests that bring the work of tasks from
// folder to its branch.
func pullsIn(tasks []store.Task, folder string) []string {
	var ids []string
	for _, t := range tasks {
		if id := t.Pulls[folder].ID; id != "" && t.CommitHashes[folder] == "" && t.Status != store.TaskStatusCancelled {
			ids = append(ids, id)
		}
	}
	return ids
}

// rememberPulls stores on each task the pull request that somebody opened for its
// branch, so that the next question to the host is about its reviews as well.
func (b *Board) rememberPulls(ctx context.Context, sources []shipping.Source, tasks []store.Task) {
	for _, s := range sources {
		for _, t := range tasks {
			if _, stored := t.Pulls[s.Folder]; stored || t.BranchName == "" {
				continue
			}
			work := workIn(t, shipping.TaskName{}, s.Folder)
			i := slices.IndexFunc(s.Known.State.Pulls, work.Has)
			if i < 0 {
				continue
			}
			p := s.Known.State.Pulls[i]
			if err := b.store.SetPull(ctx, t.ID, s.Folder, store.PullRef{ID: p.ID, Number: p.Number, URL: p.URL}); err != nil {
				logger.Handler.WarnContext(ctx, "the pull request of a task is not stored, and is looked up again", "task", t.ID, "error", err)
			}
		}
	}
}

// followPulls passes on what became of the pull requests of the tasks: those that
// somebody has opened are stored, and a task whose pull request has ended enters
// the line again. Its landing brings the merged work here, or tells the person what
// is missing.
func (b *Board) followPulls(ctx context.Context, sources []shipping.Source, tasks []store.Task) {
	b.rememberPulls(ctx, sources, tasks)
	for _, s := range sources {
		for _, t := range tasks {
			pull, ended := endedPull(t, s)
			if !ended {
				continue
			}
			if err := b.landEnded(ctx, t, pull); err != nil && !errors.Is(err, store.ErrNotWaiting) {
				logger.Handler.WarnContext(ctx, "a task does not know that its pull request has ended, and is told again", "task", t.ID, "error", err)
			}
		}
	}
}

// endedPull returns the pull request that a waiting task has in a repository, if
// it has ended and the task does not know yet. That one was closed is news only
// for work that was accepted. That it was merged accepts the work, also when the
// landing of it has stopped before.
func endedPull(t store.Task, s shipping.Source) (github.Pull, bool) {
	ref := t.Pulls[s.Folder]
	pull, known := pullWith(s, ref.ID)
	if !known || t.Status != store.TaskStatusWaiting && t.Status != store.TaskStatusFailed {
		return github.Pull{}, false
	}
	waits := t.IsOnHost() && t.Landing.Stop == nil
	switch pull.State {
	case github.PullMerged:
		return pull, ref.Merged == "" && (waits || !slices.Contains(t.Told, shipping.NewsOfMerge(pull.ID)))
	case github.PullClosed:
		return pull, waits && !ref.Closed
	}
	return github.Pull{}, false
}

func pullWith(s shipping.Source, id string) (github.Pull, bool) {
	i := slices.IndexFunc(s.Known.State.Pulls, func(p github.Pull) bool { return id != "" && p.ID == id })
	if i < 0 {
		return github.Pull{}, false
	}
	return s.Known.State.Pulls[i], true
}

// landEnded puts a task into the line whose pull request has ended.
func (b *Board) landEnded(ctx context.Context, t store.Task, pull github.Pull) error {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	if err := b.store.HostHasDecided(ctx, t.ID, shipping.NewsOfMerge(pull.ID)); err != nil {
		return err
	}
	b.runner.Land(t.ID)
	return nil
}

// hasOpenPull reports whether a task has a pull request in a repository that has
// not ended.
func hasOpenPull(tasks []store.Task, folder string) bool {
	return slices.ContainsFunc(tasks, func(t store.Task) bool {
		return t.Pulls[folder].IsOpen() && t.Status != store.TaskStatusCancelled && t.Status != store.TaskStatusDone
	})
}
