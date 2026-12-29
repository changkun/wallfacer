// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// A person looks at a part, writes to it and stops it. Everything else is for the whole task.
func TestParts_WhatAPersonCanDo(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t, repo)
	lead := a.seedWith(t, store.TaskStatusWaiting, "lead", repo, addWorktree(t, repo, "task/lead"))
	part, done := a.seedPart(t, lead, "part", store.TaskStatusInProgress), a.seedPart(t, lead, "done", store.TaskStatusDone)
	const isPart = `"code":"task_is_part"`
	for _, path := range []string{"/done", "/resume", "/sync", "/hooks", "/move", "/take-out", "/seen"} {
		wantReply(t, a.post(part, path, `{}`), http.StatusConflict, isPart)
	}
	wantReply(t, a.patch(part, `{"status":"cancelled"}`), http.StatusConflict, isPart)
	wantReply(t, a.do(http.MethodDelete, taskPath(part), ""), http.StatusConflict, isPart)
	for _, path := range []string{"", "/events", "/diff", "/turn-usage"} {
		wantReply(t, a.get(part, path), http.StatusOK, "")
	}

	const open = `"code":"task_parts_open"`
	wantReply(t, a.post(lead, "/done", `{}`), http.StatusConflict, open)
	wantReply(t, a.post(lead, "/sync", `{}`), http.StatusConflict, open)

	wantReply(t, a.post(part, "/feedback", `{"message":"Use a map."}`), http.StatusOK, "waits")
	if inbox := a.task(t, part).Inbox; len(inbox) != 1 || inbox[0].Text != "Use a map." {
		t.Errorf("the part has %+v", inbox)
	}
	wantReply(t, a.do(http.MethodDelete, taskPath(part)+"/messages/"+a.task(t, part).Inbox[0].ID.String(), ""), http.StatusOK, "")
	wantReply(t, a.post(part, "/stop", `{}`), http.StatusOK, "stopping") // only its turn
	if got := a.status(t, part); got != store.TaskStatusInProgress {
		t.Errorf("the part is %s after its turn was cut short", got)
	}
	wantReply(t, a.post(part, "/stop", `{"wait":true}`), http.StatusOK, "stopping")
	if got := a.status(t, part); got != store.TaskStatusCancelled {
		t.Errorf("the part that was stopped is %s", got)
	}
	wantReply(t, a.post(part, "/stop", `{"wait":true}`), http.StatusConflict, `"code":"task_not_running"`)
	if inbox := a.task(t, lead).Inbox; len(inbox) != 1 || !strings.Contains(inbox[0].Text, "- part was cancelled by the person.") {
		t.Errorf("the lead has %+v", inbox)
	}
	wantReply(t, a.post(done, "/feedback", `{"message":"Look again."}`), http.StatusOK, "resumed")
	if run, _ := a.r.run(lead); !strings.Contains(run.prompt, `About the part "done": Look again.`) {
		t.Errorf("the lead goes on with %q", run.prompt)
	}
}

// Stop reaches the parts of a task, also while only they work.
func TestParts_StopTheWholeTask(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	lead := a.seed(t, store.TaskStatusWaiting, "lead")
	part, queued := a.seedPart(t, lead, "part", store.TaskStatusInProgress), a.seedPart(t, lead, "queued", store.TaskStatusBacklog)
	var stopped []uuid.UUID
	a.r.onStop = func(id uuid.UUID) { stopped = append(stopped, id) }
	wantReply(t, a.post(lead, "/stop", `{"wait":true}`), http.StatusOK, "stopping")
	if !slices.Contains(stopped, part) || !a.task(t, lead).IsStopped() || !a.task(t, part).IsStopped() || !a.task(t, queued).IsStopped() {
		t.Errorf("stopped are the agents of %v", stopped)
	}
	wantReply(t, a.post(lead, "/stop", `{}`), http.StatusConflict, `"code":"task_not_running"`)
}

// Others on the board of a team see a task that is at work and none of its parts, and nobody gets
// it while a part is open.
func TestTeamBoard_ATaskWithParts(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	task := ada.createTask(t, "add a parser")
	ada.card(id, "add a parser", anyCard)
	part := ada.seedPart(t, task, "secret part", store.TaskStatusInProgress)
	must(t, ada.s.ForceUpdateTaskStatus(t.Context(), task, store.TaskStatusWaiting))
	ada.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.InProgress && !k.NeedsPerson })
	give := toJSON(t, teamboard.OwnerChange{Do: teamboard.GiveBack, To: bob.ID})
	ada.owns(task.String(), give, http.StatusConflict, "task_parts_open")
	bob.news <- struct{}{}
	if board := toJSON(t, bob.board(id)); strings.Contains(board, "secret part") || strings.Contains(board, part.String()) {
		t.Errorf("Bob sees the part: %s", board)
	}
	must(t, ada.s.CancelTask(context.Background(), part))
	ada.owns(task.String(), give, http.StatusNoContent, "")
}
