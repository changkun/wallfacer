// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// mergePulls has the accepted work of a repository merged that needs no person for
// it: where the workspace has chosen so, and where somebody has asked the host to
// merge it when it is ready. A rule can want somebody to look at it before.
func (b *Board) mergePulls(ctx context.Context, place shipping.Place, s shipping.Source, tasks []store.Task) {
	of := map[string]uuid.UUID{} // the task of a pull request
	var pulls []github.Pull
	// In the order in which the work was accepted.
	waiting := slices.DeleteFunc(slices.Clone(tasks), func(t store.Task) bool { return !t.WaitsForHost() })
	slices.SortFunc(waiting, func(a, b store.Task) int {
		return cmp.Or(a.Landing.AcceptedAt.Compare(b.Landing.AcceptedAt), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	for _, t := range waiting {
		ref := t.Pulls[s.Folder]
		pull, known := pullWith(s, ref.ID)
		// A commit that no landing has pushed is one that nobody here has seen.
		if !known || ref.Head != pull.Head || !pull.Auto && b.lands(ctx, &t, s.Folder) != shipchoice.LandPullAuto {
			continue
		}
		if _, rule := b.mayMerge(s.Folder, &t, pull, !t.Landing.ByAutomation); rule != "" {
			continue
		}
		// What the task asks for can have changed since automation has accepted the work.
		if t.Landing.ByAutomation && !pull.Auto && t.Evidence.LacksSomething() {
			continue
		}
		of[pull.ID], pulls = t.ID, append(pulls, pull)
		if ref.Asked != pull.Head {
			b.mergePull(ctx, place, s, t.ID, pull)
		}
	}
	if pull, ok := s.ToUpdate(pulls); ok {
		b.updatePull(ctx, of[pull.ID], pull)
	}
}

// mergePull asks the host to merge a pull request, once for each last commit: one
// that a merge queue has thrown out goes back when the work was changed, or when a
// person says so.
func (b *Board) mergePull(ctx context.Context, place shipping.Place, s shipping.Source, id uuid.UUID, pull github.Pull) {
	way := s.MergeItself(pull)
	if way == "" {
		return
	}
	err := b.github.Merge(ctx, pull.ID, pull.Head, way)
	if err == nil {
		b.shipped.Forget(place)
		err = b.store.AskedToMerge(ctx, id, s.Folder, pull.ID, pull.Head)
	}
	if err != nil {
		logger.Handler.WarnContext(ctx, "a pull request does not merge itself, and is tried again", "task", id, "pull", pull.Number, "error", err)
	}
}

// updatePull has the line bring the newest commit of the branch into a pull request, if the
// task still waits for its host. A landing that has stopped since it was listed is for its
// person to decide.
func (b *Board) updatePull(ctx context.Context, id uuid.UUID, pull github.Pull) {
	t, err := b.store.GetTask(ctx, id)
	if err != nil || !t.WaitsForHost() {
		return
	}
	if err := b.work.Accept(ctx, t, store.Acceptance{By: store.TriggerSync}, ""); err != nil && !work.IsRefusal(err) {
		logger.Handler.WarnContext(ctx, "a pull request is not brought up to date, and is tried again", "task", id, "pull", pull.Number, "error", err)
	}
}
