// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failRoutineNotFound = newFailure(http.StatusNotFound, "routine_not_found",
		"This routine does not exist or was deleted.")
	failRoutineExpected = newFailure(http.StatusUnprocessableEntity, "routine_expected",
		"This is a task and not a routine, so it has no schedule.")
	failRoutineNotSaved = newFailure(http.StatusInternalServerError, "routine_not_saved",
		"The routine could not be saved. Check that there is room on the disk, then try again.")
	failRoutinePromptMissing = newFailure(http.StatusBadRequest, "routine_prompt_missing",
		"The routine has no prompt. Write what its tasks should do.")
	failRoutineInterval = newFailure(http.StatusUnprocessableEntity, "routine_interval_too_short",
		"A routine can run once a minute at most. Choose a longer interval.")
	failRoutineTimes = newFailure(http.StatusUnprocessableEntity, "routine_times",
		"A routine has either an interval or a time of day.")
	failRoutineDaily = newFailure(http.StatusUnprocessableEntity, "routine_time_of_day",
		"This is no time of day. It needs a time like 09:00, days of the week and a time zone.")
	failRoutineFlowUnknown = newFailure(http.StatusUnprocessableEntity, "routine_flow_unknown",
		"The routine names a fleet that does not exist. Choose one of those listed.")
	failRoutineKind = newFailure(http.StatusUnprocessableEntity, "routine_kind_unknown",
		"A routine cannot start tasks of this kind.")
)

// allowedRoutineSpawnKinds bounds what a user may set as a routine's
// spawn_kind at the API boundary. It prevents routines from spawning,
// say, agent-session tasks that would confuse the lifecycle machinery.
var allowedRoutineSpawnKinds = []store.TaskKind{
	store.TaskKindTask,
}

// minRoutineIntervalMinutes guards against "fire every second" misuse.
// Engine integration still respects RoutineEnabled=false for a hard pause,
// but the minimum keeps the instance-task churn reasonable.
const minRoutineIntervalMinutes = 1

// RoutineResponse is the JSON shape returned by the routines API. It is
// a deliberate subset of store.Task: only the fields the UI needs to
// render a routine card.
//
//ts:export Routine
type RoutineResponse struct {
	ID     uuid.UUID `json:"id"`
	Title  string    `json:"title"` // empty when it was given none
	Prompt string    `json:"prompt"`

	// What the tasks of the routine are given besides the prompt.
	Files              []attachment.File                    `json:"files,omitempty"`
	Criteria           string                               `json:"criteria"`
	Timeout            int                                  `json:"timeout"` // minutes
	Model              string                               `json:"model"`   // empty for the default
	Sandbox            harness.ID                           `json:"sandbox"` // empty for the default
	SandboxByActivity  map[store.SandboxActivity]harness.ID `json:"sandbox_by_activity,omitempty"`
	MaxCostUSD         float64                              `json:"max_cost_usd"`     // 0 for no limit
	MaxInputTokens     int                                  `json:"max_input_tokens"` // 0 for no limit
	CustomPassPatterns []string                             `json:"custom_pass_patterns,omitempty"`
	CustomFailPatterns []string                             `json:"custom_fail_patterns,omitempty"`

	Tags                   []string       `json:"tags,omitempty"`
	Kind                   store.TaskKind `json:"kind"`
	RoutineIntervalSeconds int            `json:"routine_interval_seconds"` // 0 for a routine with a time of day
	// RoutineDaily is the time of day at which the routine runs, in place of an
	// interval.
	RoutineDaily       *schedule.Daily `json:"routine_daily,omitzero"`
	RoutineEnabled     bool            `json:"routine_enabled"`
	RoutineNextRun     *time.Time      `json:"routine_next_run,omitempty"`
	RoutineLastFiredAt *time.Time      `json:"routine_last_fired_at,omitempty"`
	// RoutineSpawnKind is the Kind of the tasks an older routine creates.
	RoutineSpawnKind store.TaskKind `json:"routine_spawn_kind,omitempty"`
	// RoutineSpawnFlow is the flow of the tasks the routine creates.
	RoutineSpawnFlow string    `json:"routine_spawn_flow,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (h *Handler) routineResponse(t *store.Task) RoutineResponse {
	return RoutineResponse{
		ID:                     t.ID,
		Title:                  t.Title,
		Prompt:                 t.Prompt,
		Files:                  t.Files,
		Criteria:               t.Criteria,
		Timeout:                t.Timeout,
		Model:                  value(t.ModelOverride),
		Sandbox:                t.Sandbox,
		SandboxByActivity:      t.SandboxByActivity,
		MaxCostUSD:             t.MaxCostUSD,
		MaxInputTokens:         t.MaxInputTokens,
		CustomPassPatterns:     t.CustomPassPatterns,
		CustomFailPatterns:     t.CustomFailPatterns,
		Tags:                   slices.Clone(t.Tags),
		Kind:                   t.Kind,
		RoutineIntervalSeconds: t.RoutineIntervalSeconds,
		RoutineDaily:           t.RoutineDaily,
		RoutineEnabled:         t.RoutineEnabled,
		RoutineNextRun:         t.RoutineNextRun,
		RoutineLastFiredAt:     t.RoutineLastFiredAt,
		RoutineSpawnKind:       t.RoutineSpawnKind,
		RoutineSpawnFlow:       h.flowsRegistry().ResolveRoutineFlow(t),
		CreatedAt:              t.CreatedAt,
		UpdatedAt:              t.UpdatedAt,
	}
}

// routineTimesRequest is when a routine should run, in a request: every so many
// minutes, or at a time of day.
type routineTimesRequest struct {
	IntervalMinutes *int            `json:"interval_minutes"`
	Daily           *schedule.Daily `json:"daily"`
}

// check returns why the times cannot be taken, and nil when they can or when the
// request has none.
func (t routineTimesRequest) check() *refusal {
	switch {
	case t.IntervalMinutes != nil && t.Daily != nil:
		return &refusal{failure: failRoutineTimes}
	case t.IntervalMinutes != nil && *t.IntervalMinutes < minRoutineIntervalMinutes:
		return &refusal{failure: failRoutineInterval}
	case t.Daily != nil:
		if err := t.Daily.Validate(); err != nil {
			return &refusal{failure: failRoutineDaily, cause: err}
		}
	}
	return nil
}

// routineList has the routines of the workspace, oldest first.
//
//ts:export RoutineList
type routineList struct {
	Routines []RoutineResponse `json:"routines"`
}

// routineTriggered says that the routine runs as soon as it can.
//
//ts:export RoutineTriggered
type routineTriggered struct {
	Queued bool `json:"queued"`
}

// ListRoutines handles GET …/routines. Returns every routine card in
// the store of the workspace, sorted by creation time so the list order
// is stable across reloads.
func (b *Board) ListRoutines(w http.ResponseWriter, r *http.Request) {
	s := b.store
	tasks := s.TasksForPrincipal(r.Context(), principalFromRequest(r), false)
	out := make([]RoutineResponse, 0, 4)
	for i := range tasks {
		if tasks[i].IsRoutine() {
			out = append(out, b.routineResponse(&tasks[i]))
		}
	}
	slices.SortFunc(out, func(a, b RoutineResponse) int {
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	httpjson.Write(w, http.StatusOK, routineList{Routines: out})
}

// routineRun is a run of a routine that is to come.
//
//ts:export RoutineRun
type routineRun struct {
	Routine uuid.UUID `json:"routine"`
	At      time.Time `json:"at"`
}

// routineRuns has the runs of all routines of the workspace in the order in which they come.
//
//ts:export RoutineRuns
type routineRuns struct {
	Runs []routineRun `json:"runs"`
}

// longestRuns is the longest time for which runs are listed at once. It is that of the
// schedule, which shows them.
const longestRuns = 100 * 24 * time.Hour

var failRoutineRunsRange = newFailure(http.StatusBadRequest, "routine_runs_range",
	"The runs cannot be listed for this time. Reload the page and try again.")

// ListRoutineRuns answers with the runs between ?from= and ?to=, both in RFC 3339. Of a
// routine that runs several times a day there is the first of each day.
func (b *Board) ListRoutineRuns(w http.ResponseWriter, r *http.Request) {
	from, err := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, toErr := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if err := errors.Join(err, toErr); err != nil || !to.After(from) || to.Sub(from) > longestRuns {
		fail(w, r, failRoutineRunsRange, err)
		return
	}
	runs := []routineRun{}
	now := time.Now()
	for _, t := range b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), false) {
		if !t.IsRoutine() || isRoutineStoppedStatus(t.Status) {
			continue
		}
		times := b.timesOf(t)
		if times == nil {
			continue
		}
		for _, at := range runsOnDays(times, now, from, to) {
			runs = append(runs, routineRun{Routine: t.ID, At: at})
		}
	}
	slices.SortStableFunc(runs, func(a, b routineRun) int { return a.At.Compare(b.At) })
	httpjson.Write(w, http.StatusOK, routineRuns{Runs: runs})
}

// CreateRoutine handles POST …/routines. It wraps the generic store
// creation with routine-specific validation (whitelisted spawn kind,
// minimum interval), then persists a card with Kind=TaskKindRoutine.
func (b *Board) CreateRoutine(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		taskSettings
		routineTimesRequest
		Title     string      `json:"title"`
		Prompt    string      `json:"prompt"`
		Files     []uuid.UUID `json:"files"`
		Criteria  string      `json:"criteria"`
		SpawnKind string      `json:"spawn_kind"`
		SpawnFlow string      `json:"spawn_flow"`
		Enabled   *bool       `json:"enabled"`
		Tags      []string    `json:"tags"`
	}](w, r)
	if !ok {
		return
	}

	if strings.TrimSpace(req.Prompt) == "" {
		fail(w, r, failRoutinePromptMissing, nil)
		return
	}
	if req.IntervalMinutes == nil && req.Daily == nil {
		fail(w, r, failRoutineTimes, nil)
		return
	}
	if refused := req.check(); refused != nil {
		refused.answer(w, r)
		return
	}
	if refused := b.checkSettings(req.taskSettings); refused != nil {
		refused.answer(w, r)
		return
	}

	// spawn_flow wins over spawn_kind, which only older clients send.
	spawnKind := store.TaskKind(req.SpawnKind)
	if req.SpawnFlow != "" {
		if _, known := b.flowsRegistry().Get(req.SpawnFlow); !known {
			failWith(w, r, failRoutineFlowUnknown, nil, map[string]any{"flow": req.SpawnFlow})
			return
		}
	} else if !slices.Contains(allowedRoutineSpawnKinds, spawnKind) {
		fail(w, r, failRoutineKind, nil)
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	files, refused := b.chosenFiles(req.Files, "", nil)
	if refused != nil {
		refused.answer(w, r)
		return
	}

	s := b.store

	opts := store.TaskCreateOptions{
		Title:                  strings.TrimSpace(req.Title),
		Prompt:                 req.Prompt,
		Files:                  files,
		Criteria:               req.Criteria,
		Kind:                   store.TaskKindRoutine,
		Tags:                   req.Tags,
		RoutineIntervalSeconds: value(req.IntervalMinutes) * 60,
		RoutineDaily:           req.Daily,
		RoutineEnabled:         enabled,
		RoutineSpawnKind:       spawnKind,
		RoutineSpawnFlow:       req.SpawnFlow,
	}
	req.apply(&opts)
	setOwner(r, &opts)
	task, err := s.CreateTaskWithOptions(r.Context(), opts)
	if err != nil {
		fail(w, r, failRoutineNotSaved, err)
		return
	}
	b.insertEventOrLog(r.Context(), s, task.ID, store.EventTypeSystem, map[string]any{
		"kind":             "routine:created",
		"interval_seconds": task.RoutineIntervalSeconds,
		"daily":            task.RoutineDaily,
		"enabled":          task.RoutineEnabled,
		"spawn_kind":       string(task.RoutineSpawnKind),
		"spawn_flow":       task.RoutineSpawnFlow,
	})
	httpjson.Write(w, http.StatusCreated, b.routineResponse(task))
}

// requireRoutine returns the routine that the request is about, and answers the
// request when it returns false.
func (b *Board) requireRoutine(w http.ResponseWriter, r *http.Request) (*store.Store, *store.Task, bool) {
	id, ok := PathID(w, r)
	if !ok {
		return nil, nil, false
	}
	s := b.store
	task, ok := s.FindTask(r.Context(), principalFromRequest(r), id)
	if !ok || task.DeletedAt != nil {
		fail(w, r, failRoutineNotFound, nil)
		return nil, nil, false
	}
	if !task.IsRoutine() {
		fail(w, r, failRoutineExpected, nil)
		return nil, nil, false
	}
	return s, &task.Task, true
}

// UpdateRoutine handles PATCH …/routines/{id}: what the routine is called and
// what it gives the tasks it makes from now on. A field that is left out stays
// as it is; the schedule has a request of its own.
func (b *Board) UpdateRoutine(w http.ResponseWriter, r *http.Request) {
	s, task, ok := b.requireRoutine(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[struct {
		taskSettings
		Title    *string      `json:"title"`
		Prompt   *string      `json:"prompt"`
		Files    *[]uuid.UUID `json:"files"` // all that its tasks are to get
		Criteria *string      `json:"criteria"`
	}](w, r)
	if !ok {
		return
	}
	if req.Prompt != nil && strings.TrimSpace(*req.Prompt) == "" {
		fail(w, r, failRoutinePromptMissing, nil)
		return
	}
	if refused := b.checkSettings(req.taskSettings); refused != nil {
		refused.answer(w, r)
		return
	}
	if req.Title != nil {
		*req.Title = strings.TrimSpace(*req.Title)
	}
	edit := req.edit()
	edit.Title, edit.Prompt, edit.Criteria = req.Title, req.Prompt, req.Criteria
	if req.Files != nil {
		files, refused := b.chosenFiles(*req.Files, s.FilesOf(task.ID), task.Files)
		if refused != nil {
			refused.answer(w, r)
			return
		}
		edit.Files = &files
	}
	if err := s.EditRoutine(r.Context(), task.ID, edit); err != nil {
		fail(w, r, failRoutineNotSaved, err)
		return
	}
	updated, err := s.GetTask(r.Context(), task.ID)
	if err != nil {
		fail(w, r, failRoutineNotFound, nil)
		return
	}
	httpjson.Write(w, http.StatusOK, b.routineResponse(updated))
}

// UpdateRoutineSchedule handles PATCH …/routines/{id}/schedule. Fields
// omitted from the body are left unchanged so the UI can apply partial
// updates (e.g. toggle enabled without re-sending the interval).
func (b *Board) UpdateRoutineSchedule(w http.ResponseWriter, r *http.Request) {
	s, task, ok := b.requireRoutine(w, r)
	if !ok {
		return
	}
	id := task.ID
	req, ok := decodeBody[struct {
		routineTimesRequest
		Enabled *bool `json:"enabled"`
	}](w, r)
	if !ok {
		return
	}
	if refused := req.check(); refused != nil {
		refused.answer(w, r)
		return
	}

	if req.IntervalMinutes != nil {
		if err := s.UpdateRoutineSchedule(r.Context(), id, *req.IntervalMinutes*60); err != nil {
			fail(w, r, failRoutineNotSaved, err)
			return
		}
	}
	if req.Daily != nil {
		if err := s.UpdateRoutineDaily(r.Context(), id, *req.Daily); err != nil {
			fail(w, r, failRoutineNotSaved, err)
			return
		}
	}
	if req.Enabled != nil {
		if err := s.UpdateRoutineEnabled(r.Context(), id, *req.Enabled); err != nil {
			fail(w, r, failRoutineNotSaved, err)
			return
		}
	}

	updated, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failRoutineNotSaved, err)
		return
	}
	b.insertEventOrLog(r.Context(), s, id, store.EventTypeSystem, map[string]any{
		"kind":             "routine:schedule_updated",
		"interval_seconds": updated.RoutineIntervalSeconds,
		"daily":            updated.RoutineDaily,
		"enabled":          updated.RoutineEnabled,
	})
	httpjson.Write(w, http.StatusOK, b.routineResponse(updated))
}

// TriggerRoutine handles POST …/routines/{id}/trigger: the routine runs now, also
// while it is paused. Its next run is an interval from now, or at its time of day.
func (b *Board) TriggerRoutine(w http.ResponseWriter, r *http.Request) {
	s, task, ok := b.requireRoutine(w, r)
	if !ok {
		return
	}
	id := task.ID
	b.insertEventOrLog(r.Context(), s, id, store.EventTypeSystem, map[string]any{
		"kind": "routine:triggered",
	})
	//nolint:contextcheck // the instance outlives the request, and its events carry no caller
	b.goBackground("routine", func() { b.fireRoutine(context.Background(), id) })
	logger.Handler.Info("routine: trigger requested", "routine", id)
	httpjson.Write(w, http.StatusAccepted, routineTriggered{Queued: true})
}
