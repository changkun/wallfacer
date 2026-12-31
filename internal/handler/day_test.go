// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

// What has landed is counted over all workspaces.
func TestLandedSince(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t)
		parser, website := a.in(a.createWorkspace(t, "parser", t.TempDir())), a.in(a.createWorkspace(t, "website", t.TempDir()))
		parser.makes(t, "landed long ago", store.TaskStatusDone)
		time.Sleep(24 * time.Hour)
		since := time.Now()
		time.Sleep(time.Hour)
		parser.makes(t, "landed today", store.TaskStatusDone)
		website.makes(t, "landed today as well", store.TaskStatusDone)
		website.makes(t, "is ready", store.TaskStatusWaiting)
		if landed, err := a.app.LandedSince(t.Context(), since); err != nil || landed != 2 {
			t.Errorf("%d tasks have landed, %v, want 2", landed, err)
		}
	})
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
