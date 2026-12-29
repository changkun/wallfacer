// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"reflect"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
)

func TestHooks_OfAWorkspaceAndOfOneRepository(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := toJSON(t, a.folders(t)[0])
	type chosen struct {
		Hooks   hooks.Hooks            `json:"hooks"`
		HooksOf map[string]hooks.Hooks `json:"hooks_of"`
	}
	put := func(body string) chosen {
		t.Helper()
		rec := a.do(http.MethodPut, "/api/workspaces/"+a.ws, body)
		wantReply(t, rec, http.StatusOK, "")
		return decode[chosen](t, rec)
	}
	want := func(got chosen, all hooks.Hooks, of map[string]hooks.Hooks) {
		t.Helper()
		if !reflect.DeepEqual(got, chosen{all, of}) {
			t.Errorf("got %+v, want %+v", got, chosen{all, of})
		}
	}
	none, all := map[string]hooks.Hooks{}, hooks.Hooks{hooks.Landing: {{Run: "make check", Minutes: 5}, {Run: "npm test", Within: "app"}}}

	want(put(`{}`), hooks.Hooks{}, none)
	want(put(`{"hooks":{"landing":[{"run":" make check ","minutes":5},{"run":"npm test","within":"./app/"}]}}`), all, none)
	// Each of the two can be sent alone and leaves the other.
	want(put(`{"hooks_of":{`+folder+`:{"landing":[]}}}`), all, map[string]hooks.Hooks{a.folders(t)[0]: {hooks.Landing: {}}})
	want(put(`{"hooks_of":{}}`), all, none)

	for body, code := range map[string]string{
		`{"hooks":{"landing":[{"run":""}]}}`:                                   "hook_without_command",
		`{"hooks":{"landing":[{"run":"a","within":"../b"}]}}`:                  "hook_outside_repository",
		`{"hooks":{"landing":[{"run":"a","minutes":241}]}}`:                    "hook_minutes_invalid",
		`{"hooks":{"someday":[{"run":"a"}]}}`:                                  "hook_moment_unknown",
		`{"hooks_of":{` + folder + `:{"landing":[{"run":"a","minutes":-1}]}}}`: "hook_minutes_invalid",
		`{"hooks_of":{"/elsewhere":{"landing":[{"run":"make check"}]}}}`:       "shipping_folder_not_in_workspace",
	} {
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, body), http.StatusUnprocessableEntity, code)
	}
	want(put(`{}`), all, none)
}
