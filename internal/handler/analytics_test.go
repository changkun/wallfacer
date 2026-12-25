// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"math"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

type spentRow struct {
	CostUSD float64 `json:"cost_usd"`
	Count   int     `json:"count"`
}

type usageReply struct {
	Total      spentRow            `json:"total"`
	ByStatus   map[string]spentRow `json:"by_status"`
	BySubAgent map[string]spentRow `json:"by_sub_agent"`
	TaskCount  int                 `json:"task_count"`
	PeriodDays int                 `json:"period_days"`
}

type statsReply struct {
	TotalCostUSD       float64             `json:"total_cost_usd"`
	TotalCacheTokens   int                 `json:"total_cache_tokens"`
	TotalCacheRead     int                 `json:"total_cache_read_tokens"`
	TotalCacheCreation int                 `json:"total_cache_creation_tokens"`
	TaskCount          int                 `json:"task_count"`
	PeriodDays         int                 `json:"period_days"`
	ByStatus           map[string]spentRow `json:"by_status"`
	ByActivity         map[string]spentRow `json:"by_activity"`
	ByWorkspace        map[string]spentRow `json:"by_workspace"`
	TopTasks           []struct {
		Title   string  `json:"title"`
		CostUSD float64 `json:"cost_usd"`
	} `json:"top_tasks"`
	Days []struct {
		Date    string  `json:"date"`
		CostUSD float64 `json:"cost_usd"`
	} `json:"daily_usage"`
}

func (a *api) analytics(t *testing.T, query string) (usageReply, statsReply) {
	t.Helper()
	usage, stats := a.do(http.MethodGet, "/usage"+query, ""), a.do(http.MethodGet, "/stats"+query, "")
	wantReply(t, usage, http.StatusOK, "")
	wantReply(t, stats, http.StatusOK, "")
	return decode[usageReply](t, usage), decode[statsReply](t, stats)
}

// spend records a turn of a task and what it cost.
func (a *api) spend(t *testing.T, id uuid.UUID, at time.Time, activity store.SandboxActivity, usd float64) {
	t.Helper()
	must(t, a.s.AccumulateSubAgentUsage(t.Context(), id, activity, store.TaskUsage{CostUSD: usd, CacheReadInputTokens: 3, CacheCreationTokens: 4}))
	must(t, a.s.AppendTurnUsage(id, store.TurnUsageRecord{Timestamp: at, SubAgent: activity, CostUSD: usd, CacheReadInputTokens: 3, CacheCreationTokens: 4}))
}

func sumOf(rows map[string]spentRow) (sum float64) {
	for _, row := range rows {
		sum += row.CostUSD
	}
	return sum
}

func same(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Both cost pages show the same total for the same days, and their rows add up
// to it.
func TestAnalytics_PagesAgree(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	a := newManagedAPI(t, ws)
	now := time.Now()
	both := a.seedWith(t, store.TaskStatusWaiting, "", ws, filepath.Join(ws, "wt"))
	a.spend(t, both, now.AddDate(0, 0, -40), store.SandboxActivityImplementation, 1)
	a.spend(t, both, now, store.SandboxActivityImplementation, 2)
	a.spend(t, both, now, store.SandboxActivityTest, 0.5)
	probe, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "Reply with PASS.", Tags: []string{"sandbox-test"}})
	must(t, err)
	a.spend(t, probe.ID, now, store.SandboxActivityImplementation, 9)
	a.seed(t, store.TaskStatusDone, "") // spent nothing

	for _, tc := range []struct {
		query              string
		days, tasks, chart int
		total              float64
		cache              int
	}{
		{"?days=0", 0, 2, 30, 3.5, 9},
		{"?days=7", 7, 1, 7, 2.5, 6},
	} {
		usage, stats := a.analytics(t, tc.query)
		if !same(usage.Total.CostUSD, tc.total) || !same(stats.TotalCostUSD, tc.total) {
			t.Errorf("%s: totals %v and %v, want %v", tc.query, usage.Total.CostUSD, stats.TotalCostUSD, tc.total)
		}
		if usage.TaskCount != tc.tasks || stats.TaskCount != tc.tasks || usage.PeriodDays != tc.days || stats.PeriodDays != tc.days {
			t.Errorf("%s: %+v and %+v", tc.query, usage, stats)
		}
		if stats.TotalCacheRead != tc.cache || stats.TotalCacheCreation != tc.cache/3*4 || stats.TotalCacheTokens != tc.cache/3*7 {
			t.Errorf("%s: cache tokens %+v", tc.query, stats)
		}
		for name, rows := range map[string]map[string]spentRow{
			"usage by status": usage.ByStatus, "usage by sub-agent": usage.BySubAgent,
			"stats by status": stats.ByStatus, "stats by activity": stats.ByActivity, "stats by workspace": stats.ByWorkspace,
		} {
			if !same(sumOf(rows), tc.total) {
				t.Errorf("%s: %s adds up to %v, want %v: %+v", tc.query, name, sumOf(rows), tc.total, rows)
			}
		}
		if n := len(stats.Days); n != tc.chart || !same(stats.Days[n-1].CostUSD, 2.5) || stats.Days[n-1].Date != now.Format(time.DateOnly) {
			t.Errorf("%s: the chart is %+v", tc.query, stats.Days)
		}
	}
	if usage, _ := a.analytics(t, ""); usage.PeriodDays != 7 {
		t.Errorf("usage without days covers %d days, want 7", usage.PeriodDays)
	}
	if rec := a.do(http.MethodGet, "/stats?workspace="+ws, ""); !same(decode[statsReply](t, rec).TotalCostUSD, 3.5) {
		t.Errorf("stats of the folder = %s", rec.Body)
	}
	wantReply(t, a.do(http.MethodGet, "/stats?workspace=/elsewhere", ""), http.StatusBadRequest, `"code":"analytics_folder_without_tasks"`)
}

// The chats and the write-ups of notes of the viewed workspace are part of what it
// spent, those of others are not. A write-up is no message of a chat.
func TestAnalytics_Chats(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	a := newAPI(t, ws)
	for group, usd := range map[string]float64{prompts.WorkspaceDataKey([]string{ws}): 0.25, "another": 4} {
		must(t, store.AppendAgentSessionUsage(a.config, group, store.TurnUsageRecord{Timestamp: time.Now(), CostUSD: usd}))
		must(t, store.AppendAgentSessionUsage(a.config, group, store.TurnUsageRecord{Timestamp: time.Now(), CostUSD: 2 * usd, SubAgent: store.SandboxActivityNote}))
	}
	usage, stats := a.analytics(t, "?days=1")
	if !same(usage.Total.CostUSD, 0.75) || !same(stats.TotalCostUSD, 0.75) || usage.TaskCount != 0 {
		t.Errorf("%+v and %+v, want 0.75 and no task", usage, stats)
	}
	if !same(usage.BySubAgent["note"].CostUSD, 0.5) || stats.ByActivity["note"].Count != 1 {
		t.Errorf("notes = %+v and %+v", usage.BySubAgent, stats.ByActivity)
	}
	if !same(usage.BySubAgent["agent-session"].CostUSD, 0.25) || stats.ByActivity["agent-session"].Count != 1 {
		t.Errorf("chats = %+v and %+v", usage.BySubAgent, stats.ByActivity)
	}
}

func TestAnalytics_UnusableDays(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, path := range []string{"/usage", "/stats", "/debug/spans"} {
		for _, days := range []string{"x", "-1", "2.5", "100000"} {
			wantReply(t, a.do(http.MethodGet, path+"?days="+days, ""), http.StatusUnprocessableEntity, `"code":"analytics_days_invalid"`)
		}
	}
}

// Timing follows the days that are asked for and the workspace.
func TestAnalytics_Timing(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.seed(t, store.TaskStatusDone, "")
	a.seed(t, store.TaskStatusFailed, "")
	probe, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "Reply with PASS.", Tags: []string{"sandbox-test"}})
	must(t, err)
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), probe.ID, store.TaskStatusFailed))

	type timing struct {
		Scanned    int `json:"tasks_scanned"`
		Throughput struct {
			Completed int `json:"total_completed"`
			Failed    int `json:"total_failed"`
			Daily     []struct {
				Date  string `json:"date"`
				Count int    `json:"count"`
			} `json:"daily_completions"`
		} `json:"throughput"`
	}
	read := func(query string) timing {
		t.Helper()
		rec := a.do(http.MethodGet, "/debug/spans"+query, "")
		wantReply(t, rec, http.StatusOK, "")
		return decode[timing](t, rec)
	}
	for query, days := range map[string]int{"": 30, "?days=7": 7} {
		got := read(query)
		if got.Scanned != 2 || got.Throughput.Completed != 1 || got.Throughput.Failed != 1 || len(got.Throughput.Daily) != days {
			t.Errorf("timing%s = %+v, want one done and one failed task over %d days", query, got, days)
			continue
		}
		if last := got.Throughput.Daily[days-1]; last.Count != 1 || last.Date != time.Now().Format(time.DateOnly) {
			t.Errorf("timing%s: today is %+v", query, last)
		}
	}

	read("") // is kept for a while
	other := a.createWorkspace(t, "other", t.TempDir())
	a.ws = other.ID
	if got := read(""); got.Scanned != 0 {
		t.Errorf("another workspace shows the %d tasks of the first", got.Scanned)
	}
}
