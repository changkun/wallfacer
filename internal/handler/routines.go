// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failRoutineNotFound = failure.New(failure.NotFound, "routine_not_found",
		"This routine does not exist or was deleted.")
	failRoutineExpected = failure.New(failure.Unprocessable, "routine_expected",
		"This is a task, not a routine.")
	failRoutineNotSaved = failure.New(failure.Fault, "routine_not_saved",
		"The routine could not be saved. Check the free disk space and try again.")
	failRoutinePromptMissing = failure.New(failure.Invalid, "routine_prompt_missing",
		"Describe what the routine should do.")
	failRoutineInterval = failure.New(failure.Unprocessable, "routine_interval_too_short",
		"The shortest interval is one minute.")
	failRoutineTimes = failure.New(failure.Unprocessable, "routine_times",
		"Choose either an interval or a time of day.")
	failRoutineDaily = failure.New(failure.Unprocessable, "routine_time_of_day",
		"Enter a time such as 09:00, at least one weekday and a time zone.")
	failRoutineFlowUnknown = failure.New(failure.Unprocessable, "routine_flow_unknown",
		"This workflow does not exist. Choose one from the list.")
)

// minRoutineIntervalMinutes guards against "fire every second" misuse.
// Engine integration still respects RoutineEnabled=false for a hard pause,
// but the minimum keeps the instance-task churn reasonable.
const minRoutineIntervalMinutes = 1

// routineTimesRequest is when a routine should run, in a request: every so many
// minutes, or at a time of day.
type routineTimesRequest struct {
	IntervalMinutes *int            `json:"interval_minutes,omitzero"`
	Daily           *schedule.Daily `json:"daily,omitzero"`
}

// check returns why the times cannot be taken, and nil when they can or when the
// request has none.
func (t routineTimesRequest) check() *core.Refusal {
	switch {
	case t.IntervalMinutes != nil && t.Daily != nil:
		return &core.Refusal{Failure: failRoutineTimes}
	case t.IntervalMinutes != nil && *t.IntervalMinutes < minRoutineIntervalMinutes:
		return &core.Refusal{Failure: failRoutineInterval}
	case t.Daily != nil:
		if err := t.Daily.Validate(); err != nil {
			return &core.Refusal{Failure: failRoutineDaily, Cause: err}
		}
	}
	return nil
}

// routineTriggered says that the routine runs as soon as it can.
//
//ts:export RoutineTriggered
type routineTriggered struct {
	Queued bool `json:"queued"`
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

var failRoutineRunsRange = failure.New(failure.Invalid, "routine_runs_range",
	"The runs for this period could not be loaded. Reload the page.")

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
	for _, t := range b.Store.ListTasks(r.Context(), false) {
		if !t.IsRoutine() || core.IsRoutineStoppedStatus(t.Status) {
			continue
		}
		times := b.RoutineTimesOf(t)
		if times == nil {
			continue
		}
		for _, at := range core.RunsOnDays(times, now, from, to) {
			runs = append(runs, routineRun{Routine: t.ID, At: at})
		}
	}
	slices.SortStableFunc(runs, func(a, b routineRun) int { return a.At.Compare(b.At) })
	reply.JSON(w, http.StatusOK, routineRuns{Runs: runs})
}

// CreateRoutine handles POST …/routines. It wraps the generic store
// creation with routine-specific validation (a flow that exists,
// minimum interval), then persists a card with Kind=TaskKindRoutine.
func (b *Board) CreateRoutine(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		core.TaskSettings
		routineTimesRequest
		Title     string      `json:"title,omitzero"`
		Prompt    string      `json:"prompt"`
		Files     []uuid.UUID `json:"files,omitzero"`
		Criteria  string      `json:"criteria,omitzero"`
		SpawnFlow string      `json:"spawn_flow,omitzero"`
		Enabled   *bool       `json:"enabled,omitzero"`
		Tags      []string    `json:"tags,omitzero"`
		Project   string      `json:"project,omitzero"`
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
		refuse(w, r, refused)
		return
	}
	if refused := cmp.Or(b.CheckSettings(req.TaskSettings), b.CheckProject(req.Project)); refused != nil {
		refuse(w, r, refused)
		return
	}

	if req.SpawnFlow != "" && !b.HasWorkflow(req.SpawnFlow) {
		failWith(w, r, failRoutineFlowUnknown, nil, map[string]any{"flow": req.SpawnFlow})
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	files, refused := b.ChosenFiles(req.Files, "", nil)
	if refused != nil {
		refuse(w, r, refused)
		return
	}

	s := b.Store

	opts := store.TaskCreateOptions{
		CreatedBy:              core.PersonIn(r.Context()),
		Title:                  strings.TrimSpace(req.Title),
		Prompt:                 req.Prompt,
		Files:                  files,
		Criteria:               req.Criteria,
		Kind:                   store.TaskKindRoutine,
		Tags:                   req.Tags,
		Project:                req.Project,
		RoutineIntervalSeconds: optional.Value(req.IntervalMinutes) * 60,
		RoutineDaily:           req.Daily,
		RoutineEnabled:         enabled,
		RoutineSpawnFlow:       req.SpawnFlow,
	}
	req.Apply(&opts)
	task, err := s.CreateTaskWithOptions(r.Context(), opts)
	if err != nil {
		fail(w, r, failRoutineNotSaved, err)
		return
	}
	b.InsertEventOrLog(r.Context(), s, task.ID, store.EventTypeSystem, map[string]any{
		"kind":             "routine:created",
		"interval_seconds": task.RoutineIntervalSeconds,
		"daily":            task.RoutineDaily,
		"enabled":          task.RoutineEnabled,
		"spawn_flow":       task.RoutineSpawnFlow,
	})
	reply.JSON(w, http.StatusCreated, b.RoutineResponse(task))
}

// requireRoutine returns the routine that the request is about, and answers the
// request when it returns false.
func (b *Board) requireRoutine(w http.ResponseWriter, r *http.Request) (*store.Store, *store.Task, bool) {
	id, ok := PathID(w, r)
	if !ok {
		return nil, nil, false
	}
	s := b.Store
	task, ok := s.FindTask(r.Context(), id)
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
		core.TaskSettings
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
	if refused := b.CheckSettings(req.TaskSettings); refused != nil {
		refuse(w, r, refused)
		return
	}
	if req.Title != nil {
		*req.Title = strings.TrimSpace(*req.Title)
	}
	edit := req.Edit()
	edit.Title, edit.Prompt, edit.Criteria = req.Title, req.Prompt, req.Criteria
	if req.Files != nil {
		files, refused := b.ChosenFiles(*req.Files, s.FilesOf(task.ID), task.Files)
		if refused != nil {
			refuse(w, r, refused)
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
	reply.JSON(w, http.StatusOK, b.RoutineResponse(updated))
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
		refuse(w, r, refused)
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
	b.InsertEventOrLog(r.Context(), s, id, store.EventTypeSystem, map[string]any{
		"kind":             "routine:schedule_updated",
		"interval_seconds": updated.RoutineIntervalSeconds,
		"daily":            updated.RoutineDaily,
		"enabled":          updated.RoutineEnabled,
	})
	reply.JSON(w, http.StatusOK, b.RoutineResponse(updated))
}

// TriggerRoutine handles POST …/routines/{id}/trigger: the routine runs now, also
// while it is paused. Its next run is an interval from now, or at its time of day.
func (b *Board) TriggerRoutine(w http.ResponseWriter, r *http.Request) {
	s, task, ok := b.requireRoutine(w, r)
	if !ok {
		return
	}
	id := task.ID
	b.InsertEventOrLog(r.Context(), s, id, store.EventTypeSystem, map[string]any{
		"kind": "routine:triggered",
	})
	//nolint:contextcheck // the instance outlives the request, and its events carry no caller
	b.GoBackground("routine", func() { b.FireRoutine(context.Background(), id) })
	logger.Handler.Info("routine: trigger requested", "routine", id)
	reply.JSON(w, http.StatusAccepted, routineTriggered{Queued: true})
}
