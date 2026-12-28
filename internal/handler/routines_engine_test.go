// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/routine"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// installRoutineEngine replaces h.routineEngine with a version that
// uses the supplied clock and a fire callback of the caller's choosing.
// Returns the engine so tests can Register directly for convenience.
func installRoutineEngine(t *testing.T, h *Board, clock routine.Clock, fire routine.FireFunc) *routine.Engine {
	eng := routine.NewEngine(t.Context(), clock, func(ctx context.Context, id uuid.UUID) {
		if ctx.Err() == nil { // else the test has ended before the timer
			fire(ctx, id)
		}
	})
	h.routineMu.Lock()
	h.routineEngine = eng
	h.routineMu.Unlock()
	return eng
}

func TestReconcileRoutines_RegistersNewRoutines(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:                 "daily",
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 60,
		RoutineEnabled:         true,
	})
	if err != nil {
		t.Fatalf("create routine: %v", err)
	}

	h.reconcileRoutines(ctx)

	next, ok := h.routineEngine.NextRuns()[routineTask.ID]
	if !ok {
		t.Fatalf("expected routine registered in engine")
	}
	if next.IsZero() {
		t.Fatalf("expected non-zero NextRun for enabled routine")
	}

	// Reconcile must persist RoutineNextRun so the UI can render it.
	got, _ := s.GetTask(ctx, routineTask.ID)
	if got.RoutineNextRun == nil {
		t.Fatalf("expected RoutineNextRun persisted after reconcile")
	}
}

func TestReconcileRoutines_UnregistersDeletedRoutines(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	h.reconcileRoutines(ctx)
	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; !ok {
		t.Fatalf("pre-condition: routine should be registered")
	}

	if err := s.DeleteTask(ctx, routineTask.ID, "test"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	h.reconcileRoutines(ctx)

	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; ok {
		t.Fatalf("expected routine unregistered after delete")
	}
}

func TestReconcileRoutines_DisabledHasZeroNextRun(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "paused", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: false,
	})
	h.reconcileRoutines(ctx)

	next := h.routineEngine.NextRuns()[routineTask.ID]
	if !next.IsZero() {
		t.Fatalf("disabled routine should have zero next run, got %v", next)
	}
	got, _ := s.GetTask(ctx, routineTask.ID)
	if got.RoutineNextRun != nil {
		t.Fatalf("disabled routine RoutineNextRun should be cleared, got %v", got.RoutineNextRun)
	}
}

func TestFireRoutine_CreatesAndRunsInstanceTask(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "scan PRs", Budget: store.Budget{Minutes: 30}, Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})

	h.fireRoutine(ctx, routineTask.ID)

	tasks := s.ListTasks(ctx, false)
	var instance *store.Task
	for i := range tasks {
		t := &tasks[i]
		if t.Kind == store.TaskKindTask {
			for _, tag := range t.Tags {
				if tag == "spawned-by:"+routineTask.ID.String() {
					instance = t
				}
			}
		}
	}
	if instance == nil {
		t.Fatalf("expected instance task tagged spawned-by:<routine-id>")
	}
	if instance.Prompt != "scan PRs" {
		t.Fatalf("instance prompt = %q, want %q", instance.Prompt, "scan PRs")
	}
	if instance.Status != store.TaskStatusInProgress {
		t.Fatalf("instance status = %q, want in_progress", instance.Status)
	}
	if instance.Budget.Minutes != 30 {
		t.Fatalf("instance budget = %+v, want 30 minutes (inherited)", instance.Budget)
	}
	events, err := s.GetEvents(ctx, instance.ID)
	if err != nil {
		t.Fatalf("get instance events: %v", err)
	}
	var stateChange map[string]string
	for _, e := range events {
		if e.EventType != store.EventTypeStateChange {
			continue
		}
		if err := json.Unmarshal(e.Data, &stateChange, jsonopt.Read); err != nil {
			t.Fatalf("unmarshal state_change: %v", err)
		}
		break
	}
	if stateChange == nil {
		t.Fatalf("expected state_change event for routine instance, got %+v", events)
	}
	if stateChange["to"] != string(store.TaskStatusInProgress) {
		t.Fatalf("state_change to = %q, want %q", stateChange["to"], store.TaskStatusInProgress)
	}
	if stateChange["trigger"] != string(store.TriggerSystem) {
		t.Fatalf("state_change trigger = %q, want %q", stateChange["trigger"], store.TriggerSystem)
	}

	// RunBackground was invoked on the mock runner for this instance.
	calls := mock.RunCalls()
	if len(calls) != 1 || calls[0] != instance.ID {
		t.Fatalf("expected 1 RunBackground call for instance, got %+v", calls)
	}

	// Routine card records the fire timestamp.
	routineReloaded, _ := s.GetTask(ctx, routineTask.ID)
	if routineReloaded.RoutineLastFiredAt == nil {
		t.Fatalf("expected RoutineLastFiredAt set after fire")
	}
}

// TestFireRoutine_SpawnsOrdinaryInstance verifies that firing a routine
// spawns a normal instance task (Kind=task), promotes it to in_progress,
// and hands it to the runner. This is the routines regression guard for
// the idea-agent removal: routines fire against ordinary flows with no
// idea-agent special-casing.
func TestFireRoutine_SpawnsOrdinaryInstance(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	reports, err := s.Projects().Create("Reports", "")
	if err != nil {
		t.Fatal(err)
	}
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Project:                reports.ID,
		Prompt:                 "Scan the workspace and propose improvements",
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 3600,
		RoutineEnabled:         true,
	})

	h.fireRoutine(ctx, routineTask.ID)

	tasks := s.ListTasks(ctx, false)
	var instance *store.Task
	for i := range tasks {
		if !tasks[i].IsRoutine() {
			instance = &tasks[i]
		}
	}
	if instance == nil {
		t.Fatalf("expected a spawned instance task")
	}
	if instance.Kind != store.TaskKindTask {
		t.Fatalf("instance Kind = %q, want ordinary task", instance.Kind)
	}
	if instance.Project != reports.ID {
		t.Errorf("the task of the routine is in the project %q", instance.Project)
	}
	if instance.Status != store.TaskStatusInProgress {
		t.Fatalf("instance status = %q, want in_progress", instance.Status)
	}

	// RunBackground was invoked with the spawned instance.
	calls := mock.RunCalls()
	if len(calls) != 1 || calls[0] != instance.ID {
		t.Fatalf("expected 1 RunBackground call for the instance, got %+v", calls)
	}
}

func TestFireRoutine_UnknownRoutineIsNoop(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	before := s.ListTasks(context.Background(), false)
	h.fireRoutine(context.Background(), uuid.New())
	after := s.ListTasks(context.Background(), false)

	if len(before) != len(after) {
		t.Fatalf("task count changed after firing unknown routine")
	}
	if calls := mock.RunCalls(); len(calls) != 0 {
		t.Fatalf("expected no RunBackground calls, got %d", len(calls))
	}
}

// TestReconcileRoutines_UnregistersCancelledRoutines guards the bug where
// a user cancels a routine card but the engine keeps firing it because the
// reconcile loop only checked Kind, not Status.
func TestReconcileRoutines_UnregistersCancelledRoutines(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	h.reconcileRoutines(ctx)
	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; !ok {
		t.Fatalf("pre-condition: routine should be registered")
	}

	if err := s.CancelTask(ctx, routineTask.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	h.reconcileRoutines(ctx)

	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; ok {
		t.Fatalf("expected cancelled routine unregistered from engine")
	}
}

// TestFireRoutine_StoppedRoutineSelfUnregisters is the regression guard
// for the recurring "cancelled routine keeps firing" class of bug. It
// exercises the path where a routine's status transitions to cancelled
// via any route that does NOT call unregisterRoutine (runner recovery
// paths, autoimplement bulk transitions, a future handler that forgets, or
// the 250 ms reconcile settle window). A timer that later fires must
// both refuse to spawn AND drop the engine entry so no further timers
// are armed. Otherwise the entry keeps re-arming forever and the UI
// keeps showing a next-run countdown on a dead routine.
//
// Prior fixes — db9f851c, 09e1733e, db1316ff, dbd7ce40 — patched
// individual handlers to call unregisterRoutine explicitly. This test
// pins the invariant at the engine level so no future handler needs to
// remember.
func TestFireRoutine_StoppedRoutineSelfUnregisters(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "daily", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	if err != nil {
		t.Fatalf("create routine: %v", err)
	}
	h.reconcileRoutines(ctx)
	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; !ok {
		t.Fatalf("pre-condition: routine must be registered")
	}

	// Flip status to cancelled WITHOUT going through any handler. This
	// simulates every code path that doesn't know about the engine
	// (runner recovery, autoimplement, future handlers) and the race window
	// before reconcile notices.
	if err := s.ForceUpdateTaskStatus(ctx, routineTask.ID, store.TaskStatusCancelled); err != nil {
		t.Fatalf("force cancel: %v", err)
	}

	// Simulate the engine's timer firing. Under the old design this is
	// exactly the leak: the guard at the top of fireRoutine prevents
	// the spawn, but the engine entry keeps re-arming because fireRoutine
	// does not signal the engine to drop it.
	h.fireRoutine(ctx, routineTask.ID)

	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; ok {
		t.Fatalf("stopped routine must self-unregister on fire; engine still has entry")
	}

	// Sanity: no instance was spawned and RunBackground was not called.
	tasks := s.ListTasks(ctx, false)
	for _, tk := range tasks {
		for _, tag := range tk.Tags {
			if tag == "spawned-by:"+routineTask.ID.String() {
				t.Fatalf("cancelled routine spawned instance task %s", tk.ID)
			}
		}
	}
	if calls := mock.RunCalls(); len(calls) != 0 {
		t.Fatalf("expected no RunBackground calls, got %d", len(calls))
	}
}

// TestFireRoutine_CancelledRoutineDoesNotSpawn guards against a race where
// an engine timer dispatches fireRoutine onto a goroutine while the user
// concurrently cancels the routine card. The fire must bail out without
// creating an instance task.
func TestFireRoutine_CancelledRoutineDoesNotSpawn(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	if err := s.CancelTask(ctx, routineTask.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	before := s.ListTasks(ctx, false)
	h.fireRoutine(ctx, routineTask.ID)
	after := s.ListTasks(ctx, false)

	if len(after) != len(before) {
		t.Fatalf("cancelled routine spawned instance task: before=%d after=%d", len(before), len(after))
	}
	if calls := mock.RunCalls(); len(calls) != 0 {
		t.Fatalf("expected no RunBackground calls for cancelled routine, got %d", len(calls))
	}
}

// TestFireRoutine_ArchivedRoutineDoesNotSpawn guards the race where the
// engine timer dispatches fire on a goroutine and the user archives the
// routine card before the dispatched goroutine runs. Archive flips the card
// out of ListTasks(false) so reconcile eventually unregisters it, but a
// pre-archive in-flight fire could still slip through without this guard.
func TestFireRoutine_ArchivedRoutineDoesNotSpawn(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	// Archive directly — a routine card can be archived after being
	// cancelled, or (in-flight) via SetTaskArchived from another code path.
	if err := s.SetTaskArchived(ctx, routineTask.ID, true); err != nil {
		t.Fatalf("archive: %v", err)
	}

	beforeAll := s.ListTasks(ctx, true)
	h.fireRoutine(ctx, routineTask.ID)
	afterAll := s.ListTasks(ctx, true)

	if len(afterAll) != len(beforeAll) {
		t.Fatalf("archived routine spawned instance task: before=%d after=%d", len(beforeAll), len(afterAll))
	}
	if calls := mock.RunCalls(); len(calls) != 0 {
		t.Fatalf("expected no RunBackground calls for archived routine, got %d", len(calls))
	}
}

// walkRoutineToDone drives a task through the state machine to reach
// TaskStatusDone (backlog → in_progress → waiting → committing → done).
// The task board state machine rejects direct backlog→done transitions,
// so tests that need a Done routine must take the long path.
func walkRoutineToDone(ctx context.Context, s *store.Store, id uuid.UUID) error {
	for _, next := range []store.TaskStatus{
		store.TaskStatusInProgress,
		store.TaskStatusWaiting,
		store.TaskStatusCommitting,
		store.TaskStatusDone,
	} {
		if err := s.UpdateTaskStatus(ctx, id, next); err != nil {
			return err
		}
	}
	return nil
}

// TestReconcileRoutines_UnregistersDoneRoutines pins that a routine card
// sitting in the Done column stops firing. Moving it back to Backlog is
// the only way to resume — this test only covers the stop direction.
func TestReconcileRoutines_UnregistersDoneRoutines(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	h.reconcileRoutines(ctx)
	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; !ok {
		t.Fatalf("pre-condition: routine should be registered")
	}

	if err := walkRoutineToDone(ctx, s, routineTask.ID); err != nil {
		t.Fatalf("walk routine to done: %v", err)
	}
	h.reconcileRoutines(ctx)

	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; ok {
		t.Fatalf("done routine must be unregistered from engine")
	}
}

// TestReconcileRoutines_BacklogReregistersFailedRoutine pins the reverse
// direction: moving a stopped routine back to Backlog re-enters it into
// the engine so it starts firing again. We use Failed → Backlog because
// the state machine does not permit a direct Done → Backlog transition
// (Done → Cancelled → Backlog is the closest valid sequence); Failed →
// Backlog exercises the same scheduleForTask / reconcile branches.
func TestReconcileRoutines_BacklogReregistersFailedRoutine(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	h.reconcileRoutines(ctx)
	for _, next := range []store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusFailed} {
		if err := s.UpdateTaskStatus(ctx, routineTask.ID, next); err != nil {
			t.Fatalf("transition to %s: %v", next, err)
		}
	}
	h.reconcileRoutines(ctx)
	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; ok {
		t.Fatalf("pre-condition: failed routine must be unregistered")
	}

	if err := s.UpdateTaskStatus(ctx, routineTask.ID, store.TaskStatusBacklog); err != nil {
		t.Fatalf("move back to backlog: %v", err)
	}
	h.reconcileRoutines(ctx)

	if _, ok := h.routineEngine.NextRuns()[routineTask.ID]; !ok {
		t.Fatalf("backlog routine must be re-registered in engine")
	}
}

// TestFireRoutine_DoneRoutineDoesNotSpawn guards the in-flight race: an
// engine timer dispatched fireRoutine onto a goroutine but the user moved
// the card to Done before the dispatched goroutine ran. The fire must
// bail out without spawning an instance task.
func TestFireRoutine_DoneRoutineDoesNotSpawn(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, nil, h.fireRoutine)

	ctx := context.Background()
	routineTask, _ := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 60, RoutineEnabled: true,
	})
	if err := walkRoutineToDone(ctx, s, routineTask.ID); err != nil {
		t.Fatalf("walk routine to done: %v", err)
	}

	before := s.ListTasks(ctx, false)
	h.fireRoutine(ctx, routineTask.ID)
	after := s.ListTasks(ctx, false)

	if len(after) != len(before) {
		t.Fatalf("done routine spawned instance task: before=%d after=%d", len(before), len(after))
	}
	if calls := mock.RunCalls(); len(calls) != 0 {
		t.Fatalf("expected no RunBackground calls for done routine, got %d", len(calls))
	}
}

// The engine runs a routine that is due as soon as it knows it.
func TestDueRoutineRunsWhenTheEngineLearnsOfIt(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)
	installRoutineEngine(t, h, schedule.Clock{}, h.fireDueRoutine)
	ctx := t.Context()
	now := time.Now().UTC()
	dailyAt := func(at time.Time) *schedule.Daily {
		return &schedule.Daily{At: at.Format("15:04"), Zone: "UTC"}
	}
	create := func(prompt string, daily *schedule.Daily, seconds int) uuid.UUID {
		t.Helper()
		routine, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
			Prompt: prompt, Kind: store.TaskKindRoutine,
			RoutineDaily: daily, RoutineIntervalSeconds: seconds, RoutineEnabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		yesterday := now.Add(-23 * time.Hour)
		if err := s.UpdateRoutineLastFiredAt(ctx, routine.ID, &yesterday); err != nil {
			t.Fatal(err)
		}
		return routine.ID
	}
	missed := create("missed an hour ago", dailyAt(now.Add(-time.Hour)), 0)
	overdue := create("every hour", nil, 3600)
	create("missed long ago", dailyAt(now.Add(5*time.Hour)), 0)

	h.reconcileRoutines(ctx)
	waittest.For(t, testwait.Limit, func() bool { return len(mock.RunCalls()) == 2 })
	h.reconcileRoutines(ctx) // knows of the runs now, and begins none again

	runs := map[string]int{}
	for _, task := range s.ListTasks(ctx, false) {
		if !task.IsRoutine() {
			runs[task.Tags[0]]++
		}
	}
	want := map[string]int{"spawned-by:" + missed.String(): 1, "spawned-by:" + overdue.String(): 1}
	if !maps.Equal(runs, want) {
		t.Errorf("the runs are %v, want %v", runs, want)
	}
}

// A rule of the organization can leave routines to a person. They have no next run then, and
// one that is due runs once the rule is gone.
func TestRoutines_NoneRunsWhileNothingStartsWithoutAPerson(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	folder := t.TempDir()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.WaitCompaction)
	h := newHandler(t, s, mock, t.TempDir(), []string{folder}, nil)
	t.Cleanup(h.background.Wait)
	testrepo.Init(t, folder)
	testrepo.AtHost(t, folder, "git@github.com:acme/tally.git", false)
	book, err := rules.Open(t.TempDir(), func() []string { return []string{"computer"} })
	if err != nil {
		t.Fatal(err)
	}
	alone := func(a rules.Alone) {
		t.Helper()
		if _, err := book.Take("computer", rules.Given{Rules: rules.Rules{Repositories: []string{"github.com/acme/*"}, Alone: a}}); err != nil {
			t.Fatal(err)
		}
	}
	h.SetRules(book)
	installRoutineEngine(t, h, schedule.Clock{}, h.fireDueRoutine)
	ctx := t.Context()
	routine, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "each hour", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600, RoutineEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	h.reconcileRoutines(ctx)
	next := func() *time.Time {
		t.Helper()
		task, err := s.GetTask(ctx, routine.ID)
		if err != nil {
			t.Fatal(err)
		}
		return task.RoutineNextRun
	}
	if next() == nil {
		t.Fatal("without a rule the routine has no next run")
	}
	alone(rules.AloneNothing)
	h.reconcileRoutines(ctx)
	if at := next(); at != nil {
		t.Errorf("the routine runs next at %v", at)
	}
	yesterday := time.Now().Add(-23 * time.Hour)
	if err := s.UpdateRoutineLastFiredAt(ctx, routine.ID, &yesterday); err != nil {
		t.Fatal(err)
	}
	h.fireDueRoutine(ctx, routine.ID) // a timer that was set before the rule
	if n := len(mock.RunCalls()); n != 0 {
		t.Errorf("%d runs have begun", n)
	}
	alone("")
	h.reconcileRoutines(ctx)
	waittest.For(t, testwait.Limit, func() bool { return len(mock.RunCalls()) == 1 })
}

// A timer that slept with the computer comes late. The routine does not run when
// its next time is nearer by then.
func TestLateTimerDoesNotRunTheRoutine(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		late time.Duration
		runs int
	}{"an hour late": {time.Hour, 1}, "thirteen hours late": {13 * time.Hour, 0}} {
		t.Run(name, func(t *testing.T) {
			mock := &runnertest.MockRunner{}
			h, s := newTestHandlerWithMockRunner(t, mock)
			ctx := t.Context()
			at := time.Now().UTC().Add(-c.late)
			routine, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
				Prompt: "report", Kind: store.TaskKindRoutine, RoutineEnabled: true,
				RoutineDaily: &schedule.Daily{At: at.Format("15:04"), Zone: "UTC"},
			})
			if err != nil {
				t.Fatal(err)
			}
			before := at.Add(-time.Hour)
			if err := s.UpdateRoutineLastFiredAt(ctx, routine.ID, &before); err != nil {
				t.Fatal(err)
			}
			h.fireDueRoutine(ctx, routine.ID)
			if got := len(mock.RunCalls()); got != c.runs {
				t.Errorf("%d runs, want %d", got, c.runs)
			}
		})
	}
}

// TestRoutineNextRunEqual covers the nullable-pointer comparison, the 500ms
// jitter tolerance, and the saturating case: time.Time.Sub clamps a gap wider
// than the int64 nanosecond range to the minimum Duration, and Duration.Abs
// maps that to the maximum Duration, so a stored zero timestamp reads as
// different from a live next-run time rather than as equal.
func TestRoutineNextRunEqual(t *testing.T) {
	t.Parallel()
	now := time.Now()
	near := now.Add(100 * time.Millisecond)
	far := now.Add(2 * time.Second)
	var zero time.Time

	cases := []struct {
		name string
		a, b *time.Time
		want bool
	}{
		{"both nil", nil, nil, true},
		{"a nil", nil, &now, false},
		{"b nil", &now, nil, false},
		{"identical", &now, &now, true},
		{"within tolerance", &now, &near, true},
		{"outside tolerance", &now, &far, false},
		{"zero against now", &zero, &now, false},
		{"now against zero", &now, &zero, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := routineNextRunEqual(tc.a, tc.b); got != tc.want {
				t.Errorf("routineNextRunEqual = %v, want %v", got, tc.want)
			}
		})
	}
}
