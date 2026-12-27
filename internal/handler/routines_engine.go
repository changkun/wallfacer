// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/routine"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

// routineReconcileSettle coalesces bursts of store-change notifications.
// A short settle delay lets a write-and-immediate-read pattern (e.g.
// Register + UpdateRoutineNextRun) collapse into a single reconcile.
const routineReconcileSettle = 250 * time.Millisecond

// StartRoutineEngine initializes the scheduler engine and attaches it to
// the changes of tasks and settings. The engine is idempotent under repeated
// Register calls, so running on every store change is cheap.
func (b *Board) StartRoutineEngine(ctx context.Context) {
	b.routineMu.Lock()
	if b.routineEngine == nil {
		b.routineEngine = routine.NewEngine(ctx, schedule.Clock{}, func(ctx context.Context, id uuid.UUID) {
			// The engine fires in a goroutine of its own.
			defer b.stay()()
			b.background.Add("routine")
			defer b.background.Done("routine")
			b.fireDueRoutine(ctx, id)
		})
	}
	b.routineMu.Unlock()

	b.startWatcher(ctx, "routine-reconcile", watcher.Config{
		Wake:        b.boards.changed, // the rules of the organization can be against routines
		Init:        b.reconcileRoutines,
		Action:      b.reconcileRoutines,
		SettleDelay: routineReconcileSettle,
	})
}

// routineTimes says when a routine runs.
type routineTimes interface {
	routine.Schedule
	// due reports whether the time of a run has come that has not begun.
	due(now time.Time) bool
	// from returns the first run after now that is not before t.
	from(now, t time.Time) time.Time
}

// runsOnDays returns the first run of a routine on each day between two times, as far as it
// is after now. The days are those of the zone that from is in.
func runsOnDays(times routineTimes, now, from, to time.Time) []time.Time {
	var runs []time.Time
	for day := from; day.Before(to); {
		run := times.from(now, day)
		if run.IsZero() || !run.Before(to) {
			break
		}
		runs = append(runs, run)
		year, month, date := run.In(from.Location()).Date()
		day = time.Date(year, month, date+1, 0, 0, 0, 0, from.Location())
	}
	return runs
}

// sinceLastRun runs a routine every interval, counted from its last run, or
// from its creation when it has not run. One whose time has passed is started
// by reconcileRoutines; Next then counts from now, because the engine asks for
// the next time before the run that has just begun is recorded.
type sinceLastRun struct {
	last  time.Time
	every time.Duration
}

// Next implements [routine.Schedule].
func (s sinceLastRun) Next(now time.Time) time.Time {
	if next := s.last.Add(s.every); next.After(now) {
		return next
	}
	return now.Add(s.every)
}

func (s sinceLastRun) due(now time.Time) bool { return !s.last.Add(s.every).After(now) }

// from implements routineTimes.
func (s sinceLastRun) from(now, t time.Time) time.Time {
	next := s.Next(now)
	if missing := t.Sub(next); missing > 0 {
		next = next.Add((missing + s.every - 1) / s.every * s.every)
	}
	return next
}

// atTimeOfDay runs a routine at a time of day.
type atTimeOfDay struct {
	last  time.Time // the last run, or when the time was chosen
	daily schedule.Daily
}

// Next implements [routine.Schedule].
func (s atTimeOfDay) Next(now time.Time) time.Time { return s.daily.Next(now) }

// from implements routineTimes.
func (s atTimeOfDay) from(now, t time.Time) time.Time {
	if just := t.Add(-time.Nanosecond); just.After(now) {
		now = just
	}
	return s.daily.Next(now)
}

// due implements routineTimes. A run that was missed, because the computer slept or
// the server was off, is made up for as long as it is nearer than the next one.
// After that it would only do the same work twice in a short time.
func (s atTimeOfDay) due(now time.Time) bool {
	run := s.daily.Previous(now)
	return run.After(s.last) && now.Sub(run) < s.daily.Next(now).Sub(now)
}

// timesOf returns when a routine runs, and nil when it does not, or when the rules of the
// organization leave that to a person.
func (b *Board) timesOf(t store.Task) routineTimes {
	if !b.may(rules.Start) {
		return nil
	}
	return timesOf(t)
}

// timesOf returns when a routine runs, and nil when it does not.
func timesOf(t store.Task) routineTimes {
	if !t.RoutineEnabled {
		return nil
	}
	last := t.CreatedAt
	if t.RoutineLastFiredAt != nil {
		last = *t.RoutineLastFiredAt
	}
	if t.RoutineDaily != nil {
		if t.RoutineSetAt != nil && t.RoutineSetAt.After(last) {
			last = *t.RoutineSetAt
		}
		return atTimeOfDay{last: last.Round(0).UTC(), daily: *t.RoutineDaily}
	}
	if t.RoutineIntervalSeconds <= 0 {
		return nil
	}
	return sinceLastRun{last: last.Round(0).UTC(), every: time.Duration(t.RoutineIntervalSeconds) * time.Second}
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
func (b *Board) reconcileRoutines(ctx context.Context) {
	b.routineMu.Lock()
	eng := b.routineEngine
	b.routineMu.Unlock()
	if eng == nil {
		return
	}

	s := b.store

	tasks := s.ListTasks(ctx, false)

	seen := make(map[uuid.UUID]struct{})
	armed := make(map[uuid.UUID]routineTimes)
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
		times := b.timesOf(t)
		if times == nil {
			eng.Register(t.ID, routine.Disabled())
			continue
		}
		armed[t.ID] = times
		eng.Register(t.ID, times)
		// Times that were armed before are left to their timer: the run may
		// have begun without being recorded yet.
		if !reflect.DeepEqual(b.routineArmed[t.ID], times) && times.due(schedule.Clock{}.Now()) {
			eng.Trigger(t.ID)
		}
	}
	b.routineArmed = armed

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
func (b *Board) unregisterRoutine(id uuid.UUID) {
	b.routineMu.Lock()
	eng := b.routineEngine
	b.routineMu.Unlock()
	if eng == nil {
		return
	}
	eng.Unregister(id)
}

// fireDueRoutine is the engine's FireFunc. It runs a routine whose time has come. A
// timer that slept with the computer can come long after the time, when the run is
// not wanted any more.
func (b *Board) fireDueRoutine(ctx context.Context, id uuid.UUID) {
	if t, err := b.store.GetTask(ctx, id); err == nil && t.IsRoutine() {
		times := b.timesOf(*t)
		if daily, ok := times.(atTimeOfDay); times == nil || ok && !daily.due(schedule.Clock{}.Now()) {
			logger.Handler.Info("routine: not run, it was paused, has just run or its time is long over", "routine", id)
			return
		}
	}
	b.fireRoutine(ctx, id)
}

// fireRoutine runs a routine now. It runs in a dedicated goroutine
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
func (b *Board) fireRoutine(ctx context.Context, routineID uuid.UUID) {
	s := b.store
	routineTask, err := s.GetTask(ctx, routineID)
	if err != nil {
		logger.Handler.Warn("routine: fire task not found", "routine", routineID, "error", err)
		b.unregisterRoutine(routineID)
		return
	}
	if !routineTask.IsRoutine() {
		b.unregisterRoutine(routineID)
		return
	}
	if isRoutineStoppedStatus(routineTask.Status) || routineTask.Archived {
		b.unregisterRoutine(routineID)
		return
	}

	now := time.Now()
	// Record last-fired before attempting to spawn so that UI countdowns
	// reflect the attempt even if spawn fails.
	if err := s.UpdateRoutineLastFiredAt(ctx, routineID, &now); err != nil {
		logger.Handler.Warn("routine: record last-fired", "routine", routineID, "error", err)
	}

	var files []attachment.Source
	for _, file := range routineTask.Files {
		files = append(files, s.FilesOf(routineID).Source(file))
	}
	instance, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Title:              routineTask.Title,
		Prompt:             routineTask.Prompt,
		Files:              files,
		Criteria:           routineTask.Criteria,
		Kind:               routineTask.RoutineSpawnKind,
		FlowID:             b.flowsRegistry().ResolveRoutineFlow(routineTask),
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

	b.insertEventOrLog(ctx, s, instance.ID, store.EventTypeStateChange,
		store.NewStateChangeData("", store.TaskStatusInProgress, store.TriggerSystem, nil))
	b.insertEventOrLog(ctx, s, routineID, store.EventTypeSystem, map[string]any{
		"kind":     "routine:fired",
		"instance": instance.ID.String(),
	})

	b.runner.RunBackground(instance.ID)
	logger.Handler.Info("routine: fired", "routine", routineID, "instance", instance.ID)
}
