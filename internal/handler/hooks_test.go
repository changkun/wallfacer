// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/store"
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

func TestHooks_ThatTheRepositoriesCallFor(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	must(t, os.WriteFile(filepath.Join(folder, "package.json"), []byte("{}"), 0o600))
	must(t, os.WriteFile(filepath.Join(folder, "yarn.lock"), nil, 0o600))
	a := newManagedAPI(t, folder)
	rec := a.do(http.MethodGet, "/hooks/proposals", "")
	wantReply(t, rec, http.StatusOK, "")
	found := decode[struct {
		Hooks []hooks.Found `json:"hooks"`
	}](t, rec).Hooks
	if len(found) != 1 || found[0].File != "yarn.lock" {
		t.Fatalf("found %+v", found)
	}
	// It can be saved as it is.
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, toJSON(t, map[string]any{
		"hooks": hooks.Hooks{found[0].Moment: {found[0].Hook}},
	})), http.StatusOK, `"again":["yarn.lock"]`)
}

func TestHookOutput_OfARunThatHasEnded(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusCommitting, "")
	hook := hooks.Hook{Run: "make check"}
	run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: hook.Label(), Moment: hooks.Landing, Of: hook.Of(), Folder: "/repo"})
	must(t, err)
	at := "/hooks/" + run + "/output"
	wantReply(t, a.get(id, at), http.StatusNotFound, `"code":"hook_output_not_found"`)

	must(t, a.s.EndHook(t.Context(), id, run, hooks.Failed, "<b>2 tests</b> have failed"))
	rec := a.get(id, at)
	wantReply(t, rec, http.StatusOK, "<b>2 tests</b> have failed")
	if kind := rec.Header().Get("Content-Type"); kind != "text/plain; charset=utf-8" {
		t.Errorf("the output of a command is sent as %q", kind)
	}
	wantReply(t, a.get(id, "/hooks/..%2f..%2ftask/output"), http.StatusNotFound, `"code":"hook_output_not_found"`)
	wantReply(t, a.get(a.seed(t, store.TaskStatusBacklog, ""), at), http.StatusNotFound, `"code":"hook_output_not_found"`)
}
