// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/circuitbreaker"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// watcherBreaker stops one watcher after repeated failures and lets it try again
// after a while. The other watchers go on.
//
// It wraps the generic [circuitbreaker.BackoffBreaker] and adds domain-specific
// metadata (last failure reason and task ID) for health reporting.
type watcherBreaker struct {
	breaker    *circuitbreaker.BackoffBreaker
	mu         sync.Mutex
	lastReason string
	lastTaskID *uuid.UUID
}

// newWatcherBreaker creates a watcherBreaker with default backoff configuration.
func newWatcherBreaker() *watcherBreaker {
	return &watcherBreaker{
		breaker: circuitbreaker.NewBackoff(circuitbreaker.BackoffConfig{}),
	}
}

// isOpen reports whether the breaker is currently in the open (tripped) state.
func (wb *watcherBreaker) isOpen() bool {
	return wb.breaker.IsOpen()
}

// recordFailure records a failure with metadata for health reporting and
// delegates to the underlying backoff breaker. Returns the new failure count.
func (wb *watcherBreaker) recordFailure(taskID *uuid.UUID, reason string) int {
	wb.mu.Lock()
	wb.lastReason = reason
	if taskID != nil {
		cp := *taskID
		wb.lastTaskID = &cp
	} else {
		wb.lastTaskID = nil
	}
	wb.mu.Unlock()
	return wb.breaker.RecordFailure()
}

// recordSuccess resets the failure state and clears the last failure metadata.
func (wb *watcherBreaker) recordSuccess() {
	wb.breaker.RecordSuccess()
	wb.mu.Lock()
	wb.lastReason = ""
	wb.lastTaskID = nil
	wb.mu.Unlock()
}

// watcherHealthEntry is the per-watcher health state returned by GET /api/config.
//
//ts:export WatcherHealth
type watcherHealthEntry struct {
	Name       string     `json:"name"`
	Healthy    bool       `json:"healthy"`
	Failures   int        `json:"failures,omitzero"`
	RetryAt    *time.Time `json:"retry_at,omitempty"`
	LastReason string     `json:"last_reason,omitempty"`
}

// healthEntry builds a watcherHealthEntry snapshot for inclusion in the
// GET /api/config response, reporting current breaker state and last failure.
func (wb *watcherBreaker) healthEntry(name string) watcherHealthEntry {
	open := wb.breaker.IsOpen()
	entry := watcherHealthEntry{
		Name:     name,
		Healthy:  !open,
		Failures: wb.breaker.Failures(),
	}
	if open {
		if retryAt, ok := wb.breaker.RetryAt(); ok {
			entry.RetryAt = &retryAt
		}
		wb.mu.Lock()
		entry.LastReason = wb.lastReason
		wb.mu.Unlock()
	}
	return entry
}

// forCurrentStore calls fn only for the currently viewed workspace group's
// store. This scopes automation actions (auto-promote, auto-retry, auto-test,
// auto-submit, auto-sync) to the viewed group: tasks already
// running in other groups finish as normal, but no new automation fires on
// their backlogs.
func (h *Handler) forCurrentStore(fn func(s *store.Store, ws []string)) {
	fn(h.currentStore(), h.currentWorkspaces())
}

// incAutoimplementAction increments the autoimplement action counter for the given
// watcher and outcome. It is a no-op when no registry is configured.
func (h *Handler) incAutoimplementAction(watcher, outcome string) {
	if h.reg == nil {
		return
	}
	h.reg.Counter("wallfacer_autoimplement_actions_total", "").Inc(map[string]string{
		"watcher": watcher,
		"outcome": outcome,
	})
}

// incAutoimplementPhase2Miss increments the phase-2 miss counter for the named watcher.
func (h *Handler) incAutoimplementPhase2Miss(watcher string) {
	if h.reg == nil {
		return
	}
	h.reg.Counter("wallfacer_autoimplement_phase2_miss_total", "").Inc(map[string]string{
		"watcher": watcher,
	})
}

// pauseWatcher stops a watcher for a while after a task of s failed under it,
// and says so in the history of the task. The other watchers go on, and the
// switch of the person stays as it is.
func (h *Handler) pauseWatcher(name string, s *store.Store, taskID uuid.UUID, reason string) {
	failures := h.breakers[name].recordFailure(&taskID, reason)
	h.insertEventOrLog(h.runner.ShutdownCtx(), s, taskID, store.EventTypeSystem, map[string]string{
		"result": "Automation pauses because of this problem and tries again later.",
	})
	logger.Handler.Warn("a watcher pauses", "watcher", name, "task", taskID, "reason", reason, "failures", failures)
}
