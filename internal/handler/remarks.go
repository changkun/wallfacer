// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

var failRemark = newFailure(http.StatusBadRequest, "task_remark_invalid",
	"Write a message of at most 2,000 characters.")

// TakeRemark puts what a member of an organization says about a task on it, and reports
// whether it is there now. It has to be one that they see.
func (h *Handler) TakeRemark(ctx context.Context, organization string, r coordinator.TaskRemark) (taken bool) {
	id, badID := uuid.Parse(r.ID)
	task, badTask := uuid.Parse(r.Task)
	text := coordinator.CutRemark(r.Text)
	if badID != nil || badTask != nil || text == "" {
		return false
	}
	if err := h.AtWorkspace(r.Workspace, func(b *Board) error {
		t, err := b.store.GetTask(ctx, task)
		if err != nil || !b.isShownTo(organization) || !concernsOthers(t, time.Now()) {
			return err
		}
		err = b.store.AddRemark(ctx, task, store.Remark{ID: id, Person: r.Person, Name: r.Name, Text: text})
		taken = err == nil
		return err
	}); err != nil {
		logger.Handler.Warn("what somebody said about a task is not on it", "workspace", r.Workspace, "task", r.Task, "error", err)
	}
	return taken
}

// AnswerRemarks puts what the person whose task it is says to the others on the task.
// They see it with the rest of it.
func (b *Board) AnswerRemarks(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		Text string `json:"text"`
	}](w, r)
	if !ok {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" || utf8.RuneCountInString(text) > coordinator.LongestRemark {
		fail(w, r, failRemark, nil)
		return
	}
	if err := b.answer(r.Context(), id, text); err != nil {
		failTeam(w, r, err, failTaskNotSaved)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// answer puts a message on a task. Of one on the board of a team, the server has them all.
func (b *Board) answer(ctx context.Context, id uuid.UUID, text string) error {
	t, err := b.store.GetTask(ctx, id)
	if err != nil {
		return err
	}
	d := b.desk.Load()
	if d == nil || !t.IsOn(d.Board()) {
		return b.store.AddRemark(ctx, id, store.Remark{ID: uuid.New(), Text: text})
	}
	if err := d.Say(ctx, t, text); err != nil {
		return err
	}
	b.syncTeam(context.WithoutCancel(ctx), d, true)
	return nil
}

// ReadRemarks says that the person has seen what others said about a task.
func (b *Board) ReadRemarks(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := b.store.RemarksRead(r.Context(), id); err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// remarksOf returns what others see of what was said about a task.
func remarksOf(t *store.Task) []coordinator.SharedRemark {
	var all []coordinator.SharedRemark
	for _, r := range t.Remarks {
		all = append(all, coordinator.SharedRemark{Person: r.Person, Name: r.Name, Text: r.Text, Sent: r.Sent})
	}
	return all
}
