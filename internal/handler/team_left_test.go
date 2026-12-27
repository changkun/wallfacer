// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/store"
)

// leaves says that somebody else has the task now.
func (a *api) leaves(t *testing.T, id uuid.UUID) {
	t.Helper()
	must(t, a.s.SetShared(t.Context(), id, &store.Shared{Board: "b", ID: id.String(), Left: true}))
}

// No switch goes on with a task that is somebody else's now, while each does with the one
// beside it.
func TestAutomation_LeavesTasksOfOthers(t *testing.T) {
	t.Parallel()
	waits := func(branch string) func(*testing.T, *api, string) uuid.UUID {
		return func(t *testing.T, a *api, repo string) uuid.UUID {
			return a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, branch+uuid.NewString()[:8]))
		}
	}
	for name, test := range map[string]struct {
		seed func(t *testing.T, a *api, repo string) uuid.UUID
		goes func(a *api, id uuid.UUID) bool // whether it went on, if that is not its status
	}{
		"autoimplement": {seed: func(t *testing.T, a *api, _ string) uuid.UUID {
			id := a.seed(t, store.TaskStatusWaiting, "sess-1")
			a.failTests(t, id, "signs are not read", 1)
			return id
		}},
		"autotest":   {seed: waits("test/")},
		"autosubmit": {seed: waits("submit/")},
		"autosync": {seed: func(t *testing.T, a *api, repo string) uuid.UUID {
			id := waits("sync/")(t, a, repo)
			commitFile(t, repo, id.String(), "new\n")
			git(t, repo, "push", "-q", "origin", "main")
			return id
		}, goes: func(a *api, id uuid.UUID) bool { return a.r.wasSynced(id) }},
		"review": {seed: func(t *testing.T, a *api, repo string) uuid.UUID {
			adversarialtest.NeedEngine(t)
			oneRoundReview(t, a, func(context.Context, string) (string, error) { return noAttacks, nil })
			return waits("review/")(t, a, repo)
		}, goes: func(a *api, id uuid.UUID) bool {
			task, err := a.s.GetTask(context.Background(), id)
			return err == nil && task.ReviewOutcome != ""
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, _ := newClone(t)
			a := newAPI(t)
			wantReply(t, a.do(http.MethodPut, "/api/env", `{"max_parallel_tasks":5}`), http.StatusNoContent, "")
			theirs, mine := test.seed(t, a, repo), test.seed(t, a, repo)
			a.leaves(t, theirs)
			goes := test.goes
			if goes == nil {
				goes = func(a *api, id uuid.UUID) bool { return a.status(t, id) != store.TaskStatusWaiting }
			}
			a.switchOn(t, name)
			if !goes(a, mine) {
				t.Error("the task of the person does not go on")
			}
			if goes(a, theirs) {
				t.Error("the task of somebody else goes on")
			}
		})
	}
}

func TestAutomation_RetriesNoTaskOfOthers(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	var failed []uuid.UUID
	for range 2 {
		id := a.seed(t, store.TaskStatusFailed, "sess-1")
		must(t, a.s.SetTaskFailureCategory(t.Context(), id, store.FailureCategoryWorktree))
		failed = append(failed, id)
	}
	a.leaves(t, failed[0])
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"max_parallel":5}`), http.StatusOK, "")
	a.automate(t)
	waittest.For(t, waitLimit, func() bool { return a.status(t, failed[1]) == store.TaskStatusInProgress })
	if got := a.status(t, failed[0]); got != store.TaskStatusFailed {
		t.Errorf("the task of somebody else is %s", got)
	}
}

// What another task asks wakes only one that is the person's.
func TestMessages_ToATaskOfOthers(t *testing.T) {
	t.Parallel()
	a := newTalkingAPI(t, `{}`)
	asking, id := a.seed(t, store.TaskStatusWaiting, "asks"), a.seed(t, store.TaskStatusWaiting, "sess-1")
	a.leaves(t, id)
	a.ask(t, asking, id)
	a.passes(t)
	if _, runs := a.r.run(id); runs {
		t.Error("the task of somebody else goes on")
	}
}

// Its pull request is that of whoever has the task now.
func TestAutomation_TellsNoTaskOfOthers(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.pullOfTask(t, map[string]any{"authorCanPushToRepository": true})
	f.leaves(t, id)
	f.switchOn(t, "repair", "revise")
	if task := f.taskNow(t, id); len(task.Inbox) != 0 || task.Status != store.TaskStatusWaiting {
		t.Errorf("the task is %s and told %+v", task.Status, task.Inbox)
	}
}
