// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// TakeRemark puts what a member of an organization says about a task on it, and reports
// whether it is there now. It has to be one that they see.
func (a *App) TakeRemark(ctx context.Context, organization string, r coordinator.TaskRemark) (taken bool) {
	id, badID := uuid.Parse(r.ID)
	task, badTask := uuid.Parse(r.Task)
	text := coordinator.CutRemark(r.Text)
	if badID != nil || badTask != nil || text == "" {
		return false
	}
	if err := a.AtWorkspace(r.Workspace, func(b *Board) error {
		t, err := b.Store.GetTask(ctx, task)
		if err != nil || !b.isShownTo(organization) || !concernsOthers(t, time.Now()) {
			return err
		}
		err = b.Store.AddRemark(ctx, task, store.Remark{ID: id, Person: r.Person, Name: r.Name, Text: text})
		taken = err == nil
		return err
	}); err != nil {
		logger.Core.Warn("what somebody said about a task is not on it", "workspace", r.Workspace, "task", r.Task, "error", err)
	}
	return taken
}

// SayOnTask puts a message on a task. Of one on the board of a team, the server has them all.
func (b *Board) SayOnTask(ctx context.Context, id uuid.UUID, text string) error {
	t, err := b.Store.GetTask(ctx, id)
	if err != nil {
		return err
	}
	d := b.Desk()
	if d == nil || !t.IsOn(d.Board()) {
		return b.Store.AddRemark(ctx, id, store.Remark{ID: uuid.New(), Text: text})
	}
	if err := d.Say(ctx, t, text); err != nil {
		return err
	}
	b.SyncTeam(context.WithoutCancel(ctx), d, true)
	return nil
}

// remarksOf returns what others see of what was said about a task.
func remarksOf(t *store.Task) []coordinator.SharedRemark {
	var all []coordinator.SharedRemark
	for _, r := range t.Remarks {
		all = append(all, coordinator.SharedRemark{Person: r.Person, Name: r.Name, Text: r.Text, Sent: r.Sent})
	}
	return all
}
