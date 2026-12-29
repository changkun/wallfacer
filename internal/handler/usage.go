// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failAnalyticsDays = newFailure(http.StatusUnprocessableEntity, "analytics_days_invalid",
		"Enter a number of days from 0 to 3650. Use 0 for all time.")
	failAnalyticsWorkspace = newFailure(http.StatusBadRequest, "analytics_folder_without_tasks",
		"No tasks have used this folder. Choose another one.")
)

// analyticsDays reads the days parameter of the analytics requests: how many
// days up to and including today are asked for, with 0 for all time.
func analyticsDays(w http.ResponseWriter, r *http.Request, absent int) (days int, ok bool) {
	v := r.URL.Query().Get("days")
	if v == "" {
		return absent, true
	}
	days, err := strconv.Atoi(v)
	if err != nil || days < 0 || days > 3650 {
		fail(w, r, failAnalyticsDays, nil)
		return 0, false
	}
	return days, true
}

// withTurns adds to a task what each of its turns has used.
func (b *Board) withTurns(ctx context.Context, t store.Task) analytics.Task {
	turns, err := b.store.GetTurnUsages(t.ID)
	if err != nil {
		// What was spent is still known from the task, only not when.
		logger.Handler.WarnContext(ctx, "analytics: read the turns of a task", "task", t.ID, "error", err)
	}
	return analytics.Task{Task: t, Turns: turns}
}

// spent reports what the workspace spent in a period: its tasks that the
// caller may see, archived ones included, and its chats. With a folder, only the tasks that
// worked in it count, and no chats, which belong to no folder.
func (b *Board) spent(w http.ResponseWriter, r *http.Request, p analytics.Period, folder string) (report analytics.Report, ok bool) {
	parts := map[uuid.UUID][]analytics.Task{}
	for _, t := range b.store.ListWork(r.Context()) {
		if t.IsPart() {
			parts[t.Part.Lead] = append(parts[t.Part.Lead], b.withTurns(r.Context(), t))
		}
	}
	var tasks []analytics.Task
	for _, t := range b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true) {
		if _, in := t.WorktreePaths[folder]; folder != "" && !in {
			continue
		}
		task := b.withTurns(r.Context(), t)
		task.Parts = parts[t.ID]
		tasks = append(tasks, task)
	}
	if folder != "" && len(tasks) == 0 {
		fail(w, r, failAnalyticsWorkspace, nil)
		return report, false
	}
	folders := b.Folders()
	var chats []store.TurnUsageRecord
	var err error
	if folder == "" && len(folders) > 0 && b.configDir != "" {
		if chats, err = store.ReadAgentSessionUsage(b.configDir, b.key, time.Time{}); err != nil {
			fail(w, r, failInternal, err)
			return report, false
		}
	}
	return analytics.Of(p, folders, tasks, chats), true
}
