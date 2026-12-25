// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"encoding/json/v2"
	"math"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// containerSummary is a compact representation of a running container for the
// health endpoint.
type containerSummary struct {
	TaskID string `json:"task_id"`
	Name   string `json:"name"`
	State  string `json:"state"`
}

// runningContainerInfo bundles the count and list of running containers.
type runningContainerInfo struct {
	Count int                `json:"count"`
	Items []containerSummary `json:"items"`
}

// healthResponse is the JSON shape returned by GET /api/debug/health.
type healthResponse struct {
	Goroutines        int                      `json:"goroutines"`
	TasksByStatus     map[store.TaskStatus]int `json:"tasks_by_status"`
	RunningContainers runningContainerInfo     `json:"running_containers"`
	UptimeSeconds     float64                  `json:"uptime_seconds"`
}

// phaseStats holds aggregate latency statistics for a single execution phase.
type phaseStats struct {
	Count int   `json:"count"`
	SumMs int64 `json:"sum_ms"`
	MinMs int64 `json:"min_ms"`
	P50Ms int64 `json:"p50_ms"`
	P95Ms int64 `json:"p95_ms"`
	P99Ms int64 `json:"p99_ms"`
	MaxMs int64 `json:"max_ms"`
}

// spanStatsCache holds a single cached GetSpanStats response with a TTL.
type spanStatsCache struct {
	mu        sync.Mutex
	resp      *spanStatsResponse
	about     spanStatsKey
	expiresAt time.Time
}

// spanStatsKey is what a cached answer is about.
type spanStatsKey struct {
	store    *store.Store // of the workspace
	days     int
	signedIn bool
	caller   store.Principal
}

// DayCount holds the number of completed tasks for a single local calendar day.
type DayCount struct {
	Date  string `json:"date"` // "2006-01-02"
	Count int    `json:"count"`
}

// taskThroughput aggregates task completion metrics across all done/failed tasks.
type taskThroughput struct {
	TotalCompleted   int        `json:"total_completed"`
	TotalFailed      int        `json:"total_failed"`
	SuccessRatePct   float64    `json:"success_rate_pct"`
	AvgExecutionS    float64    `json:"avg_execution_s"`
	MedianExecutionS float64    `json:"median_execution_s"`
	P95ExecutionS    float64    `json:"p95_execution_s"`
	DailyCompletions []DayCount `json:"daily_completions"`
}

// spanStatsResponse is the JSON shape returned by GET /api/debug/spans.
type spanStatsResponse struct {
	Phases       map[string]phaseStats `json:"phases"`
	TasksScanned int                   `json:"tasks_scanned"`
	SpansTotal   int                   `json:"spans_total"`
	Throughput   taskThroughput        `json:"throughput"`
}

// percentileIndex returns the slice index for the given percentile (0–100)
// using the nearest-rank method, clamped to a valid range.
// With N=1, all percentiles resolve to index 0 (the only element).
// With N<=0 the result is 0: the upper clamp is applied before the lower
// clamp so an empty input never yields a negative index (n-1 == -1).
func percentileIndex(n, pct int) int {
	idx := int(math.Ceil(float64(pct)/100.0*float64(n))) - 1
	if idx >= n {
		idx = n - 1
	}
	if idx < 0 {
		idx = 0
	}
	return idx
}

// boardManifestResponse is the JSON envelope returned by the board manifest endpoints.
type boardManifestResponse struct {
	Manifest  *runner.BoardManifest `json:"manifest"`
	SizeBytes int                   `json:"size_bytes"`
	SizeWarn  bool                  `json:"size_warn"` // true when indented JSON exceeds 64 KB
}

var failTaskBoard = newFailure(http.StatusInternalServerError, "task_board_unreadable",
	"The board as an agent sees it could not be put together. The server log has the reason.")

// BoardManifest returns the board as a task that starts now would see it.
func (h *Handler) BoardManifest(w http.ResponseWriter, r *http.Request) {
	h.answerBoard(w, r, uuid.Nil, false)
}

// TaskBoardManifest returns the board as the task sees it, with its own entry
// marked and, when it is set to, with the worktrees of the others. What the
// caller may not see is left out.
func (h *Handler) TaskBoardManifest(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	h.answerBoard(w, r, id, task.MountWorktrees)
}

func (h *Handler) answerBoard(w http.ResponseWriter, r *http.Request, self uuid.UUID, worktrees bool) {
	manifest, err := h.runner.GenerateBoardManifest(r.Context(), self, worktrees)
	if err != nil {
		fail(w, r, failTaskBoard, err)
		return
	}
	if caller := principalFromRequest(r); caller != nil {
		seen := h.namedTasks(r)
		manifest.Tasks = slices.DeleteFunc(manifest.Tasks, func(t runner.BoardTask) bool { return !seen.has(t.ID) })
	}
	b, _ := json.Marshal(manifest, jsonopt.Write, jsonopt.Indent)
	const maxBytes = 64 * 1024
	httpjson.Write(w, http.StatusOK, boardManifestResponse{
		Manifest:  manifest,
		SizeBytes: len(b),
		SizeWarn:  len(b) > maxBytes,
	})
}

// GetSpanStats aggregates span timing data across the tasks that the caller may see (including archived)
// and returns per-phase latency statistics (count, sum, min, p50, p95, p99, max).
// Query param: days=N, for the spans that began and the tasks that ended in the
// last N days (0 or omitted = all time).
// Results are cached for 60 seconds so repeated dashboard refreshes are free.
func (h *Handler) GetSpanStats(w http.ResponseWriter, r *http.Request) {
	days, ok := analyticsDays(w, r, 0)
	if !ok {
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	caller := principalFromRequest(r)
	about := spanStatsKey{store: s, days: days, signedIn: caller != nil, caller: value(caller)}
	h.spanCache.mu.Lock()
	defer h.spanCache.mu.Unlock()
	if c := &h.spanCache; c.resp != nil && c.about == about && time.Now().Before(c.expiresAt) {
		httpjson.Write(w, http.StatusOK, c.resp)
		return
	}
	period := analytics.Last(days, time.Now())

	tasks := s.TasksForPrincipal(r.Context(), caller, true)
	tasks = slices.DeleteFunc(tasks, func(t store.Task) bool { return t.IsHarnessTest() })
	durations := make(map[string][]int64) // phase → []durationMs
	spansTotal := 0

	// Throughput tracking.
	var execDurations []float64
	dailyBuckets := make(map[string]int) // "2006-01-02" → count
	totalCompleted := 0
	totalFailed := 0

	for _, t := range tasks {
		events, err := s.GetEvents(r.Context(), t.ID)
		if err != nil {
			continue
		}
		spans, _ := store.ComputeSpans(events)
		for _, sr := range spans {
			if !period.Includes(sr.StartedAt) {
				continue
			}
			durations[sr.Phase] = append(durations[sr.Phase], sr.DurationMS)
			spansTotal++
		}

		switch t.Status {
		case store.TaskStatusDone:
			summary, _ := s.LoadSummary(t.ID)
			if summary == nil {
				summary = &store.TaskSummary{CompletedAt: t.UpdatedAt}
			}
			if !period.Includes(summary.CompletedAt) {
				continue
			}
			totalCompleted++
			dailyBuckets[period.Date(summary.CompletedAt)]++
			if execS := cmp.Or(max(0, summary.ExecutionDurationSeconds), summary.DurationSeconds); execS > 0 {
				execDurations = append(execDurations, execS)
			}
		case store.TaskStatusFailed:
			if period.Includes(failedAt(t, events)) {
				totalFailed++
			}
		}
	}

	// Compute percentiles for execution durations.
	slices.Sort(execDurations)
	var medianExecS, p95ExecS, avgExecS float64
	if n := len(execDurations); n > 0 {
		medianExecS = execDurations[percentileIndex(n, 50)]
		p95ExecS = execDurations[percentileIndex(n, 95)]
		var sum float64
		for _, d := range execDurations {
			sum += d
		}
		avgExecS = sum / float64(n)
	}

	// Compute success rate.
	var successRatePct float64
	if total := totalCompleted + totalFailed; total > 0 {
		successRatePct = float64(totalCompleted) / float64(total) * 100.0
	}

	dates := period.Dates()
	dailyCompletions := make([]DayCount, len(dates))
	for i, date := range dates {
		dailyCompletions[i] = DayCount{Date: date, Count: dailyBuckets[date]}
	}

	phases := make(map[string]phaseStats, len(durations))
	for phase, ds := range durations {
		slices.SortFunc(ds, cmp.Compare)
		n := len(ds)
		var sumMs int64
		for _, d := range ds {
			sumMs += d
		}
		phases[phase] = phaseStats{
			Count: n,
			SumMs: sumMs,
			MinMs: ds[0],
			P50Ms: ds[percentileIndex(n, 50)],
			P95Ms: ds[percentileIndex(n, 95)],
			P99Ms: ds[percentileIndex(n, 99)],
			MaxMs: ds[n-1],
		}
	}

	resp := &spanStatsResponse{
		Phases:       phases,
		TasksScanned: len(tasks),
		SpansTotal:   spansTotal,
		Throughput: taskThroughput{
			TotalCompleted:   totalCompleted,
			TotalFailed:      totalFailed,
			SuccessRatePct:   successRatePct,
			AvgExecutionS:    avgExecS,
			MedianExecutionS: medianExecS,
			P95ExecutionS:    p95ExecS,
			DailyCompletions: dailyCompletions,
		},
	}
	h.spanCache.resp, h.spanCache.about = resp, about
	h.spanCache.expiresAt = time.Now().Add(60 * time.Second)
	httpjson.Write(w, http.StatusOK, resp)
}

// failedAt returns when a failed task failed. A later change, such as putting
// it into the archive, does not move that.
func failedAt(t store.Task, events []store.TaskEvent) time.Time {
	for _, e := range slices.Backward(events) {
		var change struct {
			To store.TaskStatus `json:"to"`
		}
		if e.EventType == store.EventTypeStateChange && json.Unmarshal(e.Data, &change, jsonopt.Read) == nil && change.To == store.TaskStatusFailed {
			return e.CreatedAt
		}
	}
	return t.UpdatedAt
}

// Health returns a lightweight operational health snapshot:
//   - number of live goroutines
//   - task counts grouped by status
//   - running container count and IDs
//   - server uptime in seconds
//
// It covers the tasks that the caller may see. In cloud mode it counts all of
// them for a caller who is not signed in, such as a liveness check, and names none.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}

	// Task counts by status.
	tasks := s.TasksForPrincipal(r.Context(), principalFromRequest(r), false)
	tasksByStatus := make(map[store.TaskStatus]int)
	for _, t := range tasks {
		tasksByStatus[t.Status]++
	}

	named := h.namedTasks(r)
	running := h.runningProcesses(named)
	runningItems := make([]containerSummary, 0)
	for _, c := range running {
		if named.has(c.TaskID) {
			runningItems = append(runningItems, containerSummary{TaskID: c.TaskID, Name: c.Name, State: c.State})
		}
	}

	resp := healthResponse{
		Goroutines:    runtime.NumGoroutine(),
		TasksByStatus: tasksByStatus,
		RunningContainers: runningContainerInfo{
			Count: len(running),
			Items: runningItems,
		},
		UptimeSeconds: time.Since(h.startTime).Seconds(),
	}
	httpjson.Write(w, http.StatusOK, resp)
}
