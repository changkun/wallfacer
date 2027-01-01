// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// deployed has a hook run after the work of a task has landed.
func (a *api) deployed(t *testing.T, id uuid.UUID, how hooks.Outcome) (run string) {
	t.Helper()
	run, err := a.s.BeginHook(t.Context(), id, store.HookRun{Name: "make deploy", Moment: hooks.Landed, Of: "a", Folder: "/repo", Commit: "abc"})
	must(t, err)
	if how != "" {
		must(t, a.s.EndHook(t.Context(), id, run, store.HookEnd{Outcome: how, Outputs: []string{"no access"}}))
	}
	return run
}

func TestRunHookAgain_AfterTheLanding(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusDone, "")
	run := a.deployed(t, id, "")
	again := func(status int, says string) {
		t.Helper()
		wantReply(t, a.post(id, "/hooks/"+run+"/again", ""), status, says)
	}
	again(http.StatusConflict, `"code":"hook_not_repeatable"`) // it has not ended

	run = a.deployed(t, id, hooks.Failed)
	again(http.StatusOK, `"running"`)
	if got := a.r.Again; len(got) != 1 || got[0].ID != run || a.task(t, id).Status != store.TaskStatusDone {
		t.Errorf("%+v run again, and the task is %s", got, a.task(t, id).Status)
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{&hookfile.Held{File: &hookfile.File{Folder: "/repo"}}, http.StatusConflict, "hooks_not_allowed"},
		{runner.ErrOtherHook, http.StatusConflict, "hook_not_repeatable"},
		{errors.New("the disk is full"), http.StatusInternalServerError, "hook_not_started"},
	} {
		a.r.AfterErr = c.err
		again(c.status, `"code":"`+c.code+`"`)
	}
}

// The person is told once of a deployment that fails. The next one that works makes up for it.
func TestHooksAfterwards_OneThatFailsIsTold(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		first, second := a.seed(t, store.TaskStatusDone, ""), a.seed(t, store.TaskStatusDone, "")
		a.deployed(t, first, hooks.Failed)
		time.Sleep(time.Minute)
		wantTold(t, told(), notice.Notice{Title: "add a parser", Text: "“make deploy” failed. Read its output · parser", Path: "/board?task=" + first.String(), Workspace: a.ws, Waits: true})
		if items := a.inbox(t).Items; len(items) != 1 {
			t.Errorf("what waits for the person is %+v", items)
		}
		a.deployed(t, second, hooks.Passed)
		time.Sleep(time.Minute)
		if items := a.inbox(t).Items; len(items) != 0 {
			t.Errorf("after one that worked, %+v waits for the person", items)
		}
		third := a.seed(t, store.TaskStatusDone, "")
		a.deployed(t, third, hooks.Impossible)
		if items := a.inbox(t).Items; len(items) != 1 {
			t.Errorf("after one that could not run, %+v waits for the person", items)
		}
		must(t, a.s.SetTaskArchived(t.Context(), third, true))
		if items := a.inbox(t).Items; len(items) != 0 {
			t.Errorf("once the task is archived, %+v waits for the person", items)
		}
	})
}

// What follows a release has no task. It is news for a day.
func TestHooksAfterwards_OneAfterARelease(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		released := a.s.Released()
		must(t, released.Begin([]store.HookRun{{ID: "1", Name: "npm publish", Moment: hooks.Released, Of: "a", Folder: "/x/repo", Version: "v1.2.0", Started: time.Now()}}))
		must(t, released.EndHook(t.Context(), "1", store.HookEnd{Outcome: hooks.Failed, Outputs: []string{"no access"}}))
		time.Sleep(time.Hour)
		wantTold(t, told(), notice.Notice{Title: "v1.2.0 of repo", Text: "“npm publish” failed. Read its output · parser", Path: "/shipping?repository=repo&tab=releases", Workspace: a.ws, Waits: true})
		time.Sleep(24 * time.Hour)
		if items := a.inbox(t).Items; len(items) != 0 {
			t.Errorf("the day after, %+v waits for the person", items)
		}
	})
}

// Tasks whose hooks were not allowed when they landed go on after the answer, the first one first.
func TestHooksAfterwards_GoOnAfterTheAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		_, file := a.bringHooks(t, "hooks: {landed: [{run: make deploy}]}")
		var ids []uuid.UUID
		for range 3 {
			ids = append(ids, a.seed(t, store.TaskStatusCommitting, ""))
		}
		for _, id := range []uuid.UUID{ids[1], ids[2], ids[0]} {
			time.Sleep(time.Second)
			must(t, a.s.Landed(t.Context(), id, store.Following{Held: &store.HeldHooks{Moment: hooks.Landed, Folder: file.Folder}}))
		}
		if items := a.inbox(t).Items; len(items) != 1 || items[0].Why != "“add a parser” is waiting for them" {
			t.Errorf("what waits for the person is %+v", items)
		}
		a.automate(t)
		synctest.Wait()
		a.r.TakeWentOn()
		a.answerHooks(t, file, hookfile.Allowed, http.StatusOK, "")
		synctest.Wait()
		if got := a.r.TakeWentOn(); !slices.Equal(got, []uuid.UUID{ids[1], ids[2], ids[0]}) {
			t.Errorf("%v go on, want %v first", got, ids[1])
		}
	})
}

// An instruction for after a landing is a task that starts by itself, also where nothing else does.
func TestHooksAfterwards_AnInstructionIsATask(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		a.automate(t)
		must(t, a.app.MakeTaskAfter(t.Context(), a.ws, store.TaskCreateOptions{Prompt: "Update the docs.", Title: "Update the docs.", FromHook: hooks.Landed}))
		a.wantStarts(t, 1)
		if err := a.app.MakeTaskAfter(t.Context(), "another", store.TaskCreateOptions{Prompt: "Update the docs."}); err == nil {
			t.Error("a task is made in a workspace that is not there")
		}
	})
}

func TestRelease_WithHooks(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	commit := f.commit(t, "a.txt")
	book, file := f.bringHooks(t, "hooks: {released: [{run: npm publish}]}")
	f.r.AfterErr = &hookfile.Held{File: file}
	if code := f.release(t, commit, "v1.0.0", ""); code != "hooks_not_allowed" || git(t, f.repo, "tag") != "" {
		t.Fatalf("a release whose hooks are not allowed: %q", code)
	}
	// The person is asked about the version of that commit.
	must(t, book.Allow(f.hooksBecome(t, "hooks: {}")))
	f.r.FilesAt = map[string]*hookfile.File{commit: file}
	if got := f.hookFile(t); got.Hash != file.Sum || got.State != hookfile.Asks {
		t.Errorf("the person is asked about %+v", got)
	}

	f.r.AfterErr = nil
	if code := f.release(t, commit, "v1.0.0", ""); code != "" || !slices.Equal(f.r.Releases, []string{f.repo + " v1.0.0"}) {
		t.Errorf("%q, and hooks run after %v", code, f.r.Releases)
	}
	f.r.ReleasedErr = errors.New("the disk is full")
	rec := f.do(http.MethodPost, "/shipping/release", toJSON(t, shipping.ReleaseRequest{Folder: f.repo, Commit: commit, Version: "v1.0.1"}))
	wantReply(t, rec, http.StatusOK, `"problem":"The hooks for after a release did not all start."`)
}

func TestReleasedHooks_AreShownAndRunAgain(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	released := a.s.Released()
	must(t, released.Begin([]store.HookRun{
		{ID: "1", Name: "npm publish", Moment: hooks.Released, Of: "a", Folder: "/repo", Version: "v1"},
		{ID: "2", Name: "npm publish", Moment: hooks.Released, Of: "a", Folder: "/other", Version: "v2"},
	}))
	must(t, released.EndHook(t.Context(), "1", store.HookEnd{Outcome: hooks.Failed, Outputs: []string{"no access"}}))
	rec := a.do(http.MethodGet, "/shipping/hooks?folder="+url.QueryEscape("/repo"), "")
	wantReply(t, rec, http.StatusOK, "")
	if runs := decode[struct {
		Runs []store.HookRun `json:"runs"`
	}](t, rec).Runs; len(runs) != 1 || runs[0].Version != "v1" || runs[0].Outcome != hooks.Failed {
		t.Errorf("the runs are %+v", runs)
	}
	wantReply(t, a.do(http.MethodGet, "/shipping/hooks?folder=none", ""), http.StatusOK, `{"runs":[]}`)
	wantReply(t, a.do(http.MethodGet, "/shipping/hooks/1/output", ""), http.StatusOK, "no access")
	wantReply(t, a.do(http.MethodGet, "/shipping/hooks/3/output", ""), http.StatusNotFound, `"code":"hook_output_not_found"`)

	wantReply(t, a.do(http.MethodPost, "/shipping/hooks/1/again", ""), http.StatusOK, `"running"`)
	wantReply(t, a.do(http.MethodPost, "/shipping/hooks/2/again", ""), http.StatusConflict, `"code":"hook_not_repeatable"`)
	wantReply(t, a.do(http.MethodPost, "/shipping/hooks/3/again", ""), http.StatusConflict, `"code":"hook_not_repeatable"`)
	if got := a.r.Again; len(got) != 1 || got[0].ID != "1" {
		t.Errorf("%+v run again", got)
	}
}
