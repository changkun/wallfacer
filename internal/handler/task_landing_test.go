// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// Accepted work goes into the line, with the message of the person if there is
// one. Some agents name no session, and a task may have no folder: all go the same
// way.
func TestAcceptedWorkGoesIntoTheLine(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	for _, tc := range []struct{ name, session, repo, body, message string }{
		{"with a session", "sess-1", repo, "", ""},
		{"without a session", "", repo, `{}`, ""},
		{"with a message", "sess-1", repo, `{"message":" parser: read empty files\n"}`, "parser: read empty files"},
		{"without a folder", "sess-1", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			var id uuid.UUID
			if tc.repo == "" {
				id = a.seed(t, store.TaskStatusWaiting, tc.session)
			} else {
				id = a.seedWith(t, store.TaskStatusWaiting, tc.session, tc.repo, tc.repo)
			}
			wantReply(t, a.post(id, "/done", tc.body), http.StatusOK, `"ok"`)
			if got := a.task(t, id); got.Status != store.TaskStatusCommitting || got.Landing == nil || got.Landing.Message != tc.message {
				t.Errorf("status %s with landing %+v, want it in the line with the message %q", got.Status, got.Landing, tc.message)
			}
			if got := a.r.Landing(); !slices.Equal(got, []uuid.UUID{id}) {
				t.Errorf("%v land, want this task", got)
			}
			if !a.hasEvent(t, id, store.EventTypeStateChange, `"to":"committing"`) {
				t.Error("the history does not say that the work was accepted")
			}
			wantReply(t, a.post(id, "/done", ""), http.StatusConflict, `"task_not_waiting"`)
		})
	}
}

// The changes of the person that kept the work from being merged are committed on request, the
// files that the task has named. What was settled before still holds.
func TestThePersonsChangesAreCommittedFirst(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	seen := []look.File{migration}
	files := []store.UncommittedFiles{{Folder: "/code/tally", Files: []string{"README.md"}}}
	must(t, a.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser, Message: "parser: read empty files", LookedAt: seen}))
	must(t, a.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemInTheWay, Text: "in the way", Uncommitted: files}))
	a.looks(id, migration)

	wantReply(t, a.post(id, "/done", `{"commit_changes":true}`), http.StatusOK, `"ok"`)
	got := a.task(t, id).Landing
	if got == nil || !reflect.DeepEqual(got.Commit, files) || got.Message != "parser: read empty files" || !slices.Equal(got.LookedAt, seen) {
		t.Errorf("the landing is %+v, want it with the files and as it was accepted before", got)
	}

	// Without the request the changes stay as they are.
	must(t, a.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemInTheWay, Text: "in the way", Uncommitted: files}))
	a.looks(id)
	wantReply(t, a.post(id, "/done", ""), http.StatusOK, `"ok"`)
	if got := a.task(t, id).Landing; got.Commit != nil {
		t.Errorf("%+v would be committed", got.Commit)
	}
}

// A task can leave the line until its work is on the way to others.
func TestATaskIsTakenOutOfTheLine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		code int
		text string
	}{
		{"in time", nil, http.StatusOK, `"ok"`},
		{"too late", store.ErrPublished, http.StatusConflict, `"task_being_published"`},
		{"it has landed", store.ErrNotLanding, http.StatusConflict, `"task_not_in_line"`},
		{"it is gone", store.ErrTaskNotFound, http.StatusNotFound, `"task_not_found"`},
		{"the disk is full", errDiskFull, http.StatusInternalServerError, "disk full"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			a.r.takeOutErr = tc.err
			id := a.seed(t, store.TaskStatusCommitting, "sess-1")
			wantReply(t, a.post(id, "/take-out", ""), tc.code, tc.text)
			if !slices.Equal(a.r.TakeOutCalls, []uuid.UUID{id}) {
				t.Errorf("%v were taken out, want this task", a.r.TakeOutCalls)
			}
		})
	}
}

// The person sees where nothing lands and why, and can settle it.
func TestARepositoryWhoseLineStandsStill(t *testing.T) {
	t.Parallel()
	repo, other := newRepo(t), newRepo(t)
	a := newAPI(t, repo, other)
	wantReply(t, a.do(http.MethodGet, "/git/line-questions", ""), http.StatusOK, `{"questions":[]}`)
	a.r.Questions = map[string]*runner.Question{repo: {Folder: repo, Branch: "main", Here: 2, Remote: 1}}
	wantReply(t, a.do(http.MethodGet, "/git/line-questions", ""), http.StatusOK,
		`{"questions":[{"folder":`+toJSON(t, repo)+`,"branch":"main","here":2,"remote":1}]}`)

	body := `{"folder":` + toJSON(t, repo) + `}`
	for _, tc := range []struct {
		err  error
		code int
		text string
	}{
		{nil, http.StatusOK, `{"got":0}`},
		{&runner.SyncError{Step: runner.SyncFetch, Err: errDiskFull}, http.StatusInternalServerError, `"git_fetch_failed"`},
		{&gitbranch.InTheWay{Files: []string{"b.txt"}}, http.StatusConflict, `"git_changes_in_the_way"`},
		{&gitbranch.InTheWay{Busy: true}, http.StatusConflict, `"git_operation_in_progress"`},
		{errDiskFull, http.StatusInternalServerError, "disk full"},
	} {
		a.r.settleErr = tc.err
		wantReply(t, a.do(http.MethodPost, "/git/line-questions", body), tc.code, tc.text)
	}
	wantReply(t, a.do(http.MethodPost, "/git/line-questions", `{"folder":"/elsewhere"}`), http.StatusBadRequest, `"git_folder_not_in_workspace"`)
	if len(a.r.SettleCalls) != 5 {
		t.Errorf("%d answers, want none for a folder of nobody", len(a.r.SettleCalls))
	}
}
