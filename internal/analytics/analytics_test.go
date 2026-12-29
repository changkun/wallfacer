// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package analytics_test

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/store"
)

// now is an hour after midnight in a zone where UTC still has the day before.
var now = time.Date(2026, 3, 10, 1, 0, 0, 0, time.FixedZone("east", 5*3600))

func ago(days int) time.Time { return now.AddDate(0, 0, -days) }

func dollars(usd float64) store.TaskUsage {
	return store.TaskUsage{CostUSD: usd, InputTokens: int(usd * 100)}
}

func turn(at time.Time, activity store.SandboxActivity, usd float64) store.TurnUsageRecord {
	return store.TurnUsageRecord{Timestamp: at, SubAgent: activity, CostUSD: usd, InputTokens: int(usd * 100)}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// checkRows checks that the rows have the wanted costs and add up to the total.
func checkRows[K ~string](t *testing.T, name string, rows map[K]analytics.Row, total store.TaskUsage, want map[K]float64) {
	t.Helper()
	var sum store.TaskUsage
	for key, row := range rows {
		sum.Add(row.TaskUsage)
		if !near(row.CostUSD, want[key]) {
			t.Errorf("%s: %q cost %v, want %v", name, key, row.CostUSD, want[key])
		}
	}
	if len(rows) != len(want) {
		t.Errorf("%s: %d rows, want %d: %+v", name, len(rows), len(want), rows)
	}
	if !near(sum.CostUSD, total.CostUSD) || sum.InputTokens != total.InputTokens {
		t.Errorf("%s: rows add up to %+v, the total is %+v", name, sum, total)
	}
}

// fixture has a task of June that was worked on yesterday and is changed today,
// one without records of its turns, one that nothing accounts for, one that has
// not run, and a chat.
func fixture() ([]analytics.Task, []store.TurnUsageRecord) {
	old, started := ago(200), ago(20)
	return []analytics.Task{
		{
			Title: "two folders", Status: store.TaskStatusWaiting, CreatedAt: old, StartedAt: &old, UpdatedAt: now, Usage: dollars(5),
			UsageBreakdown: map[store.SandboxActivity]store.TaskUsage{"implementation": dollars(4), "test": dollars(1)},
			WorktreePaths:  map[string]string{"/a": "x", "/b": "y"},
			Turns:          []store.TurnUsageRecord{turn(old, "implementation", 1), turn(ago(1), "implementation", 3), turn(ago(1), "test", 1)},
		},
		{
			Title: "no records", Status: store.TaskStatusDone, CreatedAt: old, StartedAt: &started, UpdatedAt: now, Usage: dollars(2),
			UsageBreakdown: map[store.SandboxActivity]store.TaskUsage{"implementation": dollars(2)},
			WorktreePaths:  map[string]string{"/a": "x"},
			RetryHistory:   []store.RetryRecord{{FailureCategory: store.FailureCategoryTimeout}},
		},
		{Title: "no breakdown", Status: store.TaskStatusDone, CreatedAt: ago(2), Usage: dollars(3)},
		{Title: "not run", Status: store.TaskStatusBacklog, CreatedAt: now},
	}, []store.TurnUsageRecord{turn(now, store.SandboxActivityAgentSession, 0.5), turn(old, store.SandboxActivityAgentSession, 7)}
}

func TestOf_AllTime(t *testing.T) {
	tasks, chats := fixture()
	r := analytics.Of(analytics.Last(0, now), []string{"/b", "/a"}, tasks, chats)
	if !near(r.Total.CostUSD, 17.5) || r.Tasks != 4 {
		t.Errorf("total %v of %d tasks, want 17.5 of 4", r.Total.CostUSD, r.Tasks)
	}
	checkRows(t, "status", r.ByStatus, r.Total, map[store.TaskStatus]float64{"waiting": 5, "done": 5, "backlog": 0, analytics.Unattributed: 7.5})
	checkRows(t, "activity", r.ByActivity, r.Total, map[store.SandboxActivity]float64{
		"implementation": 6, "test": 1, store.SandboxActivityAgentSession: 7.5, analytics.Unattributed: 3,
	})
	checkRows(t, "folder", r.ByFolder, r.Total, map[string]float64{"/b": 5, "/a": 2, analytics.Unattributed: 10.5})
	if row := r.ByFailure[store.FailureCategoryTimeout]; row.Count != 1 || !near(row.CostUSD, 2) {
		t.Errorf("failures = %+v", r.ByFailure)
	}
	if len(r.Days) != 30 || r.Days[29].Date != "2026-03-10" || !near(r.Days[28].CostUSD, 4) {
		t.Errorf("the chart has %d days and ends with %+v", len(r.Days), r.Days[len(r.Days)-2:])
	}
	if top := r.TopTasks; len(top) != 4 || top[0].Task.Title != "two folders" || top[1].Task.Title != "no breakdown" {
		t.Errorf("top tasks = %+v", top)
	}
}

func TestOf_APeriodCountsWhatWasSpentInIt(t *testing.T) {
	tasks, chats := fixture()
	r := analytics.Of(analytics.Last(7, now), []string{"/a", "/b"}, tasks, chats)
	if !near(r.Total.CostUSD, 7.5) || r.Tasks != 2 {
		t.Errorf("total %v of %d tasks, want 7.5 of 2", r.Total.CostUSD, r.Tasks)
	}
	checkRows(t, "status", r.ByStatus, r.Total, map[store.TaskStatus]float64{"waiting": 4, "done": 3, analytics.Unattributed: 0.5})
	checkRows(t, "folder", r.ByFolder, r.Total, map[string]float64{"/a": 4, analytics.Unattributed: 3.5})
	none := map[analytics.Outcome]float64{}
	want := []analytics.Day{
		{Date: "2026-03-04", ByOutcome: none}, {Date: "2026-03-05", ByOutcome: none}, {Date: "2026-03-06", ByOutcome: none}, {Date: "2026-03-07", ByOutcome: none},
		{Date: "2026-03-08", TaskUsage: dollars(3), ByOutcome: map[analytics.Outcome]float64{analytics.Merged: 3}},
		{Date: "2026-03-09", TaskUsage: dollars(4), ByOutcome: map[analytics.Outcome]float64{analytics.Waiting: 4}},
		{Date: "2026-03-10", TaskUsage: dollars(0.5), ByOutcome: map[analytics.Outcome]float64{analytics.Other: 0.5}},
	}
	if !reflect.DeepEqual(r.Days, want) {
		t.Errorf("days = %+v, want %+v", r.Days, want)
	}
}

// What a task has spent counts for what has become of it.
func TestOf_WhatTheMoneyBrought(t *testing.T) {
	merged := []store.Merge{{At: now}}
	var tasks []analytics.Task
	spent := func(title string, usd float64, task store.Task) {
		task.Title, task.CreatedAt, task.Usage = title, now, dollars(usd)
		tasks = append(tasks, analytics.Task{Task: task})
	}
	spent("done", 1, store.Task{Status: store.TaskStatusDone})
	spent("done, then failed", 2, store.Task{Status: store.TaskStatusFailed, Merges: merged})
	spent("changed again without a change", 4, store.Task{Status: store.TaskStatusDone, Unchanged: true, Merges: merged})
	spent("answers a question", 8, store.Task{Status: store.TaskStatusDone, Unchanged: true})
	spent("has a title", 16, store.Task{Status: store.TaskStatusBacklog})
	spent("waits", 32, store.Task{Status: store.TaskStatusWaiting})
	spent("runs", 64, store.Task{Status: store.TaskStatusInProgress})
	spent("lands", 128, store.Task{Status: store.TaskStatusCommitting})
	spent("failed", 256, store.Task{Status: store.TaskStatusFailed})
	spent("dropped", 512, store.Task{Status: store.TaskStatusCancelled})
	for range 5 {
		spent("dropped early", 0.5, store.Task{Status: store.TaskStatusCancelled})
	}
	spent("dropped at once", 0, store.Task{Status: store.TaskStatusCancelled})

	r := analytics.Of(analytics.Last(0, now), nil, tasks, nil)
	want := map[analytics.Outcome]float64{
		analytics.Merged: 7, analytics.Other: 24, analytics.Waiting: 32, analytics.Working: 192, analytics.Failed: 256, analytics.Dropped: 514.5,
	}
	checkRows(t, "outcome", r.ByOutcome, r.Total, want)
	if n := r.ByOutcome[analytics.Dropped].Count; n != 6 {
		t.Errorf("%d tasks were dropped, want 6 that spent something", n)
	}
	if today := r.Days[len(r.Days)-1].ByOutcome; !reflect.DeepEqual(today, want) {
		t.Errorf("today has %v, want %v", today, want)
	}
	var vain []string
	for _, c := range r.InVain {
		vain = append(vain, c.Task.Title)
	}
	if want := []string{"dropped", "failed", "dropped early", "dropped early", "dropped early"}; !slices.Equal(vain, want) {
		t.Errorf("in vain were %q, want %q", vain, want)
	}
}

// A period begins at midnight of its first day where the person is.
func TestPeriod_BeginsAtMidnight(t *testing.T) {
	midnight := time.Date(2026, 3, 9, 0, 0, 0, 0, now.Location())
	p := analytics.Last(2, now)
	if !p.Includes(midnight.UTC()) || p.Includes(midnight.Add(-time.Second)) || p.Date(midnight.UTC()) != "2026-03-09" {
		t.Errorf("the last two days begin at %v, want %v", p.Since(), midnight)
	}
	if all := analytics.Last(0, now); !all.Includes(time.Time{}) {
		t.Error("all time leaves something out")
	}
}
