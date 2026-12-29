// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/review"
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

	must(t, a.s.EndHook(t.Context(), id, run, store.HookEnd{Outcome: hooks.Failed, Outputs: []string{"<b>2 tests</b> have failed"}}))
	rec := a.get(id, at)
	wantReply(t, rec, http.StatusOK, "<b>2 tests</b> have failed")
	if kind := rec.Header().Get("Content-Type"); kind != "text/plain; charset=utf-8" {
		t.Errorf("the output of a command is sent as %q", kind)
	}
	wantReply(t, a.get(id, at+"?answer=1"), http.StatusNotFound, `"code":"hook_output_not_found"`)
	wantReply(t, a.get(id, at+"?answer=all"), http.StatusNotFound, `"code":"hook_output_not_found"`)
	wantReply(t, a.get(id, "/hooks/..%2f..%2ftask/output"), http.StatusNotFound, `"code":"hook_output_not_found"`)
	wantReply(t, a.get(a.seed(t, store.TaskStatusBacklog, ""), at), http.StatusNotFound, `"code":"hook_output_not_found"`)
}

// Several agents can answer in one run, each with an output of its own.
func TestHookOutput_OfEachAgent(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusWaiting, "")
	run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: "Names", Kind: hooks.Instruction, Moment: hooks.Done, Of: "a"})
	must(t, err)
	must(t, a.s.EndHook(t.Context(), id, run, store.HookEnd{Outcome: hooks.Passed, Outputs: []string{"the first", "the second"}, Answers: []store.HookAnswer{{Turn: 2}, {Turn: 3}}}))
	wantReply(t, a.get(id, "/hooks/"+run+"/output?answer=1"), http.StatusOK, "the second")
	wantReply(t, a.get(id, "/hooks/"+run+"/output"), http.StatusOK, "the first")
}

// While a hook runs, its output is sent as it comes, and only to who asks for it with its task.
func TestHookOutput_OfARunUnderWay(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusInProgress, "")
	run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: "make check", Moment: hooks.Done, Of: "a", Folder: "/repo"})
	must(t, err)
	a.r.HookLive = livelog.Tail(100)
	_, err = a.r.HookLive.Write([]byte("compiles\n"))
	must(t, err)
	a.r.HookLive.Close()
	wantReply(t, a.get(id, "/hooks/"+run+"/output"), http.StatusOK, "compiles")
	wantReply(t, a.get(a.seed(t, store.TaskStatusInProgress, ""), "/hooks/"+run+"/output"), http.StatusNotFound, `"code":"hook_output_not_found"`)
}

func TestRunHookAgain_OnlyOnWorkThatWaits(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusWaiting, "")
	run := func(at hooks.Moment) string {
		t.Helper()
		run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: "make check", Moment: at, Of: "a", Folder: "/repo"})
		must(t, err)
		return "/hooks/" + run + "/again"
	}
	done, landing := run(hooks.Done), run(hooks.Landing)
	wantReply(t, a.post(id, landing, ""), http.StatusConflict, `"code":"hook_not_repeatable"`)
	wantReply(t, a.post(id, "/hooks/other/again", ""), http.StatusConflict, `"code":"hook_not_repeatable"`)
	wantReply(t, a.post(id, done, ""), http.StatusOK, `"running"`)
	if task, err := a.s.GetTask(t.Context(), id); err != nil || task.Status != store.TaskStatusInProgress || len(a.r.RunBackgroundCalls) != 1 {
		t.Errorf("the task is %s with %d runs, %v", task.Status, len(a.r.RunBackgroundCalls), err)
	}
	wantReply(t, a.post(id, done, ""), http.StatusConflict, `"code":"task_not_waiting"`)
}

// A person has waiting work reviewed by the method that they choose, and by the same one again
// from its row.
func TestReviewTask(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	wantReply(t, a.post(id, "/hooks", `{"review":"debate"}`), http.StatusOK, `"running"`)
	if got := a.status(t, id); got != store.TaskStatusInProgress {
		t.Errorf("the task is %s while it is reviewed", got)
	}
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: "Review", Kind: hooks.Review, Moment: hooks.Landing, Method: hooks.Consensus})
	must(t, err)
	wantReply(t, a.post(id, "/hooks/"+run+"/again", ""), http.StatusOK, `"running"`)
	if want := []hooks.Method{hooks.Debate, hooks.Consensus}; !slices.Equal(a.r.Reviews, want) {
		t.Errorf("the work was reviewed by %v, want %v", a.r.Reviews, want)
	}
}

func TestGetVerdict(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	begin := func() string {
		t.Helper()
		run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: "Review", Kind: hooks.Review, Moment: hooks.Landing, Method: hooks.OneReviewer})
		must(t, err)
		return run
	}
	run := begin()
	wantReply(t, a.get(id, "/hooks/"+run+"/verdict"), http.StatusNotFound, `"code":"hook_output_not_found"`)
	found := review.Verdict{Outcome: hooks.Failed, Votes: []review.Vote{{Outcome: hooks.Failed, Faults: []review.Fault{{File: "parse.go", Line: 12, Says: "An empty line panics"}}}}}
	must(t, a.s.EndHook(t.Context(), id, run, store.HookEnd{Outcome: hooks.Failed, Verdict: &found}))
	rec := a.get(id, "/hooks/"+run+"/verdict")
	wantReply(t, rec, http.StatusOK, "An empty line panics")
	if got := decode[review.Verdict](t, rec); !reflect.DeepEqual(got, found) {
		t.Errorf("the review has found %+v, want %+v", got, found)
	}
	// It goes with its run.
	begin()
	wantReply(t, a.get(id, "/hooks/"+run+"/verdict"), http.StatusNotFound, `"code":"hook_output_not_found"`)
}
