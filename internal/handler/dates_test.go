// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// createTaskAt makes a task that starts at a time, beside one that has none.
func (a *api) createTaskAt(t *testing.T, at time.Time) uuid.UUID {
	t.Helper()
	a.createTask(t, "at any time")
	id := a.createTask(t, "at a date")
	wantReply(t, a.patch(id, `{"scheduled_at":"`+at.Format(time.RFC3339Nano)+`"}`), http.StatusOK, "")
	return id
}

// wantStarts compares how many agents were started since the server began.
func (a *api) wantStarts(t *testing.T, want int) {
	t.Helper()
	synctest.Wait()
	if got := a.r.started(); got != want {
		t.Errorf("%d agents were started, want %d", got, want)
	}
}

// Who gives a task a date has decided that it starts. This needs no switch, and no
// page that shows the workspace.
func TestTaskStartsAtItsDate(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		a.automate(t)
		dated := a.createTaskAt(t, time.Now().Add(30*time.Hour))
		time.Sleep(30*time.Hour - time.Minute)
		a.wantStarts(t, 0)
		time.Sleep(2 * time.Minute)
		a.wantStarts(t, 1)
		if got := a.task(t, dated).Status; got != store.TaskStatusInProgress {
			t.Errorf("the task is %q at its date", got)
		}

		// It is put back, and stays there: its date is used up.
		wantReply(t, a.patch(dated, `{"status":"cancelled"}`), http.StatusOK, "")
		wantReply(t, a.patch(dated, `{"status":"backlog"}`), http.StatusOK, "")
		if at := a.task(t, dated).ScheduledAt; at != nil {
			t.Errorf("the task that was put back still has the date %s", at)
		}
		time.Sleep(time.Hour)
		a.wantStarts(t, 1)
	})
}

// The computer was off when a task should have started.
func TestTaskStartsLateButNotAnyTime(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		off    time.Duration
		status store.TaskStatus
	}{
		"for the night":     {10 * time.Hour, store.TaskStatusInProgress},
		"for the day after": {20 * time.Hour, store.TaskStatusBacklog},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				a := newManagedAPI(t, t.TempDir())
				dated := a.createTaskAt(t, time.Now().Add(time.Hour))
				time.Sleep(time.Hour + c.off)
				a = a.restart(t)
				a.automate(t)
				time.Sleep(time.Minute)
				wantReply(t, a.get(dated, ""), http.StatusOK, `"status":"`+string(c.status)+`"`)
			})
		})
	}
}
