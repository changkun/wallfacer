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
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"

	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
)

// A Team is the organization at a server that this computer has joined.
type Team struct {
	// Organization names it, always in the same way. It is empty while this computer
	// has joined none.
	Organization func() string
	// Show sends the organization with this name what it sees of a workspace. It
	// fails while there is no connection to it.
	Show func(organization string, work coordinator.SharedWork) error
	// Connected tells that a new connection has begun, over which nothing is known
	// yet of what was shown before.
	Connected <-chan struct{}
	// Shipping returns how the organization ships, and false when it proposes nothing.
	Shipping func(ctx context.Context) (shipchoice.Shipping, bool, error)
	// Boards asks for the boards that the team shares, and News tells that there may be
	// something new on them.
	Boards *teamboards.Client
	News   <-chan struct{}
}

// landedIsNews is how long others see a task that has landed.
const landedIsNews = 7 * 24 * time.Hour

// SetTeam has the workspaces that the person wants to show be shown to the
// organization that this computer has joined, and those that show a board of it follow
// that, until ctx ends.
func (h *Handler) SetTeam(ctx context.Context, team Team) {
	h.team = team
	h.background.Go("show-work", func() { h.showWork(ctx) })
	h.background.Go("team-news", func() { h.hearOfTeam(ctx) })
}

// organization names the one that this computer has joined, and is empty without one.
func (h *Handler) organization() string {
	if h.team.Organization == nil {
		return ""
	}
	return h.team.Organization()
}

func (h *Handler) showWork(ctx context.Context) {
	id, changes := h.boards.changed.SubscribeWake()
	defer h.boards.changed.UnsubscribeWake(id)
	// Some of what is shown changes without a change of a task, such as the end of a
	// test, or that a week is over.
	tick := time.NewTicker(constants.NeedsInterval)
	defer tick.Stop()
	var shown shownWork // nil while there is no connection
	origins := origins{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.team.Connected:
			shown = shownWork{}
		case <-changes:
		case <-tick.C:
		}
		if shown == nil {
			continue
		}
		if err := h.show(ctx, shown, origins); err != nil {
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
func (h *Handler) show(ctx context.Context, shown shownWork, origins origins) error {
	organization := h.organization()
	if organization == "" {
		return nil
	}
	list, err := h.workspace.ListWorkspaces(nil)
	if err != nil {
		return fmt.Errorf("list the workspaces: %w", err)
	}
	gone := maps.Clone(shown)
	for _, ws := range list {
		if ws.Dormant || ws.ShownTo != organization {
			continue
		}
		var work coordinator.SharedWork
		err := h.AtWorkspace(ws.ID, func(b *Board) error { work = b.sharedWork(ctx, time.Now(), origins); return nil })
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
		if err := h.team.Show(organization, work); err != nil {
			return err
		}
		shown[ws.ID] = string(text)
	}
	for id := range gone {
		if err := h.team.Show(organization, coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: id}); err != nil {
			return err
		}
		delete(shown, id)
	}
	return nil
}

// origins remembers by folder which repository it is checked out from, because git is asked
// for that and the work of an agent is looked at every second.
type origins map[string]origin

type origin struct {
	repository string
	asked      time.Time
}

// originCounts is how long an answer does. A folder seldom gets another remote.
const originCounts = 10 * time.Minute

// of returns the repositories of all folders, or none when one of them has no address at a
// host: nobody can be asked then who may read it.
func (o origins) of(folders []string, now time.Time) []string {
	repositories := []string{}
	for _, folder := range folders {
		known, ok := o[folder]
		if !ok || now.Sub(known.asked) >= originCounts {
			known = origin{coordinator.RepoKey(folder), now}
			o[folder] = known
		}
		if known.repository == "" {
			return []string{}
		}
		repositories = append(repositories, known.repository)
	}
	slices.Sort(repositories)
	return slices.Compact(repositories)
}

// isShown reports whether others see the workspace.
func (b *Board) isShown() bool {
	to := b.record().ShownTo
	return to != "" && to == b.organization()
}

// sharedWork is what others see of the workspace. Nothing of a task goes along that is
// not named in [coordinator.SharedTask]. Shown is false when others do not see it any more.
func (b *Board) sharedWork(ctx context.Context, now time.Time, origins origins) coordinator.SharedWork {
	work := coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: b.id, Name: b.record().Label()}
	tasks := b.store.TasksForPrincipal(ctx, nil, true)
	// Asked after the tasks, so that none is among them that works in a folder which came
	// later, and which fewer people can read.
	folders := b.Folders()
	work.Repositories = origins.of(folders, now)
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
	work.Shown = b.isShown()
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
