// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strconv"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// usageResponse is the JSON body returned by GET /api/usage. The rows of
// ByStatus and of BySubAgent add up to Total; "unattributed" is the row for what
// no status or no sub-agent accounts for.
type usageResponse struct {
	Total      store.TaskUsage                           `json:"total"`
	ByStatus   map[store.TaskStatus]store.TaskUsage      `json:"by_status"`
	BySubAgent map[store.SandboxActivity]store.TaskUsage `json:"by_sub_agent"`
	TaskCount  int                                       `json:"task_count"`
	PeriodDays int                                       `json:"period_days"`
}

var (
	failAnalyticsDays = newFailure(http.StatusUnprocessableEntity, "analytics_days_invalid",
		"The number of days has to be a whole number from 0 to 3650. Use 0 for all time.")
	failAnalyticsWorkspace = newFailure(http.StatusBadRequest, "analytics_folder_without_tasks",
		"No task has worked in this folder. Choose another one.")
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

// spent reports what the viewed workspace spent in a period: its tasks,
// archived ones included, and its chats. With a folder, only the tasks that
// worked in it count, and no chats, which belong to no folder.
func (h *Handler) spent(w http.ResponseWriter, r *http.Request, p analytics.Period, folder string) (report analytics.Report, ok bool) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return report, false
	}
	stored, err := s.ListTasks(r.Context(), true)
	if err != nil {
		fail(w, r, failInternal, err)
		return report, false
	}
	var tasks []analytics.Task
	for _, t := range stored {
		if _, in := t.WorktreePaths[folder]; folder != "" && !in {
			continue
		}
		turns, err := s.GetTurnUsages(t.ID)
		if err != nil {
			// What was spent is still known from the task, only not when.
			logger.Handler.WarnContext(r.Context(), "analytics: read the turns of a task", "task", t.ID, "error", err)
		}
		tasks = append(tasks, analytics.Task{Task: t, Turns: turns})
	}
	if folder != "" && len(tasks) == 0 {
		fail(w, r, failAnalyticsWorkspace, nil)
		return report, false
	}
	folders := h.visibleWorkspaces(r.Context())
	var chats []store.TurnUsageRecord
	if folder == "" && len(folders) > 0 && h.configDir != "" {
		if chats, err = store.ReadAgentSessionUsage(h.configDir, h.activeDataKey(), time.Time{}); err != nil {
			fail(w, r, failInternal, err)
			return report, false
		}
	}
	return analytics.Of(p, folders, tasks, chats), true
}

// GetUsageStats aggregates token/cost data and returns a summary.
// Query param: days=N (0 = all time, default 7).
func (h *Handler) GetUsageStats(w http.ResponseWriter, r *http.Request) {
	days, ok := analyticsDays(w, r, 7)
	if !ok {
		return
	}
	report, ok := h.spent(w, r, analytics.Last(days, time.Now()), "")
	if !ok {
		return
	}
	resp := usageResponse{
		Total:      report.Total,
		ByStatus:   make(map[store.TaskStatus]store.TaskUsage),
		BySubAgent: make(map[store.SandboxActivity]store.TaskUsage),
		TaskCount:  report.Tasks,
		PeriodDays: days,
	}
	for status, row := range report.ByStatus {
		resp.ByStatus[status] = row.TaskUsage
	}
	for activity, row := range report.ByActivity {
		resp.BySubAgent[activity] = row.TaskUsage
	}
	httpjson.Write(w, http.StatusOK, resp)
}
