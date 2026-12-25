// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/store"
)

// Where reviews do not run, asking for one is refused, and a switch that is
// still on leaves the work to the test agent.
func TestReviewSupport_TestsWhereReviewsDoNotRun(t *testing.T) {
	repo := newRepo(t)
	a := newAPI(t)
	oneRoundReview(t, a, func(context.Context, string) (string, error) {
		t.Error("a critic was asked")
		return noAttacks, nil
	})
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"review_supported":true`)
	a.switchOn(t, "review")
	adversarialtest.SetSupported(t, false)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))

	wantReply(t, a.do(http.MethodPut, "/api/config", `{"review":true,"autotest":true}`), http.StatusNotImplemented, `"review_unsupported"`)
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"autotest":false`)
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"review_supported":false`)
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"review":false`)
	wantReply(t, a.post(id, "/review", ""), http.StatusNotImplemented, `"review_unsupported"`)
	if n := a.r.started(); n != 0 {
		t.Errorf("%d agents were started by refused requests", n)
	}

	a.switchOn(t, "autotest")
	if n := a.r.started(); n != 1 {
		t.Errorf("%d test agents were started, want one", n)
	}
	wantReply(t, a.do(http.MethodPut, "/api/config", `{"review":false}`), http.StatusOK, `"review":false`)
}
