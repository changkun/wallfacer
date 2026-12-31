// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"runtime"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/reply"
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
	Timestamp        time.Time                `json:"timestamp"`
}

// GetRuntimeStatus returns a live snapshot of server internals for operational
// debugging: in-flight background goroutine labels, Go runtime memory and
// goroutine counts, task counts by status, and the number of running agents.
func (h *Handler) GetRuntimeStatus(w http.ResponseWriter, r *http.Request) {
	// In-flight background goroutine labels.
	goroutines := slices.Concat([]string{}, h.PendingBackground(), h.Runner.PendingGoroutines())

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
	for _, open := range h.Workspaces.Opened() {
		for _, t := range open.Store.ListTasks(r.Context(), true) {
			taskStates[t.Status]++
		}
	}

	agents, _ := h.Runner.ListProcesses() // an error counts as none
	reply.JSON(w, http.StatusOK, runtimeStatusResponse{
		Goroutines:       goroutines,
		GoGoroutineCount: runtime.NumGoroutine(),
		GoHeapAllocBytes: m.HeapAlloc,
		TaskStates:       taskStates,
		ActiveAgents:     len(agents),
		LaunchBreaker: launchBreakerStatus{
			State:    h.Runner.LaunchBreakerState(),
			Failures: h.Runner.LaunchBreakerFailures(),
		},
		Timestamp: time.Now().UTC(),
	})
}
