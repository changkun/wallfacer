// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

type spentRow struct {
	CostUSD float64 `json:"cost_usd"`
	Count   int     `json:"count"`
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
	ByOutcome map[string]spentRow `json:"by_outcome"`
	InVain    []struct {
		Title  string `json:"title"`
		Status string `json:"status"`
	} `json:"in_vain"`
	Days []struct {
		Date      string             `json:"date"`
		CostUSD   float64            `json:"cost_usd"`
		ByOutcome map[string]float64 `json:"by_outcome"`
	} `json:"daily_usage"`
}

func (a *api) analytics(t *testing.T, query string) statsReply {
	t.Helper()
	stats := a.do(http.MethodGet, "/stats"+query, "")
	wantReply(t, stats, http.StatusOK, "")
	return decode[statsReply](t, stats)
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

// The rows of what was spent add up to its total, for all time and for some days.
func TestAnalytics_RowsAddUp(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	a := newManagedAPI(t, ws)
	now := time.Now()
	both := a.seedWith(t, store.TaskStatusWaiting, "", ws, filepath.Join(ws, "wt"))
	a.spend(t, both, now.AddDate(0, 0, -40), store.SandboxActivityImplementation, 1)
	a.spend(t, both, now, store.SandboxActivityImplementation, 2)
	a.spend(t, both, now, store.SandboxActivityTest, 0.5)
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
		stats := a.analytics(t, tc.query)
		if !same(stats.TotalCostUSD, tc.total) {
			t.Errorf("%s: total %v, want %v", tc.query, stats.TotalCostUSD, tc.total)
		}
		if stats.TaskCount != tc.tasks || stats.PeriodDays != tc.days {
			t.Errorf("%s: %+v", tc.query, stats)
		}
		if stats.TotalCacheRead != tc.cache || stats.TotalCacheCreation != tc.cache/3*4 || stats.TotalCacheTokens != tc.cache/3*7 {
			t.Errorf("%s: cache tokens %+v", tc.query, stats)
		}
		for name, rows := range map[string]map[string]spentRow{
			"by status": stats.ByStatus, "by activity": stats.ByActivity, "by workspace": stats.ByWorkspace, "by outcome": stats.ByOutcome,
		} {
			if !same(sumOf(rows), tc.total) {
				t.Errorf("%s: %s adds up to %v, want %v: %+v", tc.query, name, sumOf(rows), tc.total, rows)
			}
		}
		if n := len(stats.Days); n != tc.chart || !same(stats.Days[n-1].CostUSD, 2.5) || stats.Days[n-1].Date != now.Format(time.DateOnly) {
			t.Errorf("%s: the chart is %+v", tc.query, stats.Days)
		}
	}
	if rec := a.do(http.MethodGet, "/stats?workspace="+ws, ""); !same(decode[statsReply](t, rec).TotalCostUSD, 3.5) {
		t.Errorf("stats of the folder = %s", rec.Body)
	}
	wantReply(t, a.do(http.MethodGet, "/stats?workspace=/elsewhere", ""), http.StatusBadRequest, `"code":"analytics_folder_without_tasks"`)
}

// Each day has what became of the work until now, and the tasks that cost something and
// brought nothing are named.
func TestAnalytics_WhatBecameOfIt(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	now := time.Now()
	failed := a.seed(t, store.TaskStatusFailed, "")
	a.spend(t, failed, now.AddDate(0, 0, -1), store.SandboxActivityImplementation, 2)
	a.spend(t, a.seed(t, store.TaskStatusWaiting, ""), now, store.SandboxActivityImplementation, 1)
	stats := a.analytics(t, "?days=2")
	if len(stats.Days) != 2 || !same(stats.Days[0].ByOutcome["failed"], 2) || !same(stats.Days[1].ByOutcome["waiting"], 1) {
		t.Errorf("the days are %+v", stats.Days)
	}
	if row := stats.ByOutcome["failed"]; row.Count != 1 || !same(row.CostUSD, 2) {
		t.Errorf("by outcome: %+v", stats.ByOutcome)
	}
	if len(stats.InVain) != 1 || stats.InVain[0].Status != "failed" {
		t.Errorf("in vain: %+v", stats.InVain)
	}
	if empty := a.do(http.MethodGet, "/stats?days=1", ""); !strings.Contains(empty.Body.String(), `"in_vain":[]`) {
		t.Errorf("without such a task the answer is %s, want an empty list", empty.Body)
	}
}

// The chats and the write-ups of notes of the viewed workspace are part of what it
// spent, those of others are not. A write-up is no message of a chat.
func TestAnalytics_Chats(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	a := newAPI(t, ws)
	for group, usd := range map[string]float64{workspacetest.DataKey: 0.25, "another": 4} {
		must(t, store.AppendAgentSessionUsage(a.config, group, store.TurnUsageRecord{Timestamp: time.Now(), CostUSD: usd, SubAgent: store.SandboxActivityAgentSession}))
		must(t, store.AppendAgentSessionUsage(a.config, group, store.TurnUsageRecord{Timestamp: time.Now(), CostUSD: 2 * usd, SubAgent: store.SandboxActivityNote}))
	}
	stats := a.analytics(t, "?days=1")
	if !same(stats.TotalCostUSD, 0.75) || stats.TaskCount != 0 {
		t.Errorf("%+v, want 0.75 and no task", stats)
	}
	if notes := stats.ByActivity["note"]; !same(notes.CostUSD, 0.5) || notes.Count != 1 {
		t.Errorf("notes = %+v", notes)
	}
	if chats := stats.ByActivity["agent-session"]; !same(chats.CostUSD, 0.25) || chats.Count != 1 {
		t.Errorf("chats = %+v", chats)
	}
}

func TestAnalytics_UnusableDays(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, path := range []string{"/stats", "/debug/spans"} {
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

// What the parts have cost is in the sum of the workspace once, and is that of the task.
func TestAnalytics_OfATaskWithParts(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	a := newManagedAPI(t, ws)
	lead := a.seedWith(t, store.TaskStatusWaiting, "", ws, t.TempDir())
	part := a.seedPart(t, lead, "part", store.TaskStatusDone)
	a.spend(t, lead, time.Now(), store.SandboxActivityImplementation, 1)
	a.spend(t, part, time.Now(), store.SandboxActivityImplementation, 2)
	for _, query := range []string{"?days=0", "?days=7"} {
		stats := a.analytics(t, query)
		if !same(stats.TotalCostUSD, 3) || stats.TaskCount != 1 || !same(sumOf(stats.ByStatus), 3) || !same(sumOf(stats.ByActivity), 3) {
			t.Errorf("%s: %+v, want 3 dollars of one task", query, stats)
		}
	}
	rec := a.do(http.MethodGet, "/stats?workspace="+ws, "")
	if got := decode[statsReply](t, rec); !same(got.TotalCostUSD, 3) {
		t.Errorf("the folder has cost %s", rec.Body)
	}
}
