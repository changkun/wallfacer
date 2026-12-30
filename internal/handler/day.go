// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

// A Day is what the person should look at besides their events, over all their
// workspaces.
//
//ts:export
type Day struct {
	Waiting  []DayItem `json:"waiting"`   // what waits for them, such as work that goes no further, the longest wait first
	ToDecide []DayItem `json:"to_decide"` // notes with proposals that nobody has decided on, the latest first
	Landed   []DayItem `json:"landed"`    // tasks that have landed since yesterday began, the latest first
	Unread   []string  `json:"unread"`    // the workspaces of which something could not be read
}

// A DayItem is a task, a repository or a note in a [Day].
//
//ts:export
type DayItem struct {
	Workspace string    `json:"workspace"`
	Title     string    `json:"title"`
	Text      string    `json:"text"` // why it is here; empty for what has landed, and for a task that waits as usual
	Path      string    `json:"path"` // the page of the console on which it is
	At        time.Time `json:"at"`   // since when
	// Task is the one that waits, with which the console says why as it does on the board.
	Task *store.Task `json:"task,omitzero"`
}

var failDayNotRead = newFailure(http.StatusInternalServerError, "day_not_read",
	"Your open items could not be loaded. See the server log.")

// GetDay answers with the day of the person.
func (h *Handler) GetDay(w http.ResponseWriter, r *http.Request) {
	d, err := h.Day(r.Context(), time.Now())
	if err != nil {
		fail(w, r, failDayNotRead, err)
		return
	}
	reply.JSON(w, http.StatusOK, d)
}

// Day collects the day of the person whom ctx names. A workspace that cannot be read,
// such as one on a disk that is not connected, does not keep the others from it. One of
// which only the history is left has no part in it.
func (h *Handler) Day(ctx context.Context, now time.Time) (Day, error) {
	d := Day{Waiting: []DayItem{}, ToDecide: []DayItem{}, Landed: []DayItem{}, Unread: []string{}}
	list, err := h.workspace.ListWorkspaces(callerFrom(ctx))
	if err != nil {
		return d, fmt.Errorf("list the workspaces: %w", err)
	}
	for _, ws := range list {
		if ws.Dormant {
			continue
		}
		if err := h.AtWorkspace(ws.ID, func(b *Board) error { return b.addTo(ctx, &d, now) }); err != nil {
			logger.Handler.Warn("a workspace is missing in the day of the person", "workspace", ws.ID, "error", err)
			d.Unread = append(d.Unread, ws.ID)
		}
	}
	latestFirst := func(a, b DayItem) int { return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Title, b.Title)) }
	slices.SortFunc(d.Waiting, func(a, b DayItem) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Title, b.Title)) })
	slices.SortFunc(d.ToDecide, latestFirst)
	slices.SortFunc(d.Landed, latestFirst)
	return d, nil
}

// addTo adds what there is in the workspace.
func (b *Board) addTo(ctx context.Context, d *Day, now time.Time) error {
	who := principalFrom(ctx)
	for _, n := range b.needsNow(ctx, who) {
		// What still ends by itself does not need them yet. Anything else does, also when the time of the
		// task is a moment ahead of the clock (see dateChange in the store).
		if n.after > 0 && now.Sub(n.from) < n.after {
			continue
		}
		item := DayItem{Workspace: b.id, Title: n.about, Path: n.path, At: n.from, Task: n.task}
		if n.stop != answered {
			item.Text = n.why
		}
		d.Waiting = append(d.Waiting, item)
	}
	for _, t := range b.landedSince(ctx, who, calendar.Midnight(now).AddDate(0, 0, -1)) {
		d.Landed = append(d.Landed, DayItem{Workspace: b.id, Title: t.Label(), Path: pathOfTask(&t), At: lastLanding(&t)})
	}
	if err := b.addProduction(ctx, d); err != nil {
		return err
	}
	list, err := b.Notes().List("")
	if err != nil {
		return fmt.Errorf("list the notes: %w", err)
	}
	for _, n := range list {
		if n.Open > 0 {
			d.ToDecide = append(d.ToDecide, DayItem{Workspace: b.id, Title: n.Name, Text: proposals(n.Open), Path: "/notes/" + n.ID, At: n.At})
		}
	}
	return nil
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

func proposals(n int) string {
	if n == 1 {
		return "1 proposal"
	}
	return fmt.Sprintf("%d proposals", n)
}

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
