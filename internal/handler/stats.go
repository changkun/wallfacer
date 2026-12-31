// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// StatsResponse is the JSON body returned by GET …/stats. The rows of
// ByStatus, ByActivity, ByWorkspace and ByOutcome each add up to the totals;
// "unattributed" is the row for what no status, activity or folder accounts for.
type StatsResponse struct {
	TotalCostUSD             float64                                  `json:"total_cost_usd"`
	TotalInputTokens         int                                      `json:"total_input_tokens"`
	TotalOutputTokens        int                                      `json:"total_output_tokens"`
	TotalCacheTokens         int                                      `json:"total_cache_tokens"` // read and written
	TotalCacheReadTokens     int                                      `json:"total_cache_read_tokens"`
	TotalCacheCreationTokens int                                      `json:"total_cache_creation_tokens"`
	TaskCount                int                                      `json:"task_count"`
	PeriodDays               int                                      `json:"period_days"`
	ByStatus                 map[store.TaskStatus]core.UsageStat      `json:"by_status"`
	ByActivity               map[store.SandboxActivity]core.UsageStat `json:"by_activity"`
	ByWorkspace              map[string]core.UsageStat                `json:"by_workspace"`
	// ByOutcome has what became of the work. Its count has only tasks that spent something.
	ByOutcome         map[analytics.Outcome]core.UsageStat     `json:"by_outcome"`
	ByFailureCategory map[store.FailureCategory]core.UsageStat `json:"by_failure_category"`
	TopTasks          []TaskCostEntry                          `json:"top_tasks"`
	// InVain are the tasks that cost the most and failed or were dropped.
	InVain     []TaskCostEntry `json:"in_vain"`
	DailyUsage []DayStat       `json:"daily_usage"`
	// AgentSessions are the chats of all workspaces, by data key. The tasks above are those of
	// one workspace.
	AgentSessions map[string]core.AgentSessionGroupStat `json:"agent_sessions"`
}

// TaskCostEntry holds abbreviated task information for the top-cost list.
type TaskCostEntry struct {
	ID      string           `json:"id"`
	Title   string           `json:"title"`
	Status  store.TaskStatus `json:"status"`
	CostUSD float64          `json:"cost_usd"`
}

// DayStat holds usage totals for a single calendar day.
type DayStat struct {
	Date         string  `json:"date"` // "2006-01-02"
	CostUSD      float64 `json:"cost_usd"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	// ByOutcome is the cost by what has become of the work until now.
	ByOutcome map[analytics.Outcome]float64 `json:"by_outcome"`
}

// taskCosts turns the tasks of a report into those of the answer.
func taskCosts(tasks []analytics.TaskCost) []TaskCostEntry {
	entries := make([]TaskCostEntry, 0, len(tasks))
	for _, t := range tasks {
		entries = append(entries, TaskCostEntry{ID: t.Task.ID.String(), Title: t.Task.Label(), Status: t.Task.Status, CostUSD: t.CostUSD})
	}
	return entries
}

// usageStats turns the rows of a report into those of the answer.
func usageStats[K comparable](rows map[K]analytics.Row) map[K]core.UsageStat {
	stats := make(map[K]core.UsageStat, len(rows))
	for key, row := range rows {
		stats[key] = core.UsageStat{
			CostUSD:             row.CostUSD,
			InputTokens:         row.InputTokens,
			OutputTokens:        row.OutputTokens,
			CacheReadTokens:     row.CacheReadInputTokens,
			CacheCreationTokens: row.CacheCreationTokens,
			Count:               row.Count,
		}
	}
	return stats
}

// GetStats aggregates token/cost data across all tasks (including archived)
// and returns a rolled-up analytics summary.
//
// Optional query params:
//   - ?workspace=<repo-root-path>: only the tasks that worked in that folder.
//     Returns 400 if there is none.
//   - ?days=N: only what was spent in the last N days, today included. Omitted
//     or 0 means all time, with a daily chart of the last 30 days.
func (b *Board) GetStats(w http.ResponseWriter, r *http.Request) {
	days, ok := analyticsDays(w, r, 0)
	if !ok {
		return
	}
	period := analytics.Last(days, time.Now())
	report, ok := b.spent(w, r, period, r.URL.Query().Get("workspace"))
	if !ok {
		return
	}
	chats, err := b.ChatSpending(period.Since())
	if err != nil {
		fail(w, r, failure.Internal, err)
		return
	}
	resp := StatsResponse{
		TotalCostUSD:             report.Total.CostUSD,
		TotalInputTokens:         report.Total.InputTokens,
		TotalOutputTokens:        report.Total.OutputTokens,
		TotalCacheTokens:         report.Total.CacheReadInputTokens + report.Total.CacheCreationTokens,
		TotalCacheReadTokens:     report.Total.CacheReadInputTokens,
		TotalCacheCreationTokens: report.Total.CacheCreationTokens,
		TaskCount:                report.Tasks,
		PeriodDays:               days,
		ByStatus:                 usageStats(report.ByStatus),
		ByActivity:               usageStats(report.ByActivity),
		ByWorkspace:              usageStats(report.ByFolder),
		ByOutcome:                usageStats(report.ByOutcome),
		ByFailureCategory:        usageStats(report.ByFailure),
		TopTasks:                 taskCosts(report.TopTasks),
		InVain:                   taskCosts(report.InVain),
		DailyUsage:               make([]DayStat, 0, len(report.Days)),
		AgentSessions:            chats,
	}
	for _, day := range report.Days {
		resp.DailyUsage = append(resp.DailyUsage, DayStat{
			Date: day.Date, CostUSD: day.CostUSD, InputTokens: day.InputTokens, OutputTokens: day.OutputTokens, ByOutcome: day.ByOutcome,
		})
	}

	reply.JSON(w, http.StatusOK, resp)
}
