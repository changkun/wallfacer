// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"time"

	"latere.ai/x/pkg/wait"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// landedIsNews is how long others see a task that has landed.
const landedIsNews = 7 * 24 * time.Hour

// showWork shows an organization the workspaces that its members see, until ctx ends.
func (h *Handler) showWork(ctx context.Context, team *Team) {
	id, changes := h.boards.changed.SubscribeWake()
	defer h.boards.changed.UnsubscribeWake(id)
	// Some of what is shown changes without a change of a task, such as the end of a
	// test, or that a week is over.
	tick := time.NewTicker(constants.NeedsInterval)
	defer tick.Stop()
	var shown shownWork // nil while there is no connection
	origins := new(coordinator.Origins)
	for {
		select {
		case <-ctx.Done():
			return
		case <-team.Connected:
			shown = shownWork{}
		case <-changes:
		case <-tick.C:
		}
		if shown == nil {
			continue
		}
		if err := h.show(ctx, team, shown, origins); err != nil {
			logger.Handler.Debug("what others see of the work here is not up to date before the next connection", "error", err)
			shown = nil
		}
		// An agent at work changes its task many times a second.
		if wait.Sleep(ctx, time.Second) != nil {
			return
		}
	}
}

// shownWork is what the server was sent last of each workspace, by its ID. Of one that
// cannot be read it is empty.
type shownWork map[string]string

// show sends what is different from what was shown.
func (h *Handler) show(ctx context.Context, team *Team, shown shownWork, origins *coordinator.Origins) error {
	list, err := h.workspace.ListWorkspaces(nil)
	if err != nil {
		return fmt.Errorf("list the workspaces: %w", err)
	}
	gone := maps.Clone(shown)
	for _, ws := range list {
		if ws.Dormant || !ws.Shown || ws.Organization != team.ID {
			continue
		}
		var work coordinator.SharedWork
		err := h.AtWorkspace(ws.ID, func(b *Board) error { work = b.sharedWork(ctx, team, time.Now(), origins); return nil })
		if err == nil && !work.Shown {
			continue // it was taken back or deleted since the list was read
		}
		delete(gone, ws.ID)
		if err != nil {
			// Its tasks stay as they are for as long as it cannot be opened, such as one on
			// a disk that is not connected.
			if _, said := shown[ws.ID]; !said {
				logger.Handler.Warn("others cannot be shown a workspace", "workspace", ws.ID, "error", err)
				shown[ws.ID] = ""
			}
			continue
		}
		text, err := json.Marshal(work, jsonopt.Write)
		if err != nil {
			return fmt.Errorf("write down what others see: %w", err)
		}
		if shown[ws.ID] == string(text) {
			continue
		}
		if err := team.Show(work); err != nil {
			return err
		}
		shown[ws.ID] = string(text)
	}
	for id := range gone {
		if err := team.Show(coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: id}); err != nil {
			return err
		}
		delete(shown, id)
	}
	return nil
}

// isShown reports whether others see the workspace.
func (b *Board) isShown() bool {
	ws := b.record()
	return ws.Shown && b.joined(ws.Organization) != nil
}

// isShownTo reports whether the members of an organization see the workspace.
func (b *Board) isShownTo(organization string) bool {
	ws := b.record()
	return ws.Shown && ws.Organization == organization
}

// sharedWork is what a team sees of the workspace. Nothing of a task goes along that is
// not named in [coordinator.SharedTask]. Shown is false when others do not see it any more.
func (b *Board) sharedWork(ctx context.Context, team *Team, now time.Time, origins *coordinator.Origins) coordinator.SharedWork {
	work := coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: b.id, Name: b.record().Label()}
	tasks := b.store.TasksForPrincipal(ctx, nil, true)
	// Asked after the tasks, so that none is among them that works in a folder which came
	// later, and which fewer people can read.
	folders := b.Folders()
	work.Repositories = origins.OfAll(folders)
	for _, t := range tasks {
		if concernsOthers(&t, now) && worksOnlyIn(&t, folders) {
			stands := b.standing(ctx, &t, now)
			work.Tasks = append(work.Tasks, coordinator.SharedTask{
				// Not the label, which can be the beginning of the prompt.
				ID: t.ID.String(), Title: t.Title, Status: stands.Status, Since: stands.Since, Pulls: stands.Pulls,
				NeedsPerson: stands.NeedsPerson, Remarks: remarksOf(&t),
			})
		}
	}
	// The first of them are what others see when there are too many.
	slices.SortFunc(work.Tasks, func(a, b coordinator.SharedTask) int {
		return cmp.Or(rankForOthers(a)-rankForOthers(b), b.Since.Compare(a.Since), cmp.Compare(a.ID, b.ID))
	})
	// Asked last, so that no task is in it that was made after the workspace was taken back.
	work.Shown = b.isShownTo(team.ID)
	return work.Cleaned()
}

// concernsOthers reports whether a task is work that others see: what is planned or at
// work, and what has landed lately, also when it is archived since.
func concernsOthers(t *store.Task, now time.Time) bool {
	switch {
	case t.IsRoutine() || t.IsHarnessTest() || t.Status == store.TaskStatusCancelled:
		return false
	case t.Status == store.TaskStatusDone:
		return now.Sub(lastLanding(t)) < landedIsNews
	}
	return !t.Archived
}

// worksOnlyIn reports whether a task has changed nothing outside of these folders. Whoever
// can read the folders that a workspace has now may not read one that it had before.
func worksOnlyIn(t *store.Task, folders []string) bool {
	for _, of := range []map[string]string{t.WorktreePaths, t.CommitHashes} {
		for folder := range of {
			if !slices.Contains(folders, folder) {
				return false
			}
		}
	}
	return true
}

func rankForOthers(t coordinator.SharedTask) int {
	switch store.TaskStatus(t.Status) {
	case store.TaskStatusBacklog:
		return 2
	case store.TaskStatusDone:
		return 1
	}
	return 0
}

// standsSince is what the card of a task says on the own board, too: when it was made,
// when its agent started, or when it came to rest.
func standsSince(t *store.Task) time.Time {
	switch t.Status {
	case store.TaskStatusBacklog:
		return t.CreatedAt
	case store.TaskStatusDone:
		return lastLanding(t)
	case store.TaskStatusInProgress, store.TaskStatusCommitting:
		if t.StartedAt != nil {
			return *t.StartedAt
		}
	}
	return t.UpdatedAt
}

// pullsOf returns the addresses of the pull requests that the work of a task is in, or
// went through when it landed last.
func pullsOf(t *store.Task) []string {
	of := t.Pulls
	if landings := t.Landings(); len(of) == 0 && t.Status == store.TaskStatusDone && len(landings) > 0 {
		of = landings[len(landings)-1].Pulls
	}
	addresses := []string{}
	for _, p := range of {
		if p.URL != "" {
			addresses = append(addresses, p.URL)
		}
	}
	slices.Sort(addresses)
	return slices.Compact(addresses)
}
