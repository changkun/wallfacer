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

	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// toldTask is the answer to a press on "Fix it" or "Send to the agent".
type toldTask struct {
	Task  shipping.TaskName `json:"task"`
	Works bool              `json:"works"`
}

// failedCheck has GitHub say that the job 42 failed, and why.
func (f *shippingFixture) failedCheck() {
	f.failedCheckWith(reply(http.StatusOK, "--- FAIL: TestSum\n"))
}

func (f *shippingFixture) failedCheckWith(log http.HandlerFunc) {
	f.answers = map[string]any{"repository": data("repository", map[string]any{"object": map[string]any{"statusCheckRollup": map[string]any{"contexts": map[string]any{"nodes": []map[string]any{
		{"__typename": "CheckRun", "databaseId": 42, "name": "test", "status": "COMPLETED", "conclusion": "FAILURE", "checkSuite": map[string]any{"workflowRun": map[string]any{}}},
	}}}}})}
	f.gh.Handle("GET /api/v3/repos/o/r/actions/jobs/42/logs", log)
}

func (f *shippingFixture) repair(t *testing.T, status int) toldTask {
	t.Helper()
	rec := f.do(http.MethodPost, "/shipping/repair", toJSON(t, map[string]string{"folder": f.repo}))
	wantReply(t, rec, status, "")
	return decode[toldTask](t, rec)
}

func TestRepairBranch_OneTaskForOneFailure(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	body := toJSON(t, map[string]string{"folder": f.repo})
	wantReply(t, f.do(http.MethodPost, "/shipping/repair", body), http.StatusConflict, "branch_does_not_fail")

	good, bad := f.commit(t, "a.txt"), f.commit(t, "b.txt")
	f.checks = map[string]string{good: "SUCCESS", bad: "FAILURE"}
	f.failedCheck()
	f.connect("me") // forgets what GitHub said before

	made := f.repair(t, http.StatusCreated)
	task, err := f.s.GetTask(context.Background(), made.Task.ID)
	must(t, err)
	if !made.Works || made.Task.Title != "Repair the checks of main" || !strings.Contains(task.Prompt, "TestSum") || !strings.Contains(task.Prompt, "write b.txt") {
		t.Errorf("the task %+v is told:\n%s", made, task.Prompt)
	}
	if r := f.only(t); r.Failure == nil || r.Failure.Repair == nil || r.Failure.Repair.ID != task.ID {
		t.Errorf("the page says %+v", r.Failure)
	}
	if again := f.repair(t, http.StatusOK); again.Task.ID != task.ID {
		t.Errorf("a second press made the task %+v", again)
	}

	// The repair is on the branch, and until its checks have ended it counts.
	ctx := context.Background()
	repaired := f.commit(t, "c.txt")
	must(t, f.s.UpdateTaskBaseCommitHashes(ctx, task.ID, map[string]string{f.repo: bad}))
	must(t, f.s.UpdateTaskCommitHashes(ctx, task.ID, map[string]string{f.repo: repaired}))
	f.connect("me")
	if r := f.only(t); r.Failure == nil || r.Failure.Repair == nil {
		t.Errorf("while the checks of the repair run: %+v", r.Failure)
	}
	f.checks[repaired] = "FAILURE"
	f.connect("me")
	if r := f.only(t); r.Failure == nil || r.Failure.Repair != nil {
		t.Errorf("after the repair failed: %+v", r.Failure)
	}
	if next := f.repair(t, http.StatusCreated); next.Task.ID == task.ID {
		t.Error("a repair that failed is not followed by another one")
	}
}

func TestRepairBranch_WithoutRoomTheTaskWaits(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	bad := f.commit(t, "a.txt")
	f.checks[bad] = "FAILURE"
	f.failedCheck()
	wantReply(t, f.do(http.MethodPut, "/api/env", `{"max_parallel_tasks":1}`), http.StatusNoContent, "")
	f.seed(t, store.TaskStatusInProgress, "")
	made := f.repair(t, http.StatusCreated)
	task, err := f.s.GetTask(context.Background(), made.Task.ID)
	must(t, err)
	if made.Works || task.Status != store.TaskStatusBacklog {
		t.Errorf("the task %+v is %s", made, task.Status)
	}
}

func TestTellOfPull_OnceForEachPieceOfNews(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.seedWith(t, store.TaskStatusWaiting, "", f.repo, addWorktree(t, f.repo, "task/x"))
	pull := map[string]any{
		"id": "PR_8", "number": 8, "state": "OPEN", "headRefName": "task/x", "headRefOid": "h8",
		"statusCheckRollup": map[string]any{"contexts": map[string]any{"checkRunCountsByState": []map[string]any{{"state": "FAILURE", "count": 1}}}},
	}
	f.pulls = []map[string]any{pull, {"id": "PR_9", "number": 9, "state": "OPEN", "headRefName": "typo"}}
	f.failedCheck()
	f.answers["node"] = data("node", map[string]any{
		"reviews": map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "CHANGES_REQUESTED", "body": "Use a map", "author": map[string]any{"login": "anna"}}}},
	})
	tell := func(number, status int, want string) {
		t.Helper()
		wantReply(t, f.do(http.MethodPost, "/shipping/tell", toJSON(t, map[string]any{"folder": f.repo, "number": number})), status, want)
	}
	coming := func() *shipping.Pull {
		t.Helper()
		page := f.page(t)
		if len(page.Coming) != 1 {
			t.Fatalf("coming = %+v", page.Coming)
		}
		return page.Coming[0].Pull
	}

	if !coming().Tell {
		t.Error("the failed check is not offered")
	}
	tell(9, http.StatusNotFound, "pull_request_without_task")
	tell(7, http.StatusNotFound, "pull_request_not_open")
	tell(8, http.StatusOK, `"works":true`)
	task, err := f.s.GetTask(context.Background(), id)
	must(t, err)
	if task.Status != store.TaskStatusInProgress || len(task.Inbox) != 1 || !strings.Contains(task.Inbox[0].Text, "TestSum") || task.Pulls[f.repo].Number != 8 {
		t.Errorf("the task is %s with %+v and %+v", task.Status, task.Inbox, task.Pulls)
	}
	if coming().Tell {
		t.Error("the failed check is offered again")
	}
	tell(8, http.StatusConflict, "nothing_to_tell")

	// A review comes in while the agent works.
	pull["reviews"] = map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "CHANGES_REQUESTED"}}}
	f.connect("me")
	if !coming().Tell {
		t.Error("the review is not offered")
	}
	tell(8, http.StatusOK, `"works":false`)
	task, err = f.s.GetTask(context.Background(), id)
	must(t, err)
	wantReply(t, f.do(http.MethodGet, "/shipping/reviews?number=8&folder="+queryEscape(f.repo), ""), http.StatusOK, `"told":["R1"]`)
	if len(task.Inbox) != 2 || !strings.Contains(task.Inbox[1].Text, "> Use a map") || strings.Contains(task.Inbox[1].Text, "TestSum") {
		t.Errorf("the inbox is %+v", task.Inbox)
	}
}

// TestContinuePull presses for the pull request of somebody whose checks fail and in
// which a review asks for a change.
func TestContinuePull(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	failed := map[string]any{"contexts": map[string]any{"checkRunCountsByState": []map[string]any{{"state": "FAILURE", "count": 1}}}}
	f.pulls = []map[string]any{
		{"id": "PR_8", "number": 8, "title": "Newer tools", "state": "OPEN", "headRefName": "tools", "headRefOid": "h8", "author": map[string]any{"login": "bob"}, "statusCheckRollup": failed,
			"reviews": map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "CHANGES_REQUESTED"}}}},
		{"id": "PR_9", "number": 9, "state": "OPEN", "headRefName": "typo", "headRefOid": "h9"},
		{"id": "PR_11", "number": 11, "title": "Faster search", "state": "OPEN", "headRefName": "search", "headRefOid": "h11", "author": map[string]any{"login": "bob"},
			"latestOpinionatedReviews": map[string]any{"nodes": []map[string]any{{"state": "CHANGES_REQUESTED", "author": map[string]any{"login": "anna"}}}},
			"reviews":                  map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "CHANGES_REQUESTED"}}}},
		{"id": "PR_10", "number": 10, "state": "OPEN", "headRefName": "typo", "headRefOid": "h10", "isCrossRepository": true, "statusCheckRollup": failed},
	}
	f.failedCheck()
	f.answers["node"] = data("node", map[string]any{
		"reviews": map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "CHANGES_REQUESTED", "body": "Use a map", "author": map[string]any{"login": "anna"}}}},
	})
	goOn := func(number, status int, want string) toldTask {
		t.Helper()
		rec := f.do(http.MethodPost, "/shipping/continue", toJSON(t, map[string]any{"folder": f.repo, "number": number}))
		wantReply(t, rec, status, want)
		if status >= 400 {
			return toldTask{}
		}
		return decode[toldTask](t, rec)
	}
	offered := func() (numbers []int) {
		t.Helper()
		for _, work := range f.page(t).Others {
			if work.Pull.Continue {
				numbers = append(numbers, work.Pull.Number)
			}
		}
		return numbers
	}

	if got := offered(); !slices.Equal(got, []int{8, 11}) {
		t.Errorf("offered for %v, want 8 and 11", got)
	}
	goOn(9, http.StatusConflict, "pull_request_needs_nothing")
	goOn(10, http.StatusConflict, "pull_request_from_a_fork")
	goOn(7, http.StatusNotFound, "pull_request_not_open")
	f.r.TakeOverErr = errors.New("no access")
	goOn(8, http.StatusBadGateway, "pull_request_not_fetched")
	if n := len(f.s.ListTasks(context.Background(), true)); n != 0 {
		t.Fatalf("%d tasks are left of what did not work", n)
	}
	f.r.TakeOverErr = nil

	made := goOn(8, http.StatusCreated, "")
	task := f.task(t, made.Task.ID)
	if !made.Works || task.Title != "Newer tools" || task.Pulls[f.repo].Branch != "tools" || !slices.Contains(f.r.RunBackgroundCalls, task.ID) {
		t.Errorf("the task %+v is %+v", made, task)
	}
	for _, want := range []string{"#8 of bob", "TestSum", "> Use a map"} {
		if !strings.Contains(task.Prompt, want) {
			t.Errorf("the agent is not told %q:\n%s", want, task.Prompt)
		}
	}
	if again := goOn(8, http.StatusOK, ""); again.Task.ID != task.ID {
		t.Errorf("a second press made %+v", again)
	}
	if coming := f.page(t).Coming; len(coming) != 1 || coming[0].Task == nil || coming[0].Pull.Number != 8 || coming[0].Pull.Tell {
		t.Errorf("on its way: %+v", coming)
	}
	if other := f.task(t, goOn(11, http.StatusCreated, "").Task.ID); strings.Contains(other.Prompt, "TestSum") || !strings.Contains(other.Prompt, "> Use a map") {
		t.Errorf("the agent of the other one is told:\n%s", other.Prompt)
	}
	if got := offered(); len(got) != 0 {
		t.Errorf("still offered for %v", got)
	}
}
