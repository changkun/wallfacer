// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// withCommit makes a finished task whose work is the last commit of the branch.
func (f *shippingFixture) withCommit(t *testing.T, name string) uuid.UUID {
	t.Helper()
	before := testrepo.Tip(t, f.repo, "HEAD")
	return f.landed(t, before, f.commit(t, name))
}

// undone is what git answers when it has made a worktree for the way back.
func (f *shippingFixture) undone(conflicts ...string) runner.TakenBack {
	back := runner.TakenBack{Branch: "task/back", Worktrees: map[string]string{f.repo: "/worktrees/app"}, Targets: map[string]string{f.repo: "main"}}
	if len(conflicts) > 0 {
		back.Conflicts = map[string][]string{f.repo: conflicts}
	}
	return back
}

func (f *shippingFixture) takeBack(t *testing.T, id uuid.UUID, status int, code string) *store.Task {
	t.Helper()
	before := len(f.s.ListTasks(context.Background(), true))
	rec := f.do(http.MethodPost, "/tasks/"+id.String()+"/take-back", "")
	wantReply(t, rec, status, code)
	if status != http.StatusCreated {
		if now := len(f.s.ListTasks(context.Background(), true)); now != before {
			t.Errorf("%d tasks after the refusal, want %d", now, before)
		}
		return nil
	}
	return f.task(t, decode[store.Task](t, rec).ID)
}

func TestTakeBack_LandsAtOnce(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.withCommit(t, "a.txt")
	f.r.TakenBack = f.undone()
	wantReply(t, f.do(http.MethodPut, "/api/workspaces/"+f.ws, `{"workflow":"implement-and-check"}`), http.StatusOK, "")
	made := f.takeBack(t, id, http.StatusCreated, "")
	if made.FlowID != "" {
		t.Errorf("work that only takes other work back runs %q", made.FlowID)
	}
	if made.Status != store.TaskStatusCommitting || !slices.Contains(f.r.LandCalls, made.ID) || len(f.r.RunBackgroundCalls) != 0 {
		t.Errorf("the task is %s, landing %v, agents %v", made.Status, f.r.LandCalls, f.r.RunBackgroundCalls)
	}
	if made.Title != "Revert: add a parser" || *made.TakesBack != id || made.BranchName != "task/back" || made.Targets[f.repo] != "main" {
		t.Errorf("the task is %+v", made)
	}
	f.takeBack(t, id, http.StatusConflict, "task_taken_back")

	// It is undone, and somebody asks again.
	must(t, f.s.ForceUpdateTaskStatus(context.Background(), made.ID, store.TaskStatusDone))
	f.r.TakenBack = runner.TakenBack{}
	f.takeBack(t, id, http.StatusConflict, "task_nothing_to_take_back")
	f.r.TakeBackErr = errors.New("no room")
	f.takeBack(t, id, http.StatusInternalServerError, "task_take_back_failed")
}

func TestTakeBack_AnAgentResolvesConflicts(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.withCommit(t, "a.txt")
	f.r.TakenBack = f.undone("a.txt", "b.txt")
	made := f.takeBack(t, id, http.StatusCreated, "")
	if made.Status != store.TaskStatusInProgress || !slices.Contains(f.r.RunBackgroundCalls, made.ID) || len(f.r.LandCalls) != 0 {
		t.Errorf("the task is %s, landing %v, agents %v", made.Status, f.r.LandCalls, f.r.RunBackgroundCalls)
	}
	work := f.task(t, id)
	for _, want := range []string{"- app: a.txt, b.txt", "git diff " + work.BaseCommitHashes[f.repo] + " " + work.CommitHashes[f.repo]} {
		if !strings.Contains(made.Prompt, want) {
			t.Errorf("the agent is not told %q:\n%s", want, made.Prompt)
		}
	}
	if strings.Contains(made.Prompt, "In the others") {
		t.Errorf("there are no others:\n%s", made.Prompt)
	}
}

func TestTakeBack_WithoutRoomTheTaskWaits(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.withCommit(t, "a.txt")
	wantReply(t, f.do(http.MethodPut, "/api/env", `{"max_parallel_tasks":1}`), http.StatusNoContent, "")
	f.seed(t, store.TaskStatusInProgress, "")
	f.r.TakenBack = f.undone("a.txt")
	if made := f.takeBack(t, id, http.StatusCreated, ""); made.Status != store.TaskStatusBacklog {
		t.Errorf("the task is %s", made.Status)
	}
}

func TestTakeBack_OnlyWhatHasLanded(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.r.TakenBack = f.undone()
	f.takeBack(t, f.seed(t, store.TaskStatusWaiting, ""), http.StatusConflict, "task_not_landed")
	f.takeBack(t, uuid.New(), http.StatusNotFound, "task_not_found")
}

// A task that landed goes on. Its work is taken back as a whole, once it is known what
// belongs to it.
func TestTakeBack_OfATaskThatWentOn(t *testing.T) {
	t.Parallel()
	f, ctx := newShippingFixture(t, byTag), context.Background()
	id := f.withCommit(t, "a.txt")
	first := f.task(t, id)
	must(t, f.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusInProgress))
	f.r.TakenBack = f.undone("a.txt")
	f.takeBack(t, id, http.StatusConflict, "task_at_work_again")
	must(t, f.s.CancelTask(ctx, id))
	made := f.takeBack(t, id, http.StatusCreated, "")
	diff := func(task *store.Task) string {
		return "- app: `git diff " + task.BaseCommitHashes[f.repo] + " " + task.CommitHashes[f.repo] + "`\n"
	}
	if !strings.Contains(made.Prompt, diff(first)) {
		t.Errorf("the agent is not told what has landed:\n%s", made.Prompt)
	}
	must(t, f.s.CancelTask(ctx, made.ID))

	must(t, f.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusDone))
	must(t, f.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusInProgress))
	must(t, f.s.UpdateTaskBaseCommitHashes(ctx, id, map[string]string{f.repo: first.CommitHashes[f.repo]}))
	must(t, f.s.UpdateTaskCommitHashes(ctx, id, map[string]string{f.repo: f.commit(t, "b.txt")}))
	must(t, f.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusDone))
	if made = f.takeBack(t, id, http.StatusCreated, ""); !strings.Contains(made.Prompt, diff(first)+diff(f.task(t, id))) {
		t.Errorf("the agent is not told of both landings:\n%s", made.Prompt)
	}
}

// The branch fails because of one task. Taking it back is the repair, so nobody is
// asked for another one.
func TestTakeBack_RepairsTheBranch(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	good := f.commit(t, "a.txt")
	id := f.withCommit(t, "b.txt")
	f.checks = map[string]string{good: "SUCCESS", f.task(t, id).CommitHashes[f.repo]: "FAILURE"}
	f.connect("me")
	f.r.TakenBack = f.undone()
	made := f.takeBack(t, id, http.StatusCreated, "")
	if note := f.only(t).Failure; note == nil || note.Repair == nil || note.Repair.ID != made.ID {
		t.Errorf("the page says %+v", note)
	}

	// Another task that has nothing to do with it is no repair.
	must(t, f.s.CancelTask(context.Background(), made.ID))
	f.takeBack(t, f.landed(t, good+"~1", good), http.StatusCreated, "")
	if note := f.only(t).Failure; note == nil || note.Repair != nil {
		t.Errorf("after another task was taken back, the page says %+v", note)
	}
}
