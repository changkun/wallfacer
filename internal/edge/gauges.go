// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// registerMetrics declares the series that are read when /metrics is scraped,
// and the counter of the watchers so that it is there before they act.
func registerMetrics(reg *metrics.Registry, wsMgr *workspace.Manager, r *runner.Runner) {
	reg.Gauge("wallfacer_tasks_total",
		"Number of tasks grouped by status and archived flag.",
		func() []metrics.LabeledValue { return tasksByStatus(wsMgr) })
	reg.Gauge("wallfacer_failed_tasks_by_category",
		"Number of currently-failed (non-archived) tasks grouped by failure_category.",
		func() []metrics.LabeledValue { return failedTasksByCategory(wsMgr) })
	reg.Gauge("wallfacer_store_subscribers",
		"Number of active SSE subscribers listening for task state changes.",
		single(func() float64 {
			n := 0
			for _, open := range wsMgr.Opened() {
				n += open.Store.SubscriberCount()
			}
			return float64(n)
		}))
	reg.Gauge("wallfacer_running_containers",
		"Number of agent processes that run now.",
		single(func() float64 {
			processes, err := r.ListProcesses()
			if err != nil {
				return 0
			}
			return float64(len(processes))
		}))
	reg.Gauge("wallfacer_background_goroutines",
		"Number of outstanding background goroutines tracked by the runner.",
		single(func() float64 { return float64(len(r.PendingGoroutines())) }))
	reg.Gauge("wallfacer_circuit_breaker_open",
		"1 when launches of agents are held back after repeated failures, 0 otherwise.",
		single(func() float64 {
			if r.LaunchBreakerOpen() {
				return 1
			}
			return 0
		}))
	reg.Counter("wallfacer_autoimplement_actions_total",
		"Total number of autonomous actions taken by autoimplement watchers, by watcher and outcome.")
}

// single makes a gauge of one series without labels.
func single(value func() float64) func() []metrics.LabeledValue {
	return func() []metrics.LabeledValue { return []metrics.LabeledValue{{Value: value()}} }
}

func tasksByStatus(wsMgr *workspace.Manager) []metrics.LabeledValue {
	type key struct{ status, archived string }
	counts := make(map[key]int)
	for _, t := range openTasks(wsMgr, true) {
		counts[key{string(t.Status), fmt.Sprintf("%v", t.Archived)}]++
	}
	vals := make([]metrics.LabeledValue, 0, len(counts))
	for k, n := range counts {
		vals = append(vals, metrics.LabeledValue{
			Labels: map[string]string{"status": k.status, "archived": k.archived},
			Value:  float64(n),
		})
	}
	return vals
}

func failedTasksByCategory(wsMgr *workspace.Manager) []metrics.LabeledValue {
	counts := make(map[string]int)
	for _, t := range openTasks(wsMgr, false) {
		if t.Status == store.TaskStatusFailed {
			counts[cmp.Or(string(t.FailureCategory), "unknown")]++
		}
	}
	vals := make([]metrics.LabeledValue, 0, len(counts))
	for category, n := range counts {
		vals = append(vals, metrics.LabeledValue{
			Labels: map[string]string{"category": category},
			Value:  float64(n),
		})
	}
	return vals
}

// openTasks returns the tasks of the open workspaces, without the records of
// harness tests.
func openTasks(wsMgr *workspace.Manager, archived bool) []store.Task {
	var tasks []store.Task
	for _, open := range wsMgr.Opened() {
		tasks = append(tasks, open.Store.ListTasks(context.Background(), archived)...)
	}
	return slices.DeleteFunc(tasks, func(t store.Task) bool { return t.IsHarnessTest() })
}
