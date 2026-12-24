// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/store"
)

// StatsResponse is the JSON body returned by GET /api/stats. The rows of
// ByStatus, ByActivity and ByWorkspace each add up to the totals; "unattributed"
// is the row for what no status, activity or folder accounts for.
type StatsResponse struct {
	TotalCostUSD             float64                             `json:"total_cost_usd"`
	TotalInputTokens         int                                 `json:"total_input_tokens"`
	TotalOutputTokens        int                                 `json:"total_output_tokens"`
	TotalCacheTokens         int                                 `json:"total_cache_tokens"` // read and written
	TotalCacheReadTokens     int                                 `json:"total_cache_read_tokens"`
	TotalCacheCreationTokens int                                 `json:"total_cache_creation_tokens"`
	TaskCount                int                                 `json:"task_count"`
	PeriodDays               int                                 `json:"period_days"`
	ByStatus                 map[store.TaskStatus]UsageStat      `json:"by_status"`
	ByActivity               map[store.SandboxActivity]UsageStat `json:"by_activity"`
	ByWorkspace              map[string]UsageStat                `json:"by_workspace"`
	ByFailureCategory        map[store.FailureCategory]UsageStat `json:"by_failure_category"`
	TopTasks                 []TaskCostEntry                     `json:"top_tasks"`
	DailyUsage               []DayStat                           `json:"daily_usage"`
	AgentSessions            map[string]AgentSessionGroupStat    `json:"agent_sessions"`
}

// AgentSessionGroupStat aggregates agent-session round usage for one workspace group.
// The server resolves Paths and Label for the currently active group; stale
// group keys (past groups no longer in use) are surfaced with Label == key
// and Paths == nil so the UI can still render totals.
type AgentSessionGroupStat struct {
	Label      string       `json:"label"`
	Paths      []string     `json:"paths"`
	Usage      UsageStat    `json:"usage"`
	RoundCount int          `json:"round_count"`
	Timeline   []RoundPoint `json:"timeline"`
}

// RoundPoint is a single point on the per-group agent-session cost sparkline.
type RoundPoint struct {
	Timestamp time.Time `json:"timestamp"`
	CostUSD   float64   `json:"cost_usd"`
	Tokens    int       `json:"tokens"`
}

// UsageStat holds aggregated token/cost data for a single bucket.
type UsageStat struct {
	CostUSD             float64 `json:"cost_usd"`
	InputTokens         int     `json:"input_tokens"`
	OutputTokens        int     `json:"output_tokens"`
	CacheReadTokens     int     `json:"cache_read_tokens"`
	CacheCreationTokens int     `json:"cache_creation_tokens"`
	Count               int     `json:"count"`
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
}

// usageStats turns the rows of a report into those of the answer.
func usageStats[K comparable](rows map[K]analytics.Row) map[K]UsageStat {
	stats := make(map[K]UsageStat, len(rows))
	for key, row := range rows {
		stats[key] = UsageStat{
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

// aggregateAgentSessionStats scans `<configDir>/agent-sessions/*/usage.jsonl` for per-
// group agent-session round records and folds them into AgentSessionGroupStat values.
// Only records whose Timestamp is strictly after since are included (zero
// since means all records). The currently active workspace group is resolved
// to a friendly label and path list; stale group keys are returned with
// Label == key and Paths == nil.
//
// An empty or missing agent-session directory yields an empty map (never nil) so
// the JSON response serializes as "agent_sessions":{} rather than "agent_sessions":null.
func aggregateAgentSessionStats(configDir string, activeKey string, activeWorkspaces []string, since time.Time) map[string]AgentSessionGroupStat {
	result := make(map[string]AgentSessionGroupStat)
	if configDir == "" {
		return result
	}
	agentSessionDir := store.AgentSessionsRoot(configDir)
	entries, err := os.ReadDir(agentSessionDir)
	if err != nil {
		return result
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		key := e.Name()
		recs, err := store.ReadAgentSessionUsage(configDir, key, since)
		if err != nil || len(recs) == 0 {
			continue
		}
		stat := AgentSessionGroupStat{RoundCount: len(recs)}
		timeline := make([]RoundPoint, 0, len(recs))
		for _, rec := range recs {
			stat.Usage.CostUSD += rec.CostUSD
			stat.Usage.InputTokens += rec.InputTokens
			stat.Usage.OutputTokens += rec.OutputTokens
			stat.Usage.CacheReadTokens += rec.CacheReadInputTokens
			stat.Usage.CacheCreationTokens += rec.CacheCreationTokens
			timeline = append(timeline, RoundPoint{
				Timestamp: rec.Timestamp,
				CostUSD:   rec.CostUSD,
				Tokens:    rec.InputTokens + rec.OutputTokens,
			})
		}
		stat.Usage.Count = len(recs)
		slices.SortFunc(timeline, func(a, b RoundPoint) int {
			return a.Timestamp.Compare(b.Timestamp)
		})
		stat.Timeline = timeline
		if key == activeKey {
			stat.Paths = slices.Clone(activeWorkspaces)
			stat.Label = agentSessionGroupLabel(activeWorkspaces)
		} else {
			stat.Label = key
		}
		result[key] = stat
	}
	return result
}

// agentSessionGroupLabel builds a human-readable label from a workspace group's
// paths by joining their basenames. Empty input yields an empty string.
func agentSessionGroupLabel(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	return strings.Join(names, ", ")
}

// GetStats aggregates token/cost data across all tasks (including archived)
// and returns a rolled-up analytics summary.
//
// Optional query params:
//   - ?workspace=<repo-root-path>: only the tasks that worked in that folder.
//     Returns 400 if there is none.
//   - ?days=N: only what was spent in the last N days, today included. Omitted
//     or 0 means all time, with a daily chart of the last 30 days.
func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	days, ok := analyticsDays(w, r, 0)
	if !ok {
		return
	}
	period := analytics.Last(days, time.Now())
	report, ok := h.spent(w, r, period, r.URL.Query().Get("workspace"))
	if !ok {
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
		ByFailureCategory:        usageStats(report.ByFailure),
		TopTasks:                 make([]TaskCostEntry, 0, len(report.TopTasks)),
		DailyUsage:               make([]DayStat, 0, len(report.Days)),
	}
	for _, top := range report.TopTasks {
		resp.TopTasks = append(resp.TopTasks, TaskCostEntry{
			ID: top.Task.ID.String(), Title: top.Task.Label(), Status: top.Task.Status, CostUSD: top.CostUSD,
		})
	}
	for _, day := range report.Days {
		resp.DailyUsage = append(resp.DailyUsage, DayStat{
			Date: day.Date, CostUSD: day.CostUSD, InputTokens: day.InputTokens, OutputTokens: day.OutputTokens,
		})
	}

	vis := h.visibleWorkspaces(r.Context())
	activeKey := ""
	if len(vis) > 0 {
		activeKey = h.activeDataKey()
	}
	resp.AgentSessions = aggregateAgentSessionStats(h.configDir, activeKey, vis, period.Since())
	httpjson.Write(w, http.StatusOK, resp)
}
