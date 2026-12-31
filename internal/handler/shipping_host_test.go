// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
)

// data is an answer of the GraphQL API.
func data(field string, value any) any { return map[string]any{"data": map[string]any{field: value}} }

func TestShippingChecks_WithTheLogOfOne(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.answers = map[string]any{"repository": data("repository", map[string]any{"object": map[string]any{"statusCheckRollup": map[string]any{"contexts": map[string]any{"nodes": []map[string]any{
		{"__typename": "CheckRun", "databaseId": 41, "name": "lint", "status": "COMPLETED", "conclusion": "SUCCESS", "checkSuite": map[string]any{"workflowRun": map[string]any{}}},
		{"__typename": "CheckRun", "databaseId": 42, "name": "test", "status": "COMPLETED", "conclusion": "FAILURE", "checkSuite": map[string]any{"workflowRun": map[string]any{}}, "isRequired": true},
	}}}}})}
	rec := f.do(http.MethodGet, "/shipping/checks?folder="+queryEscape(f.repo)+"&commit=c1&pull=7", "")
	wantReply(t, rec, http.StatusOK, "")
	checks := decode[struct {
		Checks []github.Check `json:"checks"`
	}](t, rec).Checks
	if len(checks) != 2 || checks[0].Name != "test" || checks[0].ID != 42 || !checks[0].Required || checks[1].State != github.CheckPassed {
		t.Errorf("checks = %+v", checks)
	}
	if v := f.sent[0]; v["commit"] != "c1" || v["pull"] != 7.0 || v["ofPull"] != true {
		t.Errorf("GitHub was asked for %v", v)
	}

	f.gh.Handle("GET /api/v3/repos/o/r/actions/jobs/42/logs", reply(http.StatusOK, "2026-01-02T03:04:05.6Z --- FAIL: TestSum\n2026-01-02T03:04:06.7Z ##[error]Process completed with exit code 1.\n"))
	wantReply(t, f.do(http.MethodGet, "/shipping/checks/42/log?folder="+queryEscape(f.repo), ""), http.StatusOK, `{"log":"--- FAIL: TestSum\nProcess completed with exit code 1."}`)
	wantReply(t, f.do(http.MethodGet, "/shipping/checks/43/log?folder="+queryEscape(f.repo), ""), http.StatusNotFound, "github_not_found")

	f.gh.Handle("POST /api/v3/repos/o/r/actions/jobs/42/rerun", reply(http.StatusCreated, "{}"))
	f.gh.Handle("POST /api/v3/repos/o/r/actions/jobs/41/rerun", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "4000")
		reply(http.StatusForbidden, `{"message":"This workflow run is a month old"}`)(w, r)
	})
	body := toJSON(t, map[string]string{"folder": f.repo})
	wantReply(t, f.do(http.MethodPost, "/shipping/checks/42/rerun", body), http.StatusAccepted, "ok")
	rec = f.do(http.MethodPost, "/shipping/checks/41/rerun", body)
	wantReply(t, rec, http.StatusConflict, "check_not_run_again")
	wantReply(t, rec, http.StatusConflict, "a month old")
	wantReply(t, f.do(http.MethodPost, "/shipping/checks/x/rerun", body), http.StatusBadRequest, "check_not_named")
}

func TestReleaseRuns_AreWhatTheTagStarted(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.gh.Handle("GET /api/v3/repos/o/r/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("branch"); got != "v1.0.0" {
			t.Errorf("asked for the runs of %q", got)
		}
		_, _ = w.Write([]byte(`{"workflow_runs":[{"name":"Release","status":"in_progress","html_url":"https://x/1"}]}`))
	})
	wantReply(t, f.do(http.MethodGet, "/shipping/runs?tag=v1.0.0&folder="+queryEscape(f.repo), ""), http.StatusOK, `"name":"Release","state":"running","url":"https://x/1"`)
}

func TestMergePull_InTheWayThatTheButtonSaid(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.pulls = []map[string]any{{"id": "PR_8", "number": 8, "state": "OPEN", "headRefName": "x", "headRefOid": "h8", "mergeStateStatus": "CLEAN"}}
	if got := f.page(t).Others[0].Pull.Merge; got != github.MergeNow {
		t.Errorf("the button does %q", got)
	}
	f.answers = map[string]any{
		"node":             data("node", map[string]any{"repository": map[string]any{"squashMergeAllowed": true}}),
		"mergePullRequest": data("mergePullRequest", map[string]any{}),
	}
	merge := func(number int, head string) *requestOutcome {
		rec := f.do(http.MethodPost, "/shipping/merge", toJSON(t, map[string]any{"folder": f.repo, "number": number, "head": head, "way": "now"}))
		return &requestOutcome{rec.Code, rec.Body.String()}
	}
	asked := f.asked
	if got := merge(8, "h8"); got.code != http.StatusOK {
		t.Errorf("answer = %+v", got)
	}
	if v := f.sent[len(f.sent)-1]; v["id"] != "PR_8" || v["head"] != "h8" || v["how"] != "SQUASH" {
		t.Errorf("GitHub was sent %v", v)
	}
	if f.page(t); f.asked != asked+1 {
		t.Errorf("GitHub was asked %d times for the state after the merge", f.asked-asked)
	}

	f.answers["mergePullRequest"] = map[string]any{"errors": []map[string]any{{"type": "UNPROCESSABLE", "message": "Head branch was modified."}}}
	if got := merge(8, "old"); got.code != http.StatusConflict || !strings.Contains(got.body, "pull_request_not_merged") || !strings.Contains(got.body, "Head branch was modified.") {
		t.Errorf("a newer commit: %+v", got)
	}
	if got := merge(9, "h9"); got.code != http.StatusNotFound || !strings.Contains(got.body, "pull_request_not_open") {
		t.Errorf("a pull request that is not open: %+v", got)
	}
	f.connect("")
	if got := merge(8, "h8"); got.code != http.StatusUnauthorized || !strings.Contains(got.body, "github_not_connected") {
		t.Errorf("without a connection: %+v", got)
	}
}

type requestOutcome struct {
	code int
	body string
}

func TestShippingHost_ARepositoryThatIsNotThere(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, newRepo(t))
	folder := queryEscape(a.folders(t)[0])
	wantReply(t, a.do(http.MethodGet, "/shipping/checks?commit=x&folder="+folder, ""), http.StatusServiceUnavailable, "github_not_set_up")
	a.app.SetGitHub(github.NewConnection(func() github.App { return github.Public }, nil))
	wantReply(t, a.do(http.MethodGet, "/shipping/checks?commit=x&folder="+folder, ""), http.StatusConflict, "repository_not_on_github")
	wantReply(t, a.do(http.MethodGet, "/shipping/runs?tag=v1&folder=%2Felsewhere", ""), http.StatusBadRequest, "git_folder_not_in_workspace")
}

func TestShippingReviews_AreReadAndAnswered(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.pulls = []map[string]any{{"id": "PR_8", "number": 8, "state": "OPEN", "headRefName": "task/x"}}
	f.answers = map[string]any{"node": data("node", map[string]any{
		"reviews": map[string]any{"nodes": []map[string]any{{"id": "R1", "state": "CHANGES_REQUESTED", "body": "Two things", "author": map[string]any{"login": "anna"}}}},
		"reviewThreads": map[string]any{"nodes": []map[string]any{{"id": "T1", "path": "a.go", "line": 7, "comments": map[string]any{
			"nodes": []map[string]any{{"body": "Use a map", "pullRequestReview": map[string]any{"id": "R1"}}, {"body": "It is one"}},
		}}}},
		"comments": map[string]any{"nodes": []map[string]any{{"body": "When is it out?", "author": map[string]any{"login": "cleo"}}}},
	})}
	rec := f.do(http.MethodGet, "/shipping/reviews?number=8&folder="+queryEscape(f.repo), "")
	wantReply(t, rec, http.StatusOK, "")
	said := decode[struct {
		Reviews  []github.Review      `json:"reviews"`
		Comments []github.PullComment `json:"comments"`
	}](t, rec)
	reviews := said.Reviews
	if len(reviews) != 1 || reviews[0].Author != "anna" || !reviews[0].Changes || len(reviews[0].Comments) != 1 || reviews[0].Comments[0].Thread != "T1" || reviews[0].Comments[0].Line != 7 {
		t.Errorf("reviews = %+v", reviews)
	} else if replies := reviews[0].Comments[0].Replies; len(replies) != 1 || replies[0].Text != "It is one" {
		t.Errorf("replies = %+v", replies)
	}
	if len(said.Comments) != 1 || said.Comments[0].Author != "cleo" || said.Comments[0].Text != "When is it out?" {
		t.Errorf("comments = %+v", said.Comments)
	}
	wantReply(t, f.do(http.MethodGet, "/shipping/reviews?number=9&folder="+queryEscape(f.repo), ""), http.StatusNotFound, "pull_request_not_open")

	answer := func(thread, text string, status int, want string) {
		t.Helper()
		wantReply(t, f.do(http.MethodPost, "/shipping/reviews/answer", toJSON(t, map[string]any{"folder": f.repo, "number": 8, "thread": thread, "text": text})), status, want)
	}
	f.answers["addPullRequestReviewThreadReply"] = data("addPullRequestReviewThreadReply", map[string]any{})
	answer("T1", "Done", http.StatusCreated, "ok")
	if v := f.sent[len(f.sent)-1]; v["thread"] != "T1" || v["text"] != "Done" {
		t.Errorf("GitHub got %v", v)
	}
	var below string
	f.gh.Handle("POST /api/v3/repos/o/r/issues/8/comments", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		must(t, err)
		below = string(body)
		reply(http.StatusCreated, `{"html_url":"https://x/c"}`)(w, r)
	})
	answer("", "All of it is done", http.StatusCreated, "ok")
	if !strings.Contains(below, "All of it is done") {
		t.Errorf("GitHub got %s", below)
	}
	answer("T1", " ", http.StatusBadRequest, "review_answer_empty")
}
