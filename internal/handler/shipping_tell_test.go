// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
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
