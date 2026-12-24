// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package analytics_test

import (
	"math"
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
// not run, a harness test, and a chat.
func fixture() ([]analytics.Task, []store.TurnUsageRecord) {
	old, started := ago(200), ago(20)
	return []analytics.Task{
		{
			Task: store.Task{
				Title: "two folders", Status: store.TaskStatusWaiting, CreatedAt: old, StartedAt: &old, UpdatedAt: now, Usage: dollars(5),
				UsageBreakdown: map[store.SandboxActivity]store.TaskUsage{"implementation": dollars(4), "test": dollars(1)},
				WorktreePaths:  map[string]string{"/a": "x", "/b": "y"},
			},
			Turns: []store.TurnUsageRecord{turn(old, "", 1), turn(ago(1), "implementation", 3), turn(ago(1), "test", 1)},
		},
		{Task: store.Task{
			Title: "no records", Status: store.TaskStatusDone, CreatedAt: old, StartedAt: &started, UpdatedAt: now, Usage: dollars(2),
			UsageBreakdown: map[store.SandboxActivity]store.TaskUsage{"implementation": dollars(2)},
			WorktreePaths:  map[string]string{"/a": "x"},
			RetryHistory:   []store.RetryRecord{{FailureCategory: store.FailureCategoryTimeout}},
		}},
		{Task: store.Task{Title: "no breakdown", Status: store.TaskStatusDone, CreatedAt: ago(2), Usage: dollars(3)}},
		{Task: store.Task{Title: "not run", Status: store.TaskStatusBacklog, CreatedAt: now}},
		{Task: store.Task{Tags: []string{"sandbox-test"}, Status: store.TaskStatusFailed, CreatedAt: now, Usage: dollars(9)}},
	}, []store.TurnUsageRecord{turn(now, "", 0.5), turn(old, "", 7)}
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
	want := []analytics.Day{
		{Date: "2026-03-04"}, {Date: "2026-03-05"}, {Date: "2026-03-06"}, {Date: "2026-03-07"},
		{Date: "2026-03-08", TaskUsage: dollars(3)}, {Date: "2026-03-09", TaskUsage: dollars(4)}, {Date: "2026-03-10", TaskUsage: dollars(0.5)},
	}
	if len(r.Days) != len(want) {
		t.Fatalf("days = %+v", r.Days)
	}
	for i := range want {
		if r.Days[i] != want[i] {
			t.Errorf("day = %+v, want %+v", r.Days[i], want[i])
		}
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
