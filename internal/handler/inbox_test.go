// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/production/productiontest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// inbox asks for what waits for the person.
func (a *api) inbox(t *testing.T) handler.Inbox {
	t.Helper()
	rec := a.do(http.MethodGet, "/api/inbox", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[handler.Inbox](t, rec)
}

// makes makes a task in the workspace a.ws and gives it a status. The work of one that
// is done has landed.
func (a *api) makes(t *testing.T, prompt string, status store.TaskStatus) uuid.UUID {
	t.Helper()
	id := a.createTask(t, prompt)
	open, leave, err := a.m.Open(a.ws)
	must(t, err)
	defer leave()
	if status != store.TaskStatusDone {
		must(t, open.Store.ForceUpdateTaskStatus(t.Context(), id, status))
		return id
	}
	must(t, open.Store.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	must(t, open.Store.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
	must(t, open.Store.LandedIn(t.Context(), id, "/srv/app", store.LandedCommits{Base: "a1", Tip: "b2"}))
	must(t, open.Store.Landed(t.Context(), id, store.Following{}))
	return id
}

// wantItems compares what waits for the person with one line for each item.
func (a *api) wantItems(t *testing.T, when string, want ...string) []handler.InboxItem {
	t.Helper()
	items, got := a.inbox(t).Items, []string{}
	for _, i := range items {
		got = append(got, fmt.Sprintf("%s: %s: %s %s", i.Kind, i.Title, i.Why, i.Path))
	}
	if !slices.Equal(got, append([]string{}, want...)) {
		t.Fatalf("%s there waits:\n %q\nwant:\n %q", when, got, want)
	}
	return items
}

// The Inbox has all that waits, whichever workspace is open, the newest first.
func TestInbox(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) { // begins on 1 January, 2000
		a := newManagedAPI(t)
		parser, website := a.in(a.createWorkspace(t, "parser", t.TempDir())), a.in(a.createWorkspace(t, "website", t.TempDir()))
		dormant := a.in(a.createWorkspace(t, "dormant", t.TempDir()))
		dormant.makes(t, "nobody works here", store.TaskStatusWaiting)
		list, err := workspace.LoadGroups(a.config)
		must(t, err)
		for i := range list {
			list[i].Dormant = list[i].ID == dormant.ws
		}
		must(t, workspace.SaveGroups(a.config, list))

		time.Sleep(time.Hour)
		waits := website.makes(t, "is ready", store.TaskStatusWaiting)
		parser.makes(t, "has landed", store.TaskStatusDone)
		website.makes(t, "is at work", store.TaskStatusInProgress)
		time.Sleep(time.Hour)
		failed := parser.makes(t, "has failed", store.TaskStatusFailed)
		time.Sleep(time.Hour)
		website.writes(t, map[string]string{"title": "Add a search"}, map[string]string{"title": "Fix the header"})
		n := website.note(t, map[string]any{"title": "Planning", "text": "We need a search."})
		website.note(t, map[string]any{"title": "Nothing to decide", "text": "We met."})
		website.writeUp(t, n.ID)

		items := a.wantItems(t, "in two workspaces",
			"note: Planning: 2 proposals /notes/"+n.ID,
			"task: has failed: The task failed /board?task="+failed.String(),
			"task: is ready: Waiting for you /board?task="+waits.String())
		for i, want := range []struct{ workspace, at string }{{website.ws, "03:00"}, {parser.ws, "02:00"}, {website.ws, "01:00"}} {
			if got := items[i]; got.Workspace != want.workspace || got.At.UTC().Format("15:04") != want.at || got.ID == "" || got.Project == nil || got.Project.ID != "" || got.Project.Name == "" {
				t.Errorf("%s is %+v", got.Title, got)
			}
		}
		if items[2].Task == nil || items[2].Task.ID != waits || items[1].Task.Status != store.TaskStatusFailed {
			t.Errorf("the tasks that wait are %+v and %+v", items[1].Task, items[2].Task)
		}

		for _, p := range website.readNote(t, n.ID).Proposals {
			wantReply(t, website.do(http.MethodPut, "/notes/"+n.ID+"/proposals/"+p.ID, `{"dismissed":true}`), http.StatusOK, "")
		}
		wantReply(t, website.patch(waits, `{"status":"cancelled"}`), http.StatusOK, "")
		wantReply(t, parser.do(http.MethodDelete, taskPath(failed), ""), http.StatusNoContent, "")
		a.wantItems(t, "once all is decided")
	})
}

// An item knows its project, by which the pages count.
func TestInbox_Projects(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	p := a.project(t, "Monthly report", "")
	id, _ := a.taskOf(t, http.MethodPost, "/tasks", map[string]any{"prompt": "export the week", "project": p.ID})
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	items := a.inbox(t).Items
	if len(items) != 1 || items[0].Project == nil || *items[0].Project != (handler.InboxProject{ID: p.ID, Name: "Monthly report"}) {
		t.Errorf("the Inbox has %+v", items)
	}
}

// Accepted work that cannot land waits for the person since the first of it was accepted.
// What usually ends by itself is no matter for the person at once.
func TestInbox_Line(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		folder := t.TempDir()
		a := newManagedAPI(t, folder)
		id := a.seed(t, store.TaskStatusWaiting, "")
		must(t, a.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
		a.r.Questions = map[string]*runner.Question{a.folders(t)[0]: {Folder: folder, Branch: "main", NoAnswer: "timeout"}}
		a.wantItems(t, "at first")
		time.Sleep(time.Hour)
		must(t, a.s.Accept(t.Context(), a.seed(t, store.TaskStatusWaiting, ""), store.Acceptance{By: store.TriggerUser}))
		items := a.wantItems(t, "after an hour", "paused: Merging is paused in "+filepath.Base(folder)+": The remote is unreachable /board")
		if at := items[0].At.UTC().Format("2 15:04"); at != "1 00:00" || items[0].Project != nil {
			t.Errorf("it waits since %s in the project %+v", at, items[0].Project)
		}
		a.r.Questions = nil
		a.wantItems(t, "once the remote answers")
	})
}

// Tasks that wait for the same answer are one item.
func TestInbox_HooksToAllow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		_, file := a.bringHooks(t, "hooks: {done: [{run: make}]}")
		held := map[uuid.UUID]bool{a.seed(t, store.TaskStatusInProgress, ""): true, a.seed(t, store.TaskStatusInProgress, ""): true}
		a.r.HoldHooks(held, nil)
		for id := range held {
			_, err := a.s.HoldForHooks(t.Context(), id, store.HeldHooks{Moment: hooks.Done, Folder: file.Folder})
			must(t, err)
		}
		a.automate(t)
		items := a.wantItems(t, "while they are not allowed",
			"hooks: Hooks to allow in "+filepath.Base(file.Folder)+": “add a parser” is waiting for them /settings?tab=hooks&repository="+url.QueryEscape(file.Folder))
		if in := items[0].Repository; in == nil || in.Folder != file.Folder {
			t.Errorf("they are in %+v", in)
		}
		a.r.HoldHooks(nil, nil)
		a.answerHooks(t, file, hookfile.Allowed, http.StatusOK, "")
		synctest.Wait()
		a.wantItems(t, "once they are allowed")
	})
}

// What a hook after a release did waits until it has worked.
func TestInbox_AHookAfterARelease(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	released := a.s.Released()
	must(t, released.Begin([]store.HookRun{{ID: "1", Name: "npm publish", Moment: hooks.Released, Of: "a", Folder: "/x/repo", Version: "v1.2.0", Started: time.Now()}}))
	must(t, released.EndHook(t.Context(), "1", store.HookEnd{Outcome: hooks.Failed}))
	items := a.wantItems(t, "after it has failed", "hook: v1.2.0 of repo: “npm publish” failed /shipping?repository=repo&tab=releases")
	if items[0].Hook == nil || items[0].Hook.ID != "1" {
		t.Errorf("its button has %+v", items[0].Hook)
	}
	must(t, released.EndHook(t.Context(), "1", store.HookEnd{Outcome: hooks.Passed}))
	a.wantItems(t, "after it has worked")
}

// Each thing on the page about shipping that goes no further without the person is in the Inbox.
func TestInbox_Shipping(t *testing.T) {
	t.Parallel()
	checks := func(state string) map[string]any {
		return map[string]any{"contexts": map[string]any{"checkRunCountsByState": []map[string]any{{"state": state, "count": 1}}}}
	}
	asked := func(login string) map[string]any {
		return map[string]any{"nodes": []map[string]any{{"requestedReviewer": map[string]any{"login": login}}}}
	}
	for name, test := range map[string]struct {
		comes, goes func(t *testing.T, f *shippingFixture)
		want        string // TASK is the ID of the task, REPO the name of the repository, and FOLDER where it is
		has         func(i handler.InboxItem) bool
	}{
		"a pull request to merge": {
			comes: func(t *testing.T, f *shippingFixture) { f.inPull(t, true); f.become("mergeStateStatus", "CLEAN") },
			goes:  func(_ *testing.T, f *shippingFixture) { f.become("state", "CLOSED") },
			want:  "change: add a parser: Ready to merge /board?task=TASK",
			has:   func(i handler.InboxItem) bool { return i.Change.Pull.Number == 8 && i.Project != nil },
		},
		"a pull request to update": {
			comes: func(t *testing.T, f *shippingFixture) { f.inPull(t, true); f.become("mergeStateStatus", "BEHIND") },
			goes:  func(_ *testing.T, f *shippingFixture) { f.become("mergeStateStatus", "BLOCKED") },
			want:  "change: add a parser: Behind main /board?task=TASK",
			has:   func(i handler.InboxItem) bool { return i.Change.Pull.Update },
		},
		"a pull request whose checks fail": {
			comes: func(t *testing.T, f *shippingFixture) {
				f.inPull(t, true)
				f.become("statusCheckRollup", checks("FAILURE"))
			},
			goes: func(_ *testing.T, f *shippingFixture) { f.become("statusCheckRollup", checks("SUCCESS")) },
			want: "change: add a parser: Its checks failed /board?task=TASK",
			has:  func(i handler.InboxItem) bool { return i.Change.Pull.Tell },
		},
		"a review": {
			comes: func(_ *testing.T, f *shippingFixture) {
				f.pulls = []map[string]any{{"id": "PR_9", "number": 9, "title": "Fix a typo", "state": "OPEN", "headRefName": "typo", "headRefOid": "h9", "author": map[string]any{"login": "bob"}, "reviewRequests": asked("me")}}
			},
			goes: func(_ *testing.T, f *shippingFixture) { f.become("reviewRequests", asked("anna")) },
			want: "change: Fix a typo: Waiting for your review /shipping/review?folder=FOLDER&number=9",
			has:  func(i handler.InboxItem) bool { return i.Change.Task == nil && i.Project == nil },
		},
		"a branch that fails": {
			comes: func(t *testing.T, f *shippingFixture) { f.checks[f.commit(t, "a.txt")] = "FAILURE" },
			goes:  func(t *testing.T, f *shippingFixture) { f.checks[f.commit(t, "b.txt")] = "SUCCESS"; f.connect("me") },
			want:  "branch: main fails in REPO: Since “write a.txt” /shipping?repository=REPO",
			has: func(i handler.InboxItem) bool {
				return i.Failure.Subject == "write a.txt" && i.Repository.Branch == "main"
			},
		},
		"a deployment": {
			comes: func(t *testing.T, f *shippingFixture) {
				f.deploys = []map[string]any{{"commitOid": f.commit(t, "a.txt"), "environment": "production", "state": "WAITING"}}
			},
			goes: func(_ *testing.T, f *shippingFixture) { f.deploys[0]["state"] = "ACTIVE"; f.connect("me") },
			want: "deployment: Deployment to production: Waiting for approval /shipping?repository=REPO",
			has:  func(i handler.InboxItem) bool { return i.Deployment.Environment == "production" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byPull)
			test.comes(t, f)
			f.wantItems(t, "before GitHub was asked")
			f.page(t)
			before := f.asked
			want := strings.NewReplacer("REPO", filepath.Base(f.repo), "FOLDER", url.QueryEscape(f.repo)).Replace(test.want)
			if tasks := f.s.ListTasks(t.Context(), true); len(tasks) > 0 {
				want = strings.ReplaceAll(want, "TASK", tasks[0].ID.String())
			}
			if item := f.wantItems(t, "after GitHub was asked", want)[0]; item.Repository == nil || item.Repository.Folder != f.repo || !test.has(item) {
				t.Errorf("the item is %+v", item)
			}
			if f.asked != before {
				t.Errorf("the Inbox has asked GitHub %d times", f.asked-before)
			}
			test.goes(t, f)
			f.page(t)
			f.wantItems(t, "afterwards")
		})
	}
}

// A pull request whose task waits as well is one step for the person.
func TestInbox_ATaskAndItsPullRequestAreOneItem(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byPull)
	id := f.inPull(t, false)
	f.become("mergeStateStatus", "CLEAN")
	f.page(t)
	f.wantItems(t, "with a pull request to merge", "task: add a parser: Waiting for you /board?task="+id.String())
}

// What the next look at GitHub does by itself is no matter for the person at once.
func TestInbox_WhatMergesItself(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byItself)
	id := f.inPull(t, true)
	f.become("updatedAt", time.Now().UTC().Format(time.RFC3339))
	f.become("mergeStateStatus", "CLEAN")
	f.page(t)
	f.wantItems(t, "at first")
	f.become("updatedAt", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
	f.page(t)
	f.wantItems(t, "after an hour", "change: add a parser: Ready to merge /board?task="+id.String())
}

func TestInbox_ErrorsInProduction(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	sentry := productiontest.NewSentry(t)
	source := a.connectSentry(t, sentry)
	sentry.Set(anIssue("71", "TypeError: total is undefined"), anIssue("72", "RangeError: too long"))
	a.atProduction(t)
	items := a.inbox(t).Items
	if len(items) != 2 || items[0].Error == nil || items[0].Error.Source != source.ID {
		t.Fatalf("the Inbox has %+v", items)
	}
	wantReply(t, a.do(http.MethodPost, "/production/sources/"+source.ID+"/errors/71/aside", ""), http.StatusNoContent, "")
	a.wantItems(t, "after one was put aside", "error: RangeError: too long: New error in production /shipping")
	wantReply(t, a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "repair it", "about": store.About{Kind: store.AboutError, Source: source.ID, ID: "72"}})), http.StatusCreated, "")
	a.wantItems(t, "after a task was made for the other")
}

// Whoever has the console open asks again and again. That keeps no workspace open, and what
// waits in one that has closed is known all the same.
func TestInbox_KeepsNoWorkspaceOpen(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		other := a.in(a.createWorkspace(t, "website", t.TempDir()))
		a.automate(t)
		failed := other.makes(t, "has failed", store.TaskStatusFailed)
		item := "task: has failed: The task failed /board?task=" + failed.String()
		wasOpen := 0
		for minute := range 180 {
			a.wantItems(t, fmt.Sprintf("in minute %d", minute), item)
			if slices.Contains(a.openWorkspaces(), other.ws) {
				wasOpen++
			}
			time.Sleep(time.Minute)
		}
		if limit := 3 * 3 * int(constants.BoardIdleTimeout/time.Minute); wasOpen > limit {
			t.Errorf("the workspace was open in %d of 180 minutes, want at most %d", wasOpen, limit)
		}
		wantReply(t, other.do(http.MethodDelete, taskPath(failed), ""), http.StatusNoContent, "")
		a.wantItems(t, "after the task was deleted")
		time.Sleep(3 * constants.BoardIdleTimeout)
		a.wantItems(t, "after it has closed again")
	})
}

// A workspace that cannot be read keeps the others from nobody, and is named.
func TestInbox_Unread(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.makes(t, "add a parser", store.TaskStatusWaiting)
	disk := t.TempDir()
	folder := filepath.Join(disk, "app")
	must(t, os.Mkdir(folder, 0o700))
	broken := a.createWorkspace(t, "broken", folder)
	must(t, os.Rename(folder, filepath.Join(disk, "gone")))
	a.wantItems(t, "in the other", "task: add a parser: Waiting for you /board?task="+id.String())
	if unread := a.inbox(t).Unread; !slices.Equal(unread, []string{broken.ID}) {
		t.Errorf("%v could not be read", unread)
	}
}

func TestInbox_OfAnotherPersonIsHidden(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.signIn(t, "alice", "")
	theirs := a.makes(t, "a plan of alice", store.TaskStatusWaiting)
	a.wantItems(t, "for alice", "task: a plan of alice: Waiting for you /board?task="+theirs.String())
	a.signIn(t, "bob", "")
	a.wantItems(t, "for bob")
}
