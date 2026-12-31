// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var tally = github.Repo{Owner: "octo", Name: "tally"}

// graph is a connection of octo to a GitHub that answers each query of the
// GraphQL API with the JSON text that answers has for its first field. The
// variables of the last query are in asked.
func graph(t *testing.T, answers map[string]string) (c *github.Connection, asked *map[string]any) {
	t.Helper()
	gh := githubtest.New(t)
	asked = new(map[string]any)
	gh.Graph(func(field, _ string, vars map[string]any) any {
		*asked = vars
		answer, ok := answers[field]
		if !ok {
			t.Errorf("GitHub was asked for %s", field)
		}
		var v any
		if err := json.Unmarshal([]byte(answer), &v, jsonopt.Read); err != nil {
			t.Errorf("the answer for %s: %v", field, err)
		}
		return v
	})
	return open(gh, gh.Connected("octo")), asked
}

const checksOf = `{"contexts": {"checkRunCountsByState": [%s], "statusContextCountsByState": [%s]}}`

func rollup(runs, statuses string) string { return fmt.Sprintf(checksOf, runs, statuses) }

func TestStateOfARepository(t *testing.T) {
	c, asked := graph(t, map[string]string{"viewer": `{"data": {
		"viewer": {"login": "octo"},
		"repository": {
			"autoMergeAllowed": true,
			"mergeQueue": null,
			"ref": {
				"refUpdateRule": null,
				"rules": {"nodes": [{"type": "DELETION"}, {"type": "PULL_REQUEST"}]},
				"target": {"history": {"nodes": [
					{"oid": "c3", "statusCheckRollup": ` + rollup(`{"state":"SUCCESS","count":3},{"state":"FAILURE","count":1},{"state":"SKIPPED","count":2}`, ``) + `},
					{"oid": "c2", "statusCheckRollup": ` + rollup(`{"state":"CANCELLED","count":2},{"state":"SUCCESS","count":1}`, ``) + `},
					{"oid": "c1", "statusCheckRollup": ` + rollup(`{"state":"SUCCESS","count":1}`, `{"state":"PENDING","count":1}`) + `},
					{"oid": "c0", "statusCheckRollup": null}
				]}}
			},
			"pullRequests": {"totalCount": 61, "nodes": [
				{"id": "PR_8", "number": 8, "title": "New logo", "url": "u8", "headRefName": "task/logo", "headRefOid": "h8", "state": "OPEN",
				 "updatedAt": "2026-12-25T10:00:00Z", "author": {"login": "octo"}, "mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN",
				 "reviewDecision": "APPROVED", "mergeQueueEntry": {"position": 1, "state": "AWAITING_CHECKS", "estimatedTimeToMerge": 360},
				 "statusCheckRollup": ` + rollup(`{"state":"SUCCESS","count":5}`, ``) + `},
				{"id": "PR_11", "number": 11, "title": "Faster search", "state": "OPEN", "author": null, "mergeable": "CONFLICTING", "mergeStateStatus": "DIRTY",
				 "isCrossRepository": true, "reviewDecision": null, "autoMergeRequest": {"enabledAt": "2026-12-25T10:00:00Z"},
				 "latestOpinionatedReviews": {"nodes": [{"state": "APPROVED", "author": {"login": "bob"}}, {"state": "CHANGES_REQUESTED", "author": {"login": "anna"}}]},
				 "reviewRequests": {"nodes": [{"requestedReviewer": {}}, {"requestedReviewer": {"login": "octo"}}]}}
			]},
			"deployments": {"nodes": [
				{"commitOid": "c1", "environment": "production", "latestEnvironment": "production", "state": "ACTIVE", "createdAt": "2026-12-25T09:00:00Z",
				 "latestStatus": {"environmentUrl": "https://example.com", "logUrl": "log"}},
				{"commitOid": "c2", "environment": "staging", "state": "WAITING", "createdAt": "2026-12-25T09:30:00Z", "latestStatus": null}
			]},
			"release": {"url": "https://example.com/v0.7.0"}
		},
		"asked": [
			{"id": "PR_8", "number": 8, "state": "OPEN", "reviews": {"nodes": [
				{"id": "R1", "state": "CHANGES_REQUESTED", "authorCanPushToRepository": true},
				{"id": "R2", "state": "COMMENTED", "body": "Why not a set?"},
				{"id": "R3", "state": "COMMENTED", "comments": {"nodes": [{"replyTo": {"id": "C1"}}]}},
				{"id": "R4", "state": "COMMENTED", "comments": {"nodes": [{"replyTo": null}]}},
				{"id": "R5", "state": "APPROVED", "body": "Nice"},
				{"id": "R6", "state": "APPROVED", "comments": {"nodes": [{"replyTo": null}]}},
				{"id": "R7", "state": "DISMISSED", "body": "No"}
			]}},
			{"id": "PR_3", "number": 3, "state": "MERGED", "headRefOid": "h3", "mergeCommit": {"oid": "c2"}},
			null
		]
	}}`})
	s, err := c.State(t.Context(), tally, "main", "v0.7.0", []string{"PR_8", "PR_3"})
	if err != nil {
		t.Fatal(err)
	}
	if got := (*asked)["ref"]; got != "refs/heads/main" {
		t.Errorf("asked for the branch %v", got)
	}
	if s.Login != "octo" || s.PullsTotal != 61 || s.Missing != nil {
		t.Errorf("login %q, %d pulls, missing %v", s.Login, s.PullsTotal, s.Missing)
	}
	if want := (github.Rules{Pull: true, Auto: true}); s.Rules != want {
		t.Errorf("rules = %+v, want %+v", s.Rules, want)
	}
	if want := []github.Commit{
		{Hash: "c3", Checks: github.Checks{State: github.CheckFailed, Passed: 3, Failed: 1}},
		{Hash: "c2", Checks: github.Checks{State: github.CheckNoResult, Passed: 1, NoResult: 2}},
		{Hash: "c1", Checks: github.Checks{State: github.CheckRunning, Passed: 1, Running: 1}},
		{Hash: "c0"},
	}; !reflect.DeepEqual(s.Commits, want) {
		t.Errorf("commits = %+v,\nwant %+v", s.Commits, want)
	}
	if want := []github.Pull{
		{
			ID: "PR_8", Number: 8, Title: "New logo", URL: "u8", Author: "octo", Branch: "task/logo", Head: "h8", State: github.PullOpen,
			Checks: github.Checks{State: github.CheckPassed, Passed: 5}, Review: github.ReviewApproved, Ready: true,
			Queue: &github.Place{Position: 1, Seconds: 360}, UpdatedAt: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC),
			Reviews: []github.ReviewMark{{ID: "R1", Known: true}, {ID: "R2"}, {ID: "R4"}, {ID: "R6"}},
		},
		{
			ID: "PR_11", Number: 11, Title: "Faster search", Author: "ghost", State: github.PullOpen, Fork: true, Conflict: true, Auto: true,
			Review: github.ReviewChanges, AskedBy: []string{"anna"}, WaitsForMe: true,
		},
		{ID: "PR_3", Number: 3, Author: "ghost", Head: "h3", State: github.PullMerged, Merged: "c2"},
	}; !reflect.DeepEqual(s.Pulls, want) {
		t.Errorf("pulls = %+v,\nwant %+v", s.Pulls, want)
	}
	if want := []github.Deployment{
		{Commit: "c1", Environment: "production", Active: true, URL: "https://example.com", At: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)},
		{Commit: "c2", Environment: "staging", Waits: true, At: time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)},
	}; !reflect.DeepEqual(s.Deployments, want) {
		t.Errorf("deployments = %+v,\nwant %+v", s.Deployments, want)
	}
	if s.Release == nil || s.Release.URL != "https://example.com/v0.7.0" {
		t.Errorf("release = %+v", s.Release)
	}
}

func TestStateWithoutAPermission(t *testing.T) {
	c, _ := graph(t, map[string]string{"viewer": `{
		"data": {"viewer": {"login": "octo"}, "repository": {"ref": {"refUpdateRule": {"requiredApprovingReviewCount": 0}}, "deployments": null}, "asked": []},
		"errors": [{"type": "FORBIDDEN", "path": ["repository", "deployments"], "message": "Resource not accessible by integration"}]
	}`})
	s, err := c.State(t.Context(), tally, "main", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.Missing, " ") != "deployments" || !s.Rules.Pull {
		t.Errorf("state = %+v", s)
	}
}

func TestStateOfARepositoryThatCannotBeSeen(t *testing.T) {
	for kind, want := range map[string]error{"NOT_FOUND": github.ErrNotFound, "FORBIDDEN": github.ErrForbidden, "RATE_LIMITED": github.ErrRateLimited} {
		c, _ := graph(t, map[string]string{"viewer": `{"data": {"repository": null},
			"errors": [{"type": "` + kind + `", "path": ["repository"], "message": "No."}]}`})
		if _, err := c.State(t.Context(), tally, "main", "", nil); !errors.Is(err, want) || github.Said(err) != "No." {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestChecksOfACommit(t *testing.T) {
	c, asked := graph(t, map[string]string{"repository": `{"data": {"repository": {"object": {"statusCheckRollup": {"contexts": {"nodes": [
		{"__typename": "CheckRun", "databaseId": 71, "name": "lint", "status": "COMPLETED", "conclusion": "SUCCESS", "checkSuite": {"workflowRun": {"databaseId": 7}}},
		{"__typename": "CheckRun", "databaseId": 72, "name": "deploy", "status": "COMPLETED", "conclusion": "SKIPPED", "checkSuite": {"workflowRun": {"databaseId": 7}}},
		{"__typename": "CheckRun", "databaseId": 73, "name": "e2e", "status": "IN_PROGRESS", "conclusion": null, "checkSuite": {"workflowRun": {"databaseId": 7}}},
		{"__typename": "StatusContext", "context": "ci/jenkins", "state": "ERROR", "description": "Build 9 broke", "targetUrl": "https://jenkins.example.com/9"},
		{"__typename": "CheckRun", "databaseId": 74, "name": "test", "status": "COMPLETED", "conclusion": "TIMED_OUT", "isRequired": true,
		 "startedAt": "2026-12-25T10:00:00Z", "completedAt": "2026-12-25T10:02:00Z", "checkSuite": {"workflowRun": {"databaseId": 7}}},
		{"__typename": "CheckRun", "databaseId": 75, "name": "scan", "status": "COMPLETED", "conclusion": "NEUTRAL", "title": "2 notes", "checkSuite": {"workflowRun": null}}
	]}}}}}}`})
	checks, err := c.Checks(t.Context(), tally, "c3", 12)
	if err != nil {
		t.Fatal(err)
	}
	if (*asked)["ofPull"] != true {
		t.Errorf("asked = %v", *asked)
	}
	ten := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if want := []github.Check{
		{Name: "ci/jenkins", State: github.CheckFailed, Text: "Build 9 broke", URL: "https://jenkins.example.com/9"},
		{ID: 74, Name: "test", State: github.CheckFailed, Required: true, StartedAt: ten, EndedAt: ten.Add(2 * time.Minute)},
		{ID: 73, Name: "e2e", State: github.CheckRunning},
		{ID: 71, Name: "lint", State: github.CheckPassed},
		{Name: "scan", State: github.CheckPassed, Text: "2 notes"},
	}; !reflect.DeepEqual(checks, want) {
		t.Errorf("checks = %+v,\nwant %+v", checks, want)
	}
}

func TestLogEndsWithTheError(t *testing.T) {
	gh := githubtest.New(t)
	line := func(text string) string { return "2026-12-25T10:00:00.1234567Z " + text + "\r\n" }
	gh.Handle("GET /api/v3/repos/octo/tally/actions/jobs/74/logs", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("\ufeff" + line("##[group]Run make test") + line("##[endgroup]") +
			strings.Repeat(line("ok  \tpackage 日本語"), 2000) +
			line("\x1b[31m--- FAIL: TestCode\x1b[0m") + line("    code_test.go:88: still works") + line("##[error]Process completed with exit code 1.") +
			line("Post job cleanup.")))
	})
	log, err := open(gh, gh.Connected("octo")).Log(t.Context(), tally, 74, 16<<10)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--- FAIL: TestCode\n    code_test.go:88: still works\nProcess completed with exit code 1."; !strings.HasSuffix(log, want) {
		t.Errorf("the log ends with %q", log[max(0, len(log)-200):])
	}
	if len(log) > 16<<10 || !strings.HasPrefix(log, "ok  \tpackage 日本語\n") {
		t.Errorf("%d bytes that begin with %q", len(log), log[:40])
	}
}

func TestWhatATagStarted(t *testing.T) {
	gh := githubtest.New(t)
	gh.Handle("GET /api/v3/repos/octo/tally/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("branch") != "v0.8.0" || q.Get("event") != "push" {
			t.Errorf("asked for %v", q)
		}
		_, _ = w.Write([]byte(`{"workflow_runs": [
			{"name": "Release", "status": "in_progress", "conclusion": null, "html_url": "u1", "created_at": "2026-12-25T10:00:00Z"},
			{"name": "Docs", "status": "completed", "conclusion": "failure", "html_url": "u2", "created_at": "2026-12-25T10:00:00Z"}]}`))
	})
	runs, err := open(gh, gh.Connected("octo")).RunsOf(t.Context(), tally, "v0.8.0")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if want := []github.Run{{Name: "Release", State: github.CheckRunning, URL: "u1", At: at}, {Name: "Docs", State: github.CheckFailed, URL: "u2", At: at}}; !reflect.DeepEqual(runs, want) {
		t.Errorf("runs = %+v", runs)
	}
}

func TestProposeOpensOrFindsAPullRequest(t *testing.T) {
	gh := githubtest.New(t)
	exists := false
	gh.Handle("POST /api/v3/repos/octo/tally/pulls", func(w http.ResponseWriter, r *http.Request) {
		if exists {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message": "Validation Failed"}`))
			return
		}
		var in map[string]any
		if err := json.UnmarshalRead(r.Body, &in, jsonopt.Read); err != nil {
			t.Error(err)
		}
		if in["head"] != "task/logo" || in["base"] != "main" || in["title"] != "New logo" || in["body"] != "Tested." || in["draft"] != true {
			t.Errorf("sent %v", in)
		}
		exists = true
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"node_id": "PR_8", "number": 8, "title": "New logo", "html_url": "u8", "user": {"login": "octo"}, "head": {"ref": "task/logo", "sha": "h8", "label": "octo:task/logo"}}`))
	})
	gh.Handle("GET /api/v3/repos/octo/tally/pulls", func(w http.ResponseWriter, _ *http.Request) {
		// GitHub gives all of them when it does not understand the filter.
		_, _ = w.Write([]byte(`[{"node_id": "PR_1", "number": 1, "head": {"label": "eve:task/logo"}}, {"node_id": "PR_8", "number": 8, "head": {"ref": "task/logo", "sha": "h8", "label": "octo:task/logo"}}]`))
	})
	c := open(gh, gh.Connected("octo"))
	for _, again := range []bool{false, true} {
		p, err := c.Propose(t.Context(), tally, github.Proposal{Branch: "task/logo", Onto: "main", Title: "New logo", Text: "Tested.", Draft: true})
		if err != nil || p.ID != "PR_8" || p.Number != 8 || p.Head != "h8" || p.State != github.PullOpen {
			t.Errorf("again %v: %+v, %v", again, p, err)
		}
	}
	if _, err := c.Propose(t.Context(), tally, github.Proposal{Branch: "task/other", Onto: "main", Title: "Other"}); !errors.Is(err, github.ErrRefused) {
		t.Errorf("a refusal without a pull request: %v", err)
	}
}

func TestMergeInEachWay(t *testing.T) {
	const allowed = `{"data": {"node": {"repository": {"viewerDefaultMergeMethod": "MERGE", "squashMergeAllowed": true, "rebaseMergeAllowed": true, "mergeCommitAllowed": false}}}}`
	for way, field := range map[github.MergeWay]string{
		github.MergeNow: "mergePullRequest", github.MergeWhenReady: "enablePullRequestAutoMerge", github.MergeQueued: "enqueuePullRequest",
	} {
		t.Run(string(way), func(t *testing.T) {
			c, asked := graph(t, map[string]string{"node": allowed, field: `{"data": {}}`})
			if err := c.Merge(t.Context(), "PR_8", "h8", way); err != nil {
				t.Fatal(err)
			}
			if (*asked)["id"] != "PR_8" || (*asked)["head"] != "h8" {
				t.Errorf("sent %v", *asked)
			}
			// The last way of the person is a merge commit, which is not allowed here.
			if how := (*asked)["how"]; way != github.MergeQueued && how != "SQUASH" {
				t.Errorf("merges with %v", how)
			}
		})
	}
	c, _ := graph(t, map[string]string{"node": allowed, "mergePullRequest": `{"data": null, "errors": [{"type": "UNPROCESSABLE", "path": ["mergePullRequest"], "message": "Head branch was modified."}]}`})
	if err := c.Merge(t.Context(), "PR_8", "h8", github.MergeNow); !errors.Is(err, github.ErrRefused) || github.Said(err) != "Head branch was modified." {
		t.Errorf("err = %v", err)
	}
}

func TestReviewsHaveTheirComments(t *testing.T) {
	c, _ := graph(t, map[string]string{"node": `{"data": {"node": {
		"reviews": {"nodes": [
			{"id": "R1", "state": "COMMENTED", "body": "", "author": {"login": "eve"}, "authorCanPushToRepository": false, "submittedAt": "2026-12-25T10:00:00Z"},
			{"id": "R2", "state": "CHANGES_REQUESTED", "body": "Two things.", "author": {"login": "anna"}, "authorCanPushToRepository": true, "submittedAt": "2026-12-25T11:00:00Z"},
			{"id": "R3", "state": "PENDING", "body": "not sent", "author": {"login": "octo"}, "authorCanPushToRepository": true},
			{"id": "R4", "state": "COMMENTED", "body": "", "author": {"login": "bob"}, "authorCanPushToRepository": true},
			{"id": "R5", "state": "DISMISSED", "body": "", "author": {"login": "bob"}, "authorCanPushToRepository": true, "submittedAt": "2026-12-25T12:00:00Z"}
		]},
		"reviewThreads": {"nodes": [
			{"id": "T1", "isResolved": false, "path": "a.go", "line": 7, "diffSide": "RIGHT", "comments": {"nodes": [
				{"body": "Why?", "url": "c1", "diffHunk": "@@ -5,2 +5,3 @@ func f() {\n \tone()\n+\ttwo()", "author": {"login": "anna"}, "pullRequestReview": {"id": "R2"}},
				{"body": "It is faster.", "url": "c4", "createdAt": "2026-12-25T12:00:00Z", "author": {"login": "octo"}, "pullRequestReview": {"id": "R4", "state": "COMMENTED"}},
				{"body": "not sent", "author": {"login": "octo"}, "pullRequestReview": {"id": "R3", "state": "PENDING"}}
			]}},
			{"id": "T2", "isResolved": true, "path": "b.go", "line": null, "diffSide": "LEFT", "comments": {"nodes": [{"body": "Typo", "url": "c2", "diffHunk": "@@ -1 +0,0 @@\n-colour of it", "pullRequestReview": {"id": "R2"}}]}},
			{"id": "T3", "isResolved": false, "path": "a.go", "line": 9, "comments": {"nodes": [{"body": "Run this", "url": "c3", "pullRequestReview": {"id": "R1"}}]}},
			{"id": "T4", "path": "a.go", "comments": {"nodes": []}},
			{"id": "T5", "path": "a.go", "line": 3, "comments": {"nodes": [{"body": "Rename it", "url": "c5", "pullRequestReview": {"id": "R5", "state": "DISMISSED"}}]}}
		]},
		"comments": {"nodes": [
			{"body": "Nice work", "url": "i1", "createdAt": "2026-12-25T09:00:00Z", "author": {"login": "eve"}},
			{"body": "Buy this", "url": "i2", "createdAt": "2026-12-25T09:30:00Z", "isMinimized": true, "author": {"login": "spam"}},
			{"body": "Coverage 91 %", "url": "i3", "createdAt": "2026-12-25T10:30:00Z"}
		]}
	}}}`, "addPullRequestReviewThreadReply": `{"data": {}}`})
	said, err := c.Discussion(t.Context(), "PR_8")
	if err != nil {
		t.Fatal(err)
	}
	reviews := said.Reviews
	ten := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if want := []github.Review{
		{ID: "R1", Author: "eve", At: ten, Comments: []github.ReviewComment{{Thread: "T3", Path: "a.go", Line: 9, Text: "Run this", URL: "c3", Replies: []github.PullComment{}}}},
		{ID: "R2", Author: "anna", Known: true, Changes: true, Text: "Two things.", At: ten.Add(time.Hour), Comments: []github.ReviewComment{
			{Thread: "T1", Path: "a.go", Line: 7, Code: "\ttwo()", Text: "Why?", URL: "c1", Replies: []github.PullComment{{Author: "octo", Text: "It is faster.", URL: "c4", At: ten.Add(2 * time.Hour)}}},
			{Thread: "T2", Resolved: true, Path: "b.go", Removed: true, Code: "colour of it", Text: "Typo", URL: "c2", Replies: []github.PullComment{}},
		}},
		{ID: "R5", Author: "bob", Known: true, At: ten.Add(2 * time.Hour), Comments: []github.ReviewComment{{Thread: "T5", Path: "a.go", Line: 3, Text: "Rename it", URL: "c5", Replies: []github.PullComment{}}}},
	}; !reflect.DeepEqual(reviews, want) {
		t.Errorf("reviews = %+v,\nwant %+v", reviews, want)
	}
	if want := []github.PullComment{
		{Author: "eve", Text: "Nice work", URL: "i1", At: ten.Add(-time.Hour)}, {Author: "ghost", Text: "Coverage 91 %", URL: "i3", At: ten.Add(30 * time.Minute)},
	}; !reflect.DeepEqual(said.Comments, want) {
		t.Errorf("comments = %+v,\nwant %+v", said.Comments, want)
	}
	if err := c.Answer(t.Context(), "T1", "Because of the lock."); err != nil {
		t.Errorf("Answer: %v", err)
	}
}

func TestALimitSaysWhenToAskAgain(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	gh.Refuse("/api/graphql", func(w http.ResponseWriter, _ *http.Request) {
		// The limit on many requests at once leaves some of the hour.
		w.Header().Set("X-RateLimit-Remaining", "4000")
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message": "You have exceeded a secondary rate limit"}`))
	})
	_, err := c.State(t.Context(), tally, "main", "", nil)
	limit, ok := errors.AsType[*github.APIError](err)
	if !ok || !errors.Is(err, github.ErrRateLimited) || errors.Is(err, github.ErrForbidden) {
		t.Fatalf("err = %v", err)
	}
	if wait := time.Until(limit.Again); wait < 50*time.Second || wait > 70*time.Second {
		t.Errorf("asks again in %v", wait)
	}
}

func TestTheButtonFollowsTheRulesOfTheBranch(t *testing.T) {
	open := github.Pull{State: github.PullOpen}
	ready := github.Pull{State: github.PullOpen, Ready: true}
	queue, auto := github.Rules{Queue: true}, github.Rules{Auto: true}
	both := github.Rules{Queue: true, Auto: true}
	for i, c := range []struct {
		rules github.Rules
		pull  github.Pull
		want  github.MergeWay
	}{
		{github.Rules{}, ready, github.MergeNow},
		{github.Rules{}, open, ""},
		{auto, ready, github.MergeNow},
		{auto, open, github.MergeWhenReady},
		{queue, ready, github.MergeQueued},
		{queue, open, github.MergeQueued},
		{both, open, github.MergeWhenReady}, // GitHub puts it into the queue then
		{both, github.Pull{State: github.PullOpen, Ready: true, Draft: true}, ""},
		{both, github.Pull{State: github.PullOpen, Conflict: true}, ""},
		{both, github.Pull{State: github.PullOpen, Auto: true}, ""},
		{both, github.Pull{State: github.PullOpen, Queue: &github.Place{Position: 1}}, ""},
		{auto, github.Pull{State: github.PullMerged, Ready: true}, ""},
	} {
		if got := c.rules.WayToMerge(c.pull); got != c.want {
			t.Errorf("%d: %q, want %q", i, got, c.want)
		}
	}
}
