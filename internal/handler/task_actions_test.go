// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

func TestTaskAction_SyncStartsOnce(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusFailed, "sess-1", repo, repo)
	if rec := a.post(id, "/sync", ""); rec.Code/100 != 2 {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
	if !a.r.wasSynced(id) {
		t.Error("the task was not synced")
	}
	wantReply(t, a.post(id, "/sync", ""), http.StatusOK, "already_syncing")
}

// Cancelling the last live run of a routine stops the routine. Runs of other
// routines and tasks that merely carry the tag have no such effect.
func TestTaskAction_CancelStopsOnlyItsOwnRoutine(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	create := func(opts store.TaskCreateOptions) uuid.UUID {
		t.Helper()
		opts.Prompt = "tidy"
		task, err := a.s.CreateTaskWithOptions(t.Context(), opts)
		must(t, err)
		return task.ID
	}
	routine := func(enabled bool) uuid.UUID {
		return create(store.TaskCreateOptions{Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 60, RoutineEnabled: enabled})
	}
	runOf := func(id uuid.UUID) uuid.UUID {
		return create(store.TaskCreateOptions{Tags: []string{"spawned-by:" + id.String()}})
	}
	const cancel = `{"status":"cancelled"}`
	auto := "routine:auto_disabled"

	live, paused, plain := routine(true), routine(false), create(store.TaskCreateOptions{})
	for _, parent := range []uuid.UUID{paused, plain, uuid.New()} {
		wantReply(t, a.patch(runOf(parent), cancel), http.StatusOK, `"status":"cancelled"`)
	}
	if a.hasEvent(t, paused, store.EventTypeSystem, auto) || a.hasEvent(t, plain, store.EventTypeSystem, auto) {
		t.Error("a routine that was not running is reported as stopped")
	}
	if !a.task(t, live).RoutineEnabled {
		t.Fatal("cancelling runs of other routines stopped this one")
	}
	wantReply(t, a.patch(runOf(live), cancel), http.StatusOK, `"status":"cancelled"`)
	if a.task(t, live).RoutineEnabled || !a.hasEvent(t, live, store.EventTypeSystem, auto) {
		t.Error("the routine still runs after its last run was cancelled")
	}
}
