// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

// LandedSince returns how many tasks of the person whom ctx names have landed after a time, in all
// their workspaces.
func (h *Handler) LandedSince(ctx context.Context, since time.Time) (int, error) {
	landed := 0
	_, err := h.eachWorkspace(ctx, func(id string) error {
		return h.AtWorkspace(id, func(b *Board) error {
			landed += len(b.landedSince(ctx, principalFrom(ctx), since))
			return nil
		})
	})
	return landed, err
}

// landedSince returns the tasks that somebody may see and that have landed after a time,
// the latest first.
func (b *Board) landedSince(ctx context.Context, who *store.Principal, since time.Time) []store.Task {
	tasks := slices.DeleteFunc(b.store.TasksForPrincipal(ctx, who, true), func(t store.Task) bool {
		return !lastLanding(&t).After(since)
	})
	slices.SortFunc(tasks, func(a, b store.Task) int {
		return cmp.Or(lastLanding(&b).Compare(lastLanding(&a)), cmp.Compare(a.Label(), b.Label()))
	})
	return tasks
}

// lastLanding is when a task landed last, or the zero time.
func lastLanding(t *store.Task) time.Time {
	landings := t.Landings()
	if !t.HasLanded() || len(landings) == 0 {
		return time.Time{}
	}
	return landings[len(landings)-1].At
}

func pathOfTask(t *store.Task) string { return "/board?task=" + t.ID.String() }

// DayWanted returns the last time at which the person wanted to be told of their day. It
// is the zero time when they do not want that.
func (h *Handler) DayWanted(now time.Time) time.Time {
	at := h.wishes.Get().day
	if at.At == "" {
		return time.Time{}
	}
	// It is the clock of this computer, wherever it is taken.
	return schedule.Daily{At: at.At, Days: at.Days, Zone: "Local"}.Previous(now)
}
