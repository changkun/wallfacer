// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/store"
)

var migration = look.File{Folder: "/code/tally", Path: "db/1.sql", Print: "p1"}

// looks has a person look at some changes of a task before they land.
func (a *api) looks(id uuid.UUID, files ...look.File) {
	a.r.Looks = map[uuid.UUID][]look.File{id: files}
}

// TestLook_IsAskedBeforeWorkIsAccepted takes the work only with the changes that there are.
func TestLook_IsAskedBeforeWorkIsAccepted(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	other := look.File{Folder: "/code/tally", Path: "db/2.sql", Print: "p2"}
	a.looks(id, migration, other)
	for body, missing := range map[string][]look.File{
		"": {migration, other},
		`{"looked_at":[{"folder":"/code/tally","path":"db/1.sql","print":"p1"},{"folder":"/code/tally","path":"db/2.sql","print":"before"}]}`: {other},
	} {
		rec := a.post(id, "/done", body)
		wantReply(t, rec, http.StatusConflict, "task_look_first")
		details := decode[struct {
			Error struct {
				Details struct{ Files []look.File } `json:"details"`
			} `json:"error"`
		}](t, rec).Error.Details
		if !slices.Equal(details.Files, missing) {
			t.Errorf("after %s to be looked at is %+v, want %+v", body, details.Files, missing)
		}
	}
	if a.status(t, id) != store.TaskStatusWaiting {
		t.Fatal("the work was accepted")
	}
	wantReply(t, a.post(id, "/done", `{"looked_at":[{"folder":"/code/tally","path":"db/2.sql","print":"p2"},{"folder":"/code/tally","path":"db/1.sql","print":"p1"}]}`), http.StatusOK, "ok")
	if got := a.task(t, id).Landing.LookedAt; !slices.Equal(got, []look.File{other, migration}) {
		t.Errorf("the person has looked at %+v", got)
	}

	a.r.LooksErr = errors.New("git is not there")
	unread := a.seed(t, store.TaskStatusWaiting, "sess-1")
	wantReply(t, a.post(unread, "/done", ""), http.StatusInternalServerError, "task_diff_failed")
}

func TestLook_ListsTheTasksThatThePersonSees(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	a.looks(id, migration)
	a.seed(t, store.TaskStatusWaiting, "sess-1")
	list := func() map[uuid.UUID][]look.File {
		return decode[struct {
			Files map[uuid.UUID][]look.File `json:"files"`
		}](t, a.do(http.MethodGet, "/tasks/to-look-at", "")).Files
	}
	if got := list(); len(got) != 1 || !slices.Equal(got[id], []look.File{migration}) {
		t.Errorf("the list is %v", got)
	}
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
	if got := list(); got == nil || len(got) != 0 {
		t.Errorf("while its agent works the list is %v", got)
	}
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	a.signIn(t, "bob", "globex")
	if got := list(); len(got) != 0 {
		t.Errorf("somebody else sees %v", got)
	}
}

// TestLook_AutomationLeavesTheWorkToThePerson and has them told at once: it will never go
// further by itself.
func TestLook_AutomationLeavesTheWorkToThePerson(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		repo := newRepo(t)
		looked := a.seedWith(t, store.TaskStatusInProgress, "sess-1", repo, repo)
		a.looks(looked, migration)
		plain := a.seedWith(t, store.TaskStatusInProgress, "sess-1", repo, repo)
		for _, id := range []uuid.UUID{looked, plain} {
			must(t, a.s.UpdateTaskTestRun(context.Background(), id, false, "pass"))
			must(t, a.s.ForceUpdateTaskStatus(context.Background(), id, store.TaskStatusWaiting))
		}
		wantReply(t, a.do(http.MethodPut, "/automation", `{"autosubmit":true}`), http.StatusOK, "")
		time.Sleep(aMoment)
		if got := a.status(t, plain); got != store.TaskStatusCommitting {
			t.Errorf("the other task is %s", got)
		}
		if got := a.status(t, looked); got != store.TaskStatusWaiting {
			t.Errorf("the task is %s", got)
		}
		wantTold(t, told(), notice.Notice{
			Title: "add a parser", Text: "The work has changes that a person looks at before they land · parser", Path: "/board?task=" + looked.String(), Workspace: a.ws,
		})
	})
}

func TestLook_ThePathsOfAWorkspace(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	paths := func(body string) []string {
		return decode[struct {
			LookAt []string `json:"look_at"`
		}](t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, body)).LookAt
	}
	if got := paths(`{"look_at":[" migrations/ ","","*.sql"]}`); !slices.Equal(got, []string{"migrations/", "*.sql"}) {
		t.Errorf("the paths are %q", got)
	}
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"look_at":["../else"]}`), http.StatusUnprocessableEntity, "look_path_invalid")
	if got := paths(`{"name":"tally"}`); len(got) != 2 {
		t.Errorf("another change leaves %q", got)
	}
	if got := paths(`{"look_at":[]}`); got == nil || len(got) != 0 {
		t.Errorf("without a path there are %q", got)
	}
}
