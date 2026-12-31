// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func (f *shippingFixture) ways(t *testing.T, id uuid.UUID) []shipping.Way {
	t.Helper()
	rec := f.do(http.MethodGet, "/tasks/"+id.String()+"/shipping", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct {
		Ways []shipping.Way `json:"ways"`
	}](t, rec).Ways
}

// way returns the stages of the one way that the task has, as in "branch done,
// released done v1.0.0".
func (f *shippingFixture) way(t *testing.T, id uuid.UUID) string {
	t.Helper()
	ways := f.ways(t, id)
	if len(ways) != 1 {
		t.Fatalf("the task has the ways %+v", ways)
	}
	var stages []string
	for _, s := range ways[0].Stages {
		stages = append(stages, strings.TrimSpace(string(s.Name)+" "+string(s.State)+" "+s.Of))
	}
	return strings.Join(stages, ", ")
}

// landed puts a finished task on the board whose work is the commits after base.
func (f *shippingFixture) landed(t *testing.T, base, tip string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := f.seed(t, store.TaskStatusCommitting, "")
	must(t, f.s.UpdateTaskBaseCommitHashes(ctx, id, map[string]string{f.repo: base}))
	must(t, f.s.UpdateTaskCommitHashes(ctx, id, map[string]string{f.repo: tip}))
	must(t, f.s.UpdateTaskStatus(ctx, id, store.TaskStatusDone))
	return id
}

func (f *shippingFixture) wantWay(t *testing.T, id uuid.UUID, want string) {
	t.Helper()
	f.connect("me") // forgets what GitHub said before
	if got := f.way(t, id); got != want {
		t.Errorf("the way is:\n %s\nwant:\n %s", got, want)
	}
}

func TestTaskShipping_ByAPushToATag(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	start := testrepo.Tip(t, f.repo, "HEAD")
	setIdentity(t, f.repo)
	commitFile(t, f.repo, "a.txt", "a")
	tip := testrepo.Tip(t, f.repo, "HEAD")
	id := f.landed(t, start, tip)

	f.wantWay(t, id, "branch waits, released ahead") // it is only on this computer
	git(t, f.repo, "push", "-q", "origin", "main")
	f.wantWay(t, id, "branch done, released waits")
	f.checks[tip] = "FAILURE"
	f.wantWay(t, id, "branch done, checks failed, released waits")
	later := f.commit(t, "b.txt")
	f.checks[later] = "IN_PROGRESS"
	f.wantWay(t, id, "branch done, checks runs, released waits")
	f.checks[later] = "SUCCESS"
	f.wantWay(t, id, "branch done, checks done, released waits")

	git(t, f.repo, "tag", "v0.1.0", start)
	f.wantWay(t, id, "branch done, checks done, released waits")
	git(t, f.repo, "tag", "v0.2.0", later)
	f.wantWay(t, id, "branch done, checks done, released done v0.2.0")
}

func TestTaskShipping_ByAPullRequestToAnEnvironment(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, shipchoice.Shipping{Land: shipchoice.LandPullAuto, Release: shipchoice.ReleaseLanding})
	start := testrepo.Tip(t, f.repo, "HEAD")
	f.deploys = []map[string]any{{"commitOid": start, "environment": "production", "state": "ACTIVE"}}
	id := f.seedWith(t, store.TaskStatusWaiting, "", f.repo, addWorktree(t, f.repo, "task/x"))
	if ways := f.ways(t, id); len(ways) != 0 {
		t.Errorf("before it is accepted the task has the ways %+v", ways)
	}

	pull := map[string]any{"id": "PR_8", "number": 8, "state": "OPEN", "headRefName": "task/x", "headRefOid": "h8"}
	f.pulls = []map[string]any{pull}
	about := func(more map[string]any) { maps.Copy(pull, more) }
	checks := func(state string) map[string]any {
		return map[string]any{"contexts": map[string]any{"checkRunCountsByState": []map[string]any{{"state": state, "count": 1}}}}
	}
	f.wantWay(t, id, "pull done, branch ahead, deployed ahead production")
	f.queue = map[string]any{"id": "Q"}
	f.wantWay(t, id, "pull done, queue ahead, branch ahead, deployed ahead production")
	if ways := f.ways(t, id); ways[0].Pull == nil || ways[0].Pull.Number != 8 {
		t.Errorf("the pull request is %+v", ways[0].Pull)
	}
	about(map[string]any{"comments": map[string]any{"totalCount": 1}}) // somebody wrote below it, which is for a person to read
	f.wantWay(t, id, "pull done, review waits, queue ahead, branch ahead, deployed ahead production")
	about(map[string]any{"comments": map[string]any{"totalCount": 0}})
	f.wantWay(t, id, "pull done, queue ahead, branch ahead, deployed ahead production")
	about(map[string]any{"reviews": map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "COMMENTED", "body": "Why?"}}}})
	f.wantWay(t, id, "pull done, review waits, queue ahead, branch ahead, deployed ahead production")
	about(map[string]any{"statusCheckRollup": checks("IN_PROGRESS"), "reviewDecision": "REVIEW_REQUIRED"})
	f.wantWay(t, id, "pull done, pull_checks runs, review waits, queue ahead, branch ahead, deployed ahead production")
	about(map[string]any{"statusCheckRollup": checks("FAILURE"), "reviewDecision": "CHANGES_REQUESTED"})
	f.wantWay(t, id, "pull done, pull_checks failed, review failed, queue ahead, branch ahead, deployed ahead production")
	about(map[string]any{"statusCheckRollup": checks("SUCCESS"), "reviewDecision": "APPROVED", "mergeQueueEntry": map[string]any{"position": 1, "state": "AWAITING_CHECKS"}})
	f.wantWay(t, id, "pull done, pull_checks done, review done, queue runs, branch ahead, deployed ahead production")
	about(map[string]any{"state": "CLOSED", "mergeQueueEntry": nil})
	f.wantWay(t, id, "pull failed, pull_checks ahead, queue ahead, branch ahead, deployed ahead production")

	about(map[string]any{"state": "MERGED"})
	tip := f.commit(t, "a.txt")
	must(t, f.s.UpdateTaskCommitHashes(context.Background(), id, map[string]string{f.repo: tip}))
	f.wantWay(t, id, "pull done, branch done, deployed waits production")

	// A preview has no commit of the branch, and is nothing that the work gets to.
	later := f.commit(t, "b.txt")
	f.deploys = append([]map[string]any{
		{"commitOid": later, "environment": "production", "state": "IN_PROGRESS"},
		{"commitOid": strings.Repeat("a", 40), "environment": "preview", "state": "ACTIVE"},
	}, f.deploys...)
	f.wantWay(t, id, "pull done, branch done, deployed runs production")
	f.deploys[0]["state"] = "ACTIVE"
	f.wantWay(t, id, "pull done, branch done, deployed done production")
}

// A finished task goes on. What it has landed stays where it is, on the page and in the
// task, until the new work is accepted.
func TestTaskShipping_OfATaskThatGoesOn(t *testing.T) {
	t.Parallel()
	f, ctx := newShippingFixture(t, byTag), context.Background()
	start := testrepo.Tip(t, f.repo, "HEAD")
	first := f.commit(t, "a.txt")
	id := f.landed(t, start, first)
	git(t, f.repo, "tag", "v0.1.0", first)
	between := f.commit(t, "of-others.txt")

	must(t, f.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusInProgress))
	must(t, f.s.UpdateTaskWorktrees(ctx, id, map[string]string{f.repo: addWorktree(t, f.repo, "task/again")}, "task/again"))
	f.wantWay(t, id, "branch done, released done v0.1.0")
	if r := f.only(t); len(r.Releases) != 1 || r.Releases[0].Tasks != 1 || slices.ContainsFunc(r.Waiting, func(c shipping.Change) bool { return c.Task != nil }) {
		t.Errorf("while it goes on: %+v, waiting %+v", r.Releases, r.Waiting)
	}

	second := f.commit(t, "b.txt")
	must(t, f.s.UpdateTaskBaseCommitHashes(ctx, id, map[string]string{f.repo: between}))
	must(t, f.s.UpdateTaskCommitHashes(ctx, id, map[string]string{f.repo: second}))
	must(t, f.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusDone))
	f.wantWay(t, id, "branch done, released waits")
	if r := f.only(t); r.Releases[0].Tasks != 1 || r.Waiting[0].Task == nil || r.Waiting[0].Task.ID != id {
		t.Errorf("after both: %+v, waiting %+v", r.Releases, r.Waiting)
	}
}

func TestTaskShipping_OnThisComputer(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone})
	start := testrepo.Tip(t, f.repo, "HEAD")
	setIdentity(t, f.repo)
	commitFile(t, f.repo, "a.txt", "a")
	id := f.landed(t, start, testrepo.Tip(t, f.repo, "HEAD"))
	f.wantWay(t, id, "branch done")

	f.connect("")
	if ways := f.ways(t, id); len(ways) != 1 || ways[0].Problem != shipping.ProblemNotConnected {
		t.Errorf("without a connection: %+v", ways)
	}
}
