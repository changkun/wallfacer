// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/routine"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// routineReconcileSettle coalesces bursts of store-change notifications.
// A short settle delay lets a write-and-immediate-read pattern (e.g.
// Register + UpdateRoutineNextRun) collapse into a single reconcile.
const routineReconcileSettle = 250 * time.Millisecond

// StartRoutineEngine initializes the scheduler engine and attaches it to
// the store's change stream. The engine is idempotent under repeated
// Register calls, so running on every store change is cheap.
func (h *Handler) StartRoutineEngine(ctx context.Context) {
	h.routineMu.Lock()
	if h.routineEngine == nil {
		h.routineEngine = routine.NewEngine(ctx, nil, func(ctx context.Context, id uuid.UUID) {
			// The engine fires in a goroutine of its own.
			if h.background.Add("routine") {
				defer h.background.Done("routine")
				h.fireRoutine(ctx, id)
			}
		})
	}
	h.routineMu.Unlock()

	h.startWatcher(ctx, "routine-reconcile", watcher.Config{
		// A resubscribing wake source follows the active workspace group
		// across switches. Using h.store here would pin the watcher to
		// the initial store forever — archives/deletes in later groups
		// would never wake the reconciler and the engine would keep
		// firing stale routine entries.
		Wake:        h.newResubscribingWakeSource(),
		Init:        h.reconcileRoutines,
		Action:      h.reconcileRoutines,
		SettleDelay: routineReconcileSettle,
	})
}

// sinceLastRun runs a routine every interval, counted from its last run, or
// from its creation when it has not run. One whose time has passed is started
// by reconcileRoutines; Next then counts from now, because the engine asks for
// the next time before the run that has just begun is recorded.
type sinceLastRun struct {
	last  time.Time
	every time.Duration
}

func (s sinceLastRun) due() time.Time { return s.last.Add(s.every) }

// Next implements [routine.Schedule].
func (s sinceLastRun) Next(now time.Time) time.Time {
	if due := s.due(); due.After(now) {
		return due
	}
	return now.Add(s.every)
}

// scheduleOf returns when a routine runs, and false when it does not.
func scheduleOf(t store.Task) (sinceLastRun, bool) {
	if !t.RoutineEnabled || t.RoutineIntervalSeconds <= 0 {
		return sinceLastRun{}, false
	}
	last := t.CreatedAt
	if t.RoutineLastFiredAt != nil {
		last = *t.RoutineLastFiredAt
	}
	return sinceLastRun{last: last.Round(0).UTC(), every: time.Duration(t.RoutineIntervalSeconds) * time.Second}, true
}

// isRoutineStoppedStatus reports whether a routine card's status should
// halt the engine. A routine "landing" in Done or Failed behaves like a
// cancelled schedule: no further fires until the user moves the card
// back to the Backlog column, at which point reconcile re-registers it.
// Archived is handled by the ListTasks(false) filter in reconcile and by
// the fireRoutine guard, so it is not included here.
func isRoutineStoppedStatus(s store.TaskStatus) bool {
	switch s {
	case store.TaskStatusCancelled, store.TaskStatusDone, store.TaskStatusFailed:
		return true
	}
	return false
}

// reconcileRoutines aligns the engine's registry with the current set of
// routine cards. New routines are registered, deleted routines are
// unregistered, and schedule changes propagate via the engine's
// idempotent Register. After reconciliation we write each routine's
// next-run time back to the store so the UI can render a countdown.
// The write is a no-op when the timestamp hasn't drifted meaningfully,
// so the watcher's feedback loop doesn't pulse.
func (h *Handler) reconcileRoutines(ctx context.Context) {
	h.routineMu.Lock()
	eng := h.routineEngine
	h.routineMu.Unlock()
	if eng == nil {
		return
	}

	s, ok := h.currentStore()
	if !ok {
		return
	}

	tasks, err := s.ListTasks(ctx, false)
	if err != nil {
		logger.Handler.Warn("routine: reconcile list tasks", "error", err)
		return
	}

	seen := make(map[uuid.UUID]struct{})
	armed := make(map[uuid.UUID]sinceLastRun)
	for _, t := range tasks {
		if !t.IsRoutine() {
			continue
		}
		// Stopped routine cards (cancelled, done, failed) must not fire.
		// Skip them so the unregister pass below drops the engine entry
		// — otherwise a previously-armed timer would keep spawning
		// instances even though the user moved the card out of the
		// active lanes. Moving the card back to Backlog flips the status
		// back to backlog, which will re-enter this registration path on
		// the next reconcile tick.
		if isRoutineStoppedStatus(t.Status) {
			continue
		}
		seen[t.ID] = struct{}{}
		schedule, on := scheduleOf(t)
		if !on {
			eng.Register(t.ID, routine.Disabled())
			continue
		}
		armed[t.ID] = schedule
		eng.Register(t.ID, schedule)
		// A schedule that was armed before is left to its timer: its run may
		// have begun without being recorded yet.
		if h.routineArmed[t.ID] != schedule && !schedule.due().After(time.Now()) {
			eng.Trigger(t.ID)
		}
	}
	h.routineArmed = armed

	nextRuns := eng.NextRuns()
	// Drop engine entries whose underlying routine card no longer exists.
	for id := range nextRuns {
		if _, live := seen[id]; !live {
			eng.Unregister(id)
		}
	}

	// Persist the engine's next-run times back to the store so UI
	// subscribers see a fresh countdown. Skip writes when the drift is
	// below ~500ms to avoid hammering the watcher after every reconcile.
	for _, t := range tasks {
		if !t.IsRoutine() {
			continue
		}
		next := nextRuns[t.ID]
		var desired *time.Time
		if !next.IsZero() {
			tsCopy := next
			desired = &tsCopy
		}
		if routineNextRunEqual(t.RoutineNextRun, desired) {
			continue
		}
		if err := s.UpdateRoutineNextRun(ctx, t.ID, desired); err != nil {
			logger.Handler.Warn("routine: persist next-run", "routine", t.ID, "error", err)
		}
	}
}

// routineNextRunEqual compares two nullable time pointers with a small
// tolerance (500ms) so that clock jitter between engine and store does
// not keep nudging UpdateRoutineNextRun and triggering the watcher.
func routineNextRunEqual(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Sub(*b).Abs() < 500*time.Millisecond
}

// unregisterRoutine drops any engine timer for the given task id. Safe
// to call with a non-routine id (the engine silently ignores unknown
// entries) and safe to call before StartRoutineEngine has run (the
// engine pointer is nil). Called from fireRoutine to self-clean when a
// timer fires against a card the engine shouldn't track anymore.
func (h *Handler) unregisterRoutine(id uuid.UUID) {
	h.routineMu.Lock()
	eng := h.routineEngine
	h.routineMu.Unlock()
	if eng == nil {
		return
	}
	eng.Unregister(id)
}

// fireRoutine is the engine's FireFunc. It runs in a dedicated goroutine
// with no locks held. It builds the instance task via
// CreateTaskWithOptions, promotes it to in_progress, emits the
// state-change event, then hands off to the runner.
//
// Every early-return path that detects a card the engine should not keep
// tracking (card missing, no longer a routine, in a stopped lane, or
// archived) MUST call unregisterRoutine before returning. That single
// chokepoint replaces the historical web of per-handler unregister calls.
// If any code path transitions a routine to a terminal status without
// notifying the engine (runner recovery, autoimplement bulk transitions, a
// future handler that forgets, or the 250 ms reconcile settle window),
// the next timer tick self-cleans here. Bugs of the shape "cancelled
// routine keeps firing" are prevented systemically, not per call site.
func (h *Handler) fireRoutine(ctx context.Context, routineID uuid.UUID) {
	s, ok := h.currentStore()
	if !ok {
		logger.Handler.Warn("routine: fire without active store", "routine", routineID)
		h.unregisterRoutine(routineID)
		return
	}
	routineTask, err := s.GetTask(ctx, routineID)
	if err != nil {
		logger.Handler.Warn("routine: fire task not found", "routine", routineID, "error", err)
		h.unregisterRoutine(routineID)
		return
	}
	if !routineTask.IsRoutine() {
		h.unregisterRoutine(routineID)
		return
	}
	if isRoutineStoppedStatus(routineTask.Status) || routineTask.Archived {
		h.unregisterRoutine(routineID)
		return
	}

	now := time.Now()
	// Record last-fired before attempting to spawn so that UI countdowns
	// reflect the attempt even if spawn fails.
	if err := s.UpdateRoutineLastFiredAt(ctx, routineID, &now); err != nil {
		logger.Handler.Warn("routine: record last-fired", "routine", routineID, "error", err)
	}

	prompt := routineTask.Prompt
	instance, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Title:              routineTask.Title,
		Prompt:             prompt,
		Criteria:           routineTask.Criteria,
		Kind:               routineTask.RoutineSpawnKind,
		FlowID:             h.flowsRegistry().ResolveRoutineFlow(routineTask),
		Tags:               append(slices.Clone(routineTask.Tags), "spawned-by:"+routineID.String()),
		Timeout:            routineTask.Timeout,
		ModelOverride:      value(routineTask.ModelOverride),
		Sandbox:            routineTask.Sandbox,
		SandboxByActivity:  routineTask.SandboxByActivity,
		MaxCostUSD:         routineTask.MaxCostUSD,
		MaxInputTokens:     routineTask.MaxInputTokens,
		CustomPassPatterns: routineTask.CustomPassPatterns,
		CustomFailPatterns: routineTask.CustomFailPatterns,
		CreatedBy:          routineTask.CreatedBy,
		OrgID:              routineTask.OrgID,
	})
	if err != nil {
		logger.Handler.Warn("routine: create instance", "routine", routineID, "error", err)
		return
	}

	// Routine instances skip the backlog queue — the user's intent was
	// "run now".
	if err := s.UpdateTaskStatus(ctx, instance.ID, store.TaskStatusInProgress); err != nil {
		logger.Handler.Warn("routine: promote instance", "routine", routineID, "instance", instance.ID, "error", err)
		return
	}

	h.insertEventOrLog(ctx, instance.ID, store.EventTypeStateChange,
		store.NewStateChangeData("", store.TaskStatusInProgress, store.TriggerSystem, nil))
	h.insertEventOrLog(ctx, routineID, store.EventTypeSystem, map[string]any{
		"kind":     "routine:fired",
		"instance": instance.ID.String(),
	})

	h.runner.RunBackground(instance.ID, prompt, "", false)
	logger.Handler.Info("routine: fired", "routine", routineID, "instance", instance.ID)
}
