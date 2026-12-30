// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// day asks for the day of the person.
func (a *api) day(t *testing.T) handler.Day {
	t.Helper()
	rec := a.do(http.MethodGet, "/api/day", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[handler.Day](t, rec)
}

// makes makes a task in the workspace a.ws and gives it a status. The work of one that
// is done has landed.
func (a *api) makes(t *testing.T, prompt string, status store.TaskStatus) uuid.UUID {
	t.Helper()
	id := a.createTask(t, prompt)
	open, leave, err := a.m.Open(a.ws)
	must(t, err)
	defer leave()
	if status != store.TaskStatusDone {
		must(t, open.Store.ForceUpdateTaskStatus(t.Context(), id, status))
		return id
	}
	must(t, open.Store.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	must(t, open.Store.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
	must(t, open.Store.LandedIn(t.Context(), id, "/srv/app", store.LandedCommits{Base: "a1", Tip: "b2"}))
	must(t, open.Store.Landed(t.Context(), id, store.Following{}))
	return id
}

func wantItems(t *testing.T, what string, got []handler.DayItem, want ...string) {
	t.Helper()
	var said []string
	for _, i := range got {
		said = append(said, i.Title+": "+i.Text+" "+i.Path+" "+i.Workspace+" "+i.At.UTC().Format("2 15:04"))
	}
	if !slices.Equal(said, want) {
		t.Errorf("%s:\n %q\nwant:\n %q", what, said, want)
	}
}

// The day has everything that the person should look at, whichever workspace is open.
func TestDay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) { // begins on 1 January, 2000
		a := newManagedAPI(t)
		parser, website := a.in(a.createWorkspace(t, "parser", t.TempDir())), a.in(a.createWorkspace(t, "website", t.TempDir()))
		dormant := a.in(a.createWorkspace(t, "dormant", t.TempDir()))
		dormant.makes(t, "nobody works here", store.TaskStatusWaiting)
		list, err := workspace.LoadGroups(a.config)
		must(t, err)
		for i := range list {
			list[i].Dormant = list[i].ID == dormant.ws
		}
		must(t, workspace.SaveGroups(a.config, list))

		time.Sleep(time.Hour)
		parser.makes(t, "landed long ago", store.TaskStatusDone)
		time.Sleep(24 * time.Hour)
		waits := website.makes(t, "waits since yesterday", store.TaskStatusWaiting)
		landed := parser.makes(t, "landed yesterday", store.TaskStatusDone)
		website.makes(t, "is at work", store.TaskStatusInProgress)
		time.Sleep(24 * time.Hour)
		failed := parser.makes(t, "failed today", store.TaskStatusFailed)

		website.writes(t, map[string]string{"title": "Add a search"}, map[string]string{"title": "Fix the header"})
		n := website.note(t, map[string]any{"title": "Planning", "text": "We need a search."})
		website.note(t, map[string]any{"title": "Nothing to decide", "text": "We met."})
		website.writeUp(t, n.ID)

		d := a.day(t)
		wantItems(t, "what waits", d.Waiting,
			"waits since yesterday:  /board?task="+waits.String()+" "+website.ws+" 2 01:00",
			"failed today: The task failed /board?task="+failed.String()+" "+parser.ws+" 3 01:00")
		if w := d.Waiting; len(w) != 2 || w[0].Task == nil || w[0].Task.ID != waits || w[1].Task == nil || w[1].Task.Status != store.TaskStatusFailed {
			t.Errorf("the tasks that wait are %+v", w)
		}
		wantItems(t, "what is to decide", d.ToDecide, "Planning: 2 proposals /notes/"+n.ID+" "+website.ws+" 3 01:00")
		wantItems(t, "what has landed", d.Landed, "landed yesterday:  /board?task="+landed.String()+" "+parser.ws+" 2 01:00")
		if len(d.Unread) != 0 {
			t.Errorf("%v could not be read", d.Unread)
		}
	})
}

// Accepted work that cannot land waits for the person since the first of it was accepted.
// What usually ends by itself is no matter for the person at once.
func TestDay_Line(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		folder := t.TempDir()
		a := newManagedAPI(t, folder)
		id := a.seed(t, store.TaskStatusWaiting, "")
		must(t, a.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
		a.r.Questions = map[string]*runner.Question{a.folders(t)[0]: {Folder: folder, Branch: "main", NoAnswer: "timeout"}}
		wantItems(t, "what waits at first", a.day(t).Waiting)
		time.Sleep(time.Hour)
		must(t, a.s.Accept(t.Context(), a.seed(t, store.TaskStatusWaiting, ""), store.Acceptance{By: store.TriggerUser}))
		wantItems(t, "what waits after an hour", a.day(t).Waiting,
			"Merging is paused in "+filepath.Base(folder)+": The remote is unreachable /board "+a.ws+" 1 00:00")
	})
}

// A workspace that cannot be read keeps the others from nobody, and is named.
func TestDay_Unread(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.makes(t, "add a parser", store.TaskStatusWaiting)
	disk := t.TempDir()
	folder := filepath.Join(disk, "app")
	must(t, os.Mkdir(folder, 0o700))
	broken := a.createWorkspace(t, "broken", folder)
	must(t, os.Rename(folder, filepath.Join(disk, "gone")))
	d := a.day(t)
	if len(d.Waiting) != 1 || d.Waiting[0].Path != "/board?task="+id.String() || !slices.Equal(d.Unread, []string{broken.ID}) {
		t.Errorf("the day is %+v", d)
	}
}

// The store gives a task that changes twice within one step of the clock a time that is not yet
// reached. The clock of the bubble stands still, as the one of Windows does for some milliseconds.
func TestDay_WhatWaitsSinceThisMoment(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		id := a.makes(t, "add a parser", store.TaskStatusWaiting)
		if d := a.day(t); len(d.Waiting) != 1 || d.Waiting[0].Path != "/board?task="+id.String() {
			t.Errorf("the day is %+v, want the task that waits", d)
		}
	})
}

func TestDay_OfAnotherPersonIsHidden(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.signIn(t, "alice", "")
	theirs, landed := a.makes(t, "a plan of alice", store.TaskStatusWaiting), a.makes(t, "the work of alice", store.TaskStatusDone)
	if d := a.day(t); len(d.Waiting) != 1 || d.Waiting[0].Path != "/board?task="+theirs.String() || len(d.Landed) != 1 || d.Landed[0].Path != "/board?task="+landed.String() {
		t.Errorf("the day of alice is %+v", d)
	}
	a.signIn(t, "bob", "")
	if d := a.day(t); len(d.Waiting)+len(d.Landed)+len(d.ToDecide) != 0 {
		t.Errorf("the day of bob is %+v", d)
	}
}

func TestSettings_Day(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	wantReply(t, a.do(http.MethodGet, "/api/env", ""), http.StatusOK, `"notify_day":{"at":""}`)
	for _, wrong := range []string{`{"at":"8:30"}`, `{"at":"25:00"}`, `{"at":"08:30","days":[7]}`} {
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"notify_day":`+wrong+`}`), http.StatusUnprocessableEntity, `"code":"settings_day_invalid"`)
	}
	for _, right := range []string{`{"at":"08:30","days":[1,2,3,4,5]}`, `{"at":"07:00"}`, `{"at":""}`} {
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"notify_day":`+right+`}`), http.StatusNoContent, "")
		wantReply(t, a.do(http.MethodGet, "/api/env", ""), http.StatusOK, `"notify_day":`+right)
	}
}
