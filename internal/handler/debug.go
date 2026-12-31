// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"runtime"
	"time"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// runningAgent is an agent process that runs now.
type runningAgent struct {
	TaskID string `json:"task_id"`
	Name   string `json:"name"`
}

// runningAgents holds how many agent processes run, and which.
type runningAgents struct {
	Count int            `json:"count"`
	Items []runningAgent `json:"items"`
}

// healthResponse is the JSON shape returned by GET /api/debug/health.
type healthResponse struct {
	Goroutines    int                      `json:"goroutines"`
	TasksByStatus map[store.TaskStatus]int `json:"tasks_by_status"`
	RunningAgents runningAgents            `json:"running_containers"`
	UptimeSeconds float64                  `json:"uptime_seconds"`
}

// GetSpanStats answers with how long the phases of the tasks took. Query param: days=N, for the
// spans that began and the tasks that ended in the last N days (0 or omitted = all time).
func (b *Board) GetSpanStats(w http.ResponseWriter, r *http.Request) {
	if days, ok := analyticsDays(w, r, 0); ok {
		reply.JSON(w, http.StatusOK, b.Timings(r.Context(), days))
	}
}

// Health returns a lightweight operational health snapshot:
//   - number of live goroutines
//   - task counts grouped by status
//   - how many agents run, and which
//   - server uptime in seconds
//
// It covers the tasks of all open workspaces.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	tasksByStatus := make(map[store.TaskStatus]int)
	for _, open := range h.Workspaces.Opened() {
		for _, t := range open.Store.ListTasks(r.Context(), false) {
			tasksByStatus[t.Status]++
		}
	}

	running, _ := h.Runner.ListProcesses() // an error counts as none
	runningItems := make([]runningAgent, 0)
	for _, c := range running {
		runningItems = append(runningItems, runningAgent{TaskID: c.TaskID, Name: c.Name})
	}

	resp := healthResponse{
		Goroutines:    runtime.NumGoroutine(),
		TasksByStatus: tasksByStatus,
		RunningAgents: runningAgents{
			Count: len(running),
			Items: runningItems,
		},
		UptimeSeconds: time.Since(h.startTime).Seconds(),
	}
	reply.JSON(w, http.StatusOK, resp)
}
