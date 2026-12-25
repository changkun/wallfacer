// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

func TestSearchRoute_HidesTheTasksOfOthers(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	_, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "their parser", OrgID: "acme"})
	must(t, err)
	a.signIn(t, "bob", "globex")
	wantReply(t, a.do(http.MethodGet, "/tasks/search?q=parser", ""), http.StatusOK, "[]")
}
