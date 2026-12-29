// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// A new task begins at once when the person wants that, alone or with others, and is queued when
// there is no room for one more.
func TestCreateTask_Starts(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"max_parallel":2}`), http.StatusOK, "")
	one := decode[store.Task](t, a.do(http.MethodPost, "/tasks", `{"prompt":"Write a parser","start":true}`))
	if _, runs := a.r.run(one.ID); one.Status != store.TaskStatusInProgress || !runs {
		t.Errorf("the task is %s, and an agent works on it: %t", one.Status, runs)
	}
	several := decode[struct {
		Tasks []store.Task `json:"tasks"`
	}](t, a.do(http.MethodPost, "/tasks/batch", `{"tasks":[{"prompt":"Write a lexer"},{"prompt":"Write a printer"}],"start":true}`)).Tasks
	if len(several) != 2 || several[0].Status != store.TaskStatusInProgress || several[1].Status != store.TaskStatusBacklog || several[1].QueuedAt == nil {
		t.Errorf("the tasks are %+v, want one that has found room, and one that is queued", several)
	}
}
