// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"runtime"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/store"
)

// launchBreakerStatus tells whether agents can be started: the breaker opens
// after several starts in a row have failed.
type launchBreakerStatus struct {
	State    string `json:"state"`
	Failures int    `json:"failures"`
}

// runtimeStatusResponse is the JSON shape returned by GET /api/debug/runtime.
type runtimeStatusResponse struct {
	Goroutines       []string                 `json:"goroutines"`
	GoGoroutineCount int                      `json:"go_goroutine_count"`
	GoHeapAllocBytes uint64                   `json:"go_heap_alloc_bytes"`
	TaskStates       map[store.TaskStatus]int `json:"task_states"`
	ActiveAgents     int                      `json:"active_containers"`
	LaunchBreaker    launchBreakerStatus      `json:"container_circuit"`
	WorkerStats      executor.WorkerStatsInfo `json:"worker_stats"`
	Timestamp        time.Time                `json:"timestamp"`
}

// GetRuntimeStatus returns a live snapshot of server internals for operational
// debugging: in-flight background goroutine labels, Go runtime memory and
// goroutine counts, task counts by status, and the number of running agents.
func (h *Handler) GetRuntimeStatus(w http.ResponseWriter, r *http.Request) {
	named := h.namedTasks(r)

	// In-flight background goroutine labels.
	goroutines := append([]string{}, h.PendingBackground()...)
	for _, label := range h.runner.PendingGoroutines() {
		goroutines = append(goroutines, named.label(label))
	}

	// Go runtime stats.
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// Task counts of all open workspaces grouped by status (include archived tasks).
	taskStates := map[store.TaskStatus]int{
		store.TaskStatusBacklog:    0,
		store.TaskStatusInProgress: 0,
		store.TaskStatusWaiting:    0,
		store.TaskStatusDone:       0,
		store.TaskStatusFailed:     0,
		store.TaskStatusCancelled:  0,
		store.TaskStatusCommitting: 0,
	}
	for _, open := range h.workspace.Opened() {
		for _, t := range open.Store.TasksForPrincipal(r.Context(), principalFromRequest(r), true) {
			if !t.IsHarnessTest() {
				taskStates[t.Status]++
			}
		}
	}

	httpjson.Write(w, http.StatusOK, runtimeStatusResponse{
		Goroutines:       goroutines,
		GoGoroutineCount: runtime.NumGoroutine(),
		GoHeapAllocBytes: m.HeapAlloc,
		TaskStates:       taskStates,
		ActiveAgents:     len(h.runningProcesses(named)),
		LaunchBreaker: launchBreakerStatus{
			State:    h.runner.LaunchBreakerState(),
			Failures: h.runner.LaunchBreakerFailures(),
		},
		WorkerStats: executor.WorkerStatsInfo{},
		Timestamp:   time.Now().UTC(),
	})
}
