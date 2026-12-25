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

// containerCircuitStatus is the JSON shape for the container circuit breaker
// snapshot inside runtimeStatusResponse.
type containerCircuitStatus struct {
	State    string `json:"state"`
	Failures int    `json:"failures"`
}

// runtimeStatusResponse is the JSON shape returned by GET /api/debug/runtime.
type runtimeStatusResponse struct {
	Goroutines       []string                 `json:"goroutines"`
	GoGoroutineCount int                      `json:"go_goroutine_count"`
	GoHeapAllocBytes uint64                   `json:"go_heap_alloc_bytes"`
	TaskStates       map[store.TaskStatus]int `json:"task_states"`
	ActiveContainers int                      `json:"active_containers"`
	ContainerCircuit containerCircuitStatus   `json:"container_circuit"`
	WorkerStats      executor.WorkerStatsInfo `json:"worker_stats"`
	Timestamp        time.Time                `json:"timestamp"`
}

// GetRuntimeStatus returns a live snapshot of server internals for operational
// debugging: in-flight background goroutine labels, Go runtime memory and
// goroutine counts, task counts by status, and the number of running containers.
func (h *Handler) GetRuntimeStatus(w http.ResponseWriter, r *http.Request) {
	// In-flight background goroutine labels.
	goroutines := append([]string{}, h.PendingBackground()...)
	goroutines = append(goroutines, h.runner.PendingGoroutines()...)

	// Go runtime stats.
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// Task counts grouped by status (include archived tasks).
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	tasks, _ := s.ListTasks(r.Context(), true)
	taskStates := map[store.TaskStatus]int{
		store.TaskStatusBacklog:    0,
		store.TaskStatusInProgress: 0,
		store.TaskStatusWaiting:    0,
		store.TaskStatusDone:       0,
		store.TaskStatusFailed:     0,
		store.TaskStatusCancelled:  0,
		store.TaskStatusCommitting: 0,
	}
	for _, t := range tasks {
		if t.IsHarnessTest() {
			continue
		}
		taskStates[t.Status]++
	}

	// Count running containers (errors treated as zero).
	containers, _ := h.runner.ListProcesses()
	activeContainers := 0
	for _, c := range containers {
		if c.State == "running" {
			activeContainers++
		}
	}

	httpjson.Write(w, http.StatusOK, runtimeStatusResponse{
		Goroutines:       goroutines,
		GoGoroutineCount: runtime.NumGoroutine(),
		GoHeapAllocBytes: m.HeapAlloc,
		TaskStates:       taskStates,
		ActiveContainers: activeContainers,
		ContainerCircuit: containerCircuitStatus{
			State:    h.runner.LaunchBreakerState(),
			Failures: h.runner.LaunchBreakerFailures(),
		},
		WorkerStats: executor.WorkerStatsInfo{},
		Timestamp:   time.Now().UTC(),
	})
}
