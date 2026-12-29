// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// chatAbout has a person begin a chat about a task, and shows tells whether it is in their list.
func (a *api) chatAbout(t *testing.T, task uuid.UUID) (shows func() bool) {
	t.Helper()
	chat := decode[struct {
		ID string `json:"id"`
	}](t, a.do(http.MethodPost, "/agent/sessions", `{"name":"About the parser","focused_task":"`+task.String()+`"}`))
	return func() bool {
		t.Helper()
		return strings.Contains(a.do(http.MethodGet, "/agent/sessions", "").Body.String(), chat.ID)
	}
}

// A chat about a task is put away when the task starts or is given up, and comes back with it to
// the backlog, whoever has moved it.
func TestChatsAboutATask_FollowIt(t *testing.T) {
	t.Parallel()
	start := func(t *testing.T, a *api, id uuid.UUID) {
		t.Helper()
		wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusOK, "in_progress")
	}
	fail := func(t *testing.T, a *api, id uuid.UUID) {
		t.Helper()
		start(t, a, id)
		must(t, a.s.SetTaskFailureCategory(t.Context(), id, store.FailureCategoryWorktree))
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusFailed))
	}
	for name, tc := range map[string]struct {
		move  func(*testing.T, *api, uuid.UUID)
		shows bool
	}{
		"it is started": {start, false},
		"it is cancelled": {func(t *testing.T, a *api, id uuid.UUID) {
			wantReply(t, a.patch(id, `{"status":"cancelled"}`), http.StatusOK, "cancelled")
		}, false},
		"its routine is cancelled": {func(t *testing.T, a *api, id uuid.UUID) {
			routine, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Kind: store.TaskKindRoutine})
			must(t, err)
			must(t, a.s.UpdateTaskTags(t.Context(), id, []string{"spawned-by:" + routine.ID.String()}))
			wantReply(t, a.patch(routine.ID, `{"status":"cancelled"}`), http.StatusOK, "cancelled")
		}, false},
		"its person has it begin again": {func(t *testing.T, a *api, id uuid.UUID) {
			fail(t, a, id)
			wantReply(t, a.patch(id, `{"status":"backlog"}`), http.StatusOK, "backlog")
		}, true},
		"it begins again by itself": {func(t *testing.T, a *api, id uuid.UUID) {
			a.hasRoomFor(t, 1)
			fail(t, a, id)
			a.seed(t, store.TaskStatusInProgress, "") // has the only place
			a.automate(t)
			waittest.For(t, waitLimit, func() bool { return a.status(t, id) == store.TaskStatusBacklog })
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusBacklog, "")
			shows := a.chatAbout(t, id)
			if !shows() {
				t.Fatal("the chat is not there from the start")
			}
			tc.move(t, a, id)
			waittest.For(t, waitLimit, func() bool { return shows() == tc.shows })
		})
	}
}

func TestChatsAboutATask_GoWithItsSpec(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "file.txt", "x\n")
	spectest.WriteSpec(t, folder, "export.md", "validated", "Export the week.", nil, nil)
	a := newAPI(t, folder)
	spec := `","paths":["specs/export.md"]}`
	wantReply(t, a.do(http.MethodPost, "/specs/transition", `{"action":"dispatch`+spec), http.StatusCreated, "")
	shows := a.chatAbout(t, a.s.ListTasks(t.Context(), false)[0].ID)
	wantReply(t, a.do(http.MethodPost, "/specs/transition", `{"action":"undispatch`+spec), http.StatusOK, "")
	if shows() {
		t.Error("the chat about the cancelled task is still in the list")
	}
}
