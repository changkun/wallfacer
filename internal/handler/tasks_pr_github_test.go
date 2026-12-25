// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// taskPull is an open pull request in the answers of the server.
type taskPull struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Author  string `json:"author"`
	Draft   bool   `json:"draft"`
	HTMLURL string `json:"html_url"`
}

// openPull is GitHub's answer to a list of the open pull requests of a branch.
const openPull = `[{"number":7,"title":"Parser","state":"open","html_url":"https://github.com/o/r/pull/7","user":{"login":"me"},"head":{"label":"o:task/parser"}}]`

// taskPRFixture is a handler connected to a fake GitHub, and a task whose
// branch belongs to the repository o/r there.
type taskPRFixture struct {
	*api
	id uuid.UUID

	gh        *githubtest.Server
	connected *github.Connection

	routes map[string]http.HandlerFunc // GitHub's answers, by method and path
	seen   []string                    // method and path of each request GitHub received
	sent   map[string]any              // last request body GitHub received
}

func newTaskPRFixture(t *testing.T, routes map[string]http.HandlerFunc) *taskPRFixture {
	t.Helper()
	f := &taskPRFixture{gh: githubtest.New(t), routes: routes}
	f.gh.Handle("/api/v3/", func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v3")
		f.seen = append(f.seen, key)
		if r.Method == http.MethodPost {
			f.sent = map[string]any{}
			if err := json.UnmarshalRead(r.Body, &f.sent, jsonopt.Read); err != nil {
				t.Errorf("%s: body: %v", key, err)
			}
		}
		fn, ok := f.routes[key]
		if !ok {
			t.Errorf("GitHub received an unexpected request: %s", key)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		fn(w, r)
	})
	f.api = newAPI(t)
	f.connected = f.connection(f.gh.Connected("me"))
	f.h.SetGitHub(f.connected)

	repo := f.clone(t, "o/r")
	f.id = f.seed(t, store.TaskStatusWaiting, "")
	ctx := context.Background()
	must(t, f.s.UpdateTaskWorktrees(ctx, f.id, map[string]string{repo: repo}, "task/parser"))
	must(t, f.s.UpdateTaskCommitMessage(ctx, f.id, "parser: read numbers"))
	return f
}

func (f *taskPRFixture) connection(kept *githubtest.Kept) *github.Connection {
	return github.NewConnection(func() github.App { return f.gh.App }, kept)
}

// clone returns a repository that comes from the fake GitHub.
func (f *taskPRFixture) clone(t *testing.T, name string) string {
	t.Helper()
	repo := newRepo(t)
	git(t, repo, "remote", "add", "origin", f.gh.URL+"/"+name+".git")
	return repo
}

// reply answers with a status code and a JSON body.
func reply(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func TestTaskPR_StatusReturnsTheOpenPull(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"GET /repos/o/r/pulls": func(w http.ResponseWriter, r *http.Request) {
			if got := r.URL.Query().Get("head"); got != "o:task/parser" {
				t.Errorf("head filter = %q, want the task's branch", got)
			}
			_, _ = w.Write([]byte(openPull))
		},
	})
	rec := f.get(f.id, "/pr")
	wantReply(t, rec, http.StatusOK, "")
	got := decode[struct {
		Repository     string    `json:"repository"`
		BranchOnGitHub bool      `json:"branch_on_github"`
		PullRequest    *taskPull `json:"pull_request"`
	}](t, rec)
	if got.Repository != "o/r" || !got.BranchOnGitHub {
		t.Errorf("answer = %+v, want a branch in o/r", got)
	}
	want := taskPull{Number: 7, Title: "Parser", State: "open", Author: "me", HTMLURL: "https://github.com/o/r/pull/7"}
	if got.PullRequest == nil || *got.PullRequest != want {
		t.Errorf("pull_request = %+v, want %+v", got.PullRequest, want)
	}
}

// A branch without a pull request is a normal answer, not an error. It says
// whether one can be opened, for which the branch has to be on GitHub.
func TestTaskPR_StatusWithoutPull(t *testing.T) {
	t.Parallel()
	const branch = "GET /repos/o/r/branches/task/parser"
	f := newTaskPRFixture(t, nil)
	for status, want := range map[int]string{
		http.StatusOK:       `{"repository":"o/r","branch":"task/parser","branch_on_github":true,"pull_request":null}`,
		http.StatusNotFound: `{"repository":"o/r","branch":"task/parser","branch_on_github":false,"pull_request":null}`,
	} {
		f.routes = map[string]http.HandlerFunc{"GET /repos/o/r/pulls": reply(http.StatusOK, `[]`), branch: reply(status, `{}`)}
		wantReply(t, f.get(f.id, "/pr"), http.StatusOK, want)
	}
	f.routes[branch] = reply(http.StatusInternalServerError, `{}`)
	wantReply(t, f.get(f.id, "/pr"), http.StatusBadGateway, `"github_unavailable"`)
}

// A pull request for a branch that GitHub does not have is refused with that
// reason. Another reason of GitHub stays what it is.
func TestTaskPR_CreateNeedsThePushedBranch(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	for status, want := range map[int]string{
		http.StatusNotFound:            `"task_branch_not_pushed"`,
		http.StatusOK:                  `"github_refused"`,
		http.StatusInternalServerError: `"github_refused"`,
	} {
		f.routes = map[string]http.HandlerFunc{
			"POST /repos/o/r/pulls":               reply(http.StatusUnprocessableEntity, `{"message":"Validation Failed"}`),
			"GET /repos/o/r/pulls":                reply(http.StatusOK, `[]`),
			"GET /repos/o/r/branches/task/parser": reply(status, `{}`),
		}
		rec := f.post(f.id, "/pr", "")
		wantReply(t, rec, http.StatusConflict, want)
		if status == http.StatusNotFound {
			wantReply(t, rec, http.StatusConflict, `"branch":"task/parser"`)
		}
	}
}

// Where there can be no pull request, the answer names no repository, and
// GitHub is not asked. The person needs no connection to learn that.
func TestTaskPR_StatusWhereThereCanBeNone(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	f.h.SetGitHub(f.connection(&githubtest.Kept{}))
	fresh := f.seed(t, store.TaskStatusBacklog, "")
	elsewhere := f.onBranch(t, newRepo(t), "task/x")
	noBranch := f.onBranch(t, f.clone(t, "o/r"), "")
	for _, id := range []uuid.UUID{fresh, elsewhere, noBranch} {
		wantReply(t, f.get(id, "/pr"), http.StatusOK, `{"repository":"","branch":"","branch_on_github":false,"pull_request":null}`)
	}
	f.h.SetGitHub(nil)
	wantReply(t, f.get(f.id, "/pr"), http.StatusOK, `{"repository":"","branch":"","branch_on_github":false,"pull_request":null}`)
}

func TestTaskPR_CreateFillsMissingFieldsFromTheTask(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, request, taskTitle string
		title, body              string
		draft                    bool
	}{
		{"empty request uses the prompt and commit message", "", "", "add a parser", "parser: read numbers", false},
		{"task title wins over the prompt", "", "Number parser", "Number parser", "parser: read numbers", false},
		{"request wins over the task", `{"title":" Mine ","body":"Why","draft":true}`, "Number parser", "Mine", "Why", true},
	}
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"POST /repos/o/r/pulls": reply(http.StatusCreated, `{"number":9,"title":"x","state":"open"}`),
	})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.taskTitle != "" {
				must(t, f.s.UpdateTaskTitle(context.Background(), f.id, tc.taskTitle))
			}
			rec := f.post(f.id, "/pr", tc.request)
			wantReply(t, rec, http.StatusOK, `"number":9`)
			want := map[string]any{
				"title": tc.title, "body": tc.body, "draft": tc.draft, "head": "task/parser", "base": "main",
			}
			for k, v := range want {
				if f.sent[k] != v {
					t.Errorf("%s sent to GitHub = %v, want %v", k, f.sent[k], v)
				}
			}
		})
	}
}

// A request that cannot be read creates nothing.
func TestTaskPR_CreateRefusesABrokenBody(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	for _, body := range []string{"{", `{"draft":"yes"}`} {
		wantReply(t, f.post(f.id, "/pr", body), http.StatusBadRequest, `"code":"invalid_body"`)
	}
}

func TestTaskPR_CommentGoesToTheOpenPull(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"GET /repos/o/r/pulls":              reply(http.StatusOK, openPull),
		"POST /repos/o/r/issues/7/comments": reply(http.StatusCreated, `{"html_url":"https://github.com/o/r/pull/7#issuecomment-1"}`),
	})
	rec := f.post(f.id, "/pr/comment", `{"body":"ready"}`)
	wantReply(t, rec, http.StatusOK, `{"html_url":"https://github.com/o/r/pull/7#issuecomment-1"}`)
	if f.sent["body"] != "ready" {
		t.Errorf("comment sent to GitHub = %v, want ready", f.sent["body"])
	}
}

func TestTaskPR_CommentRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, request string
		routes        map[string]http.HandlerFunc
		code          int
		text          string
	}{
		{"malformed body", `{`, nil, http.StatusBadRequest, `"invalid_body"`},
		{"blank comment", `{"body":"  "}`, nil, http.StatusBadRequest, `"github_comment_empty"`},
		{
			"no pull request yet", `{"body":"x"}`,
			map[string]http.HandlerFunc{"GET /repos/o/r/pulls": reply(http.StatusOK, `[]`)},
			http.StatusConflict, `"task_no_pull_request"`,
		},
		{
			"comment rejected", `{"body":"x"}`,
			map[string]http.HandlerFunc{
				"GET /repos/o/r/pulls":              reply(http.StatusOK, openPull),
				"POST /repos/o/r/issues/7/comments": reply(http.StatusNotFound, `{}`),
			},
			http.StatusNotFound, `"github_not_found"`,
		},
	}
	f := newTaskPRFixture(t, nil)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.routes = tc.routes
			wantReply(t, f.post(f.id, "/pr/comment", tc.request), tc.code, tc.text)
		})
	}
}

// The pull request routes need a known task and a connected account, and the ones
// that change something a GitHub branch. They ask GitHub for nothing otherwise.
func TestTaskPR_Preconditions(t *testing.T) {
	t.Parallel()
	endpoints := []struct {
		name, method, path, body string
	}{
		{"status", http.MethodGet, "/pr", ""},
		{"create", http.MethodPost, "/pr", ""},
		{"comment", http.MethodPost, "/pr/comment", `{"body":"x"}`},
	}
	f := newTaskPRFixture(t, nil)
	for _, ep := range endpoints {
		t.Run(ep.name, func(t *testing.T) {
			f.h.SetGitHub(f.connected)
			call := func(id uuid.UUID) *httptest.ResponseRecorder {
				return f.do(ep.method, taskPath(id)+ep.path, ep.body)
			}
			wantReply(t, call(uuid.New()), http.StatusNotFound, `"task_not_found"`)
			f.h.SetGitHub(f.connection(&githubtest.Kept{}))
			wantReply(t, call(f.id), http.StatusUnauthorized, `"github_not_connected"`)

			if ep.method == http.MethodPost {
				wantReply(t, call(f.seed(t, store.TaskStatusWaiting, "")), http.StatusConflict, `"task_not_on_github"`)
				f.h.SetGitHub(nil)
				wantReply(t, call(f.id), http.StatusServiceUnavailable, `"github_not_set_up"`)
			}

			if len(f.seen) != 0 {
				t.Errorf("GitHub received %v, want nothing", f.seen)
			}
		})
	}
}

// Before the first connection there may be no app either. The console offers the
// settings for both.
func TestTaskPR_WithoutAnApp(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	app := f.gh.App
	app.ClientID = ""
	f.h.SetGitHub(github.NewConnection(func() github.App { return app }, &githubtest.Kept{}))
	wantReply(t, f.get(f.id, "/pr"), http.StatusConflict, `"github_no_app"`)
	if got := f.pulls(t); len(got) != 0 {
		t.Errorf("pulls = %v, want none", got)
	}
}

// A GitHub failure keeps its meaning on the way to the browser.
func TestTaskPR_GitHubErrorsKeepTheirMeaning(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		github    int
		remaining string
		code      int
		text      string
	}{
		{"expired token", http.StatusUnauthorized, "", http.StatusUnauthorized, `"github_connection_ended"`},
		{"too many requests", http.StatusTooManyRequests, "", http.StatusTooManyRequests, `"github_rate_limit"`},
		{"budget used up", http.StatusForbidden, "0", http.StatusTooManyRequests, `"github_rate_limit"`},
		{"outside the organization", http.StatusForbidden, "10", http.StatusForbidden, `"github_forbidden"`},
		{"unknown repository", http.StatusNotFound, "", http.StatusNotFound, `"github_not_found"`},
		{"nothing to propose", http.StatusUnprocessableEntity, "", http.StatusConflict, `"github_refused"`},
		{"GitHub is down", http.StatusInternalServerError, "", http.StatusBadGateway, `"github_unavailable"`},
	}
	f := newTaskPRFixture(t, nil)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fail := func(w http.ResponseWriter, _ *http.Request) {
				if tc.remaining != "" {
					w.Header().Set("X-RateLimit-Remaining", tc.remaining)
				}
				w.WriteHeader(tc.github)
			}
			f.routes = map[string]http.HandlerFunc{"GET /repos/o/r/pulls": fail, "POST /repos/o/r/pulls": fail}
			wantReply(t, f.get(f.id, "/pr"), tc.code, tc.text)
			if tc.github == http.StatusNotFound {
				wantReply(t, f.post(f.id, "/pr", ""), tc.code, tc.text)
				wantReply(t, f.post(f.id, "/pr/comment", `{"body":"x"}`), tc.code, tc.text)
			}
		})
	}
}

// A task with several repositories always means the same one: the first of them,
// by path, that is on GitHub.
func TestTaskPR_ChoosesTheFirstRepositoryOnGitHub(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	folders := map[string]string{}
	for _, name := range []string{"o/one", "o/two", "o/three"} {
		folders[f.clone(t, name)] = name
	}
	elsewhere := newRepo(t)
	git(t, elsewhere, "remote", "add", "origin", "https://gitlab.com/o/r.git")
	worktrees := map[string]string{elsewhere: elsewhere}
	for folder := range folders {
		worktrees[folder] = folder
	}
	id := f.seed(t, store.TaskStatusWaiting, "")
	must(t, f.s.UpdateTaskWorktrees(t.Context(), id, worktrees, "task/parser"))
	want := folders[slices.Min(slices.Collect(maps.Keys(folders)))]
	f.routes = map[string]http.HandlerFunc{"GET /repos/" + want + "/pulls": reply(http.StatusOK, openPull)}
	for range 5 {
		wantReply(t, f.get(id, "/pr"), http.StatusOK, `"repository":"`+want+`"`)
	}
}

// Requests that name a repository and a branch need no task.
func TestGitHubRequests_ForAnyRepository(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"POST /repos/a/b/pulls":              reply(http.StatusCreated, `{"number":7,"title":"T","html_url":"u7","user":{"login":"me"}}`),
		"POST /repos/a/b/issues/42/comments": reply(http.StatusCreated, `{"html_url":"u42"}`),
	})
	wantReply(t, f.do(http.MethodPost, "/api/github/pulls", `{"repo":"a/b","base":"main","head":"x","title":"T","body":"B"}`), http.StatusOK, `"number":7`)
	if f.sent["head"] != "x" || f.sent["base"] != "main" || f.sent["body"] != "B" {
		t.Errorf("sent %v", f.sent)
	}
	wantReply(t, f.do(http.MethodPost, "/api/github/comments", `{"repo":"a/b","number":42,"body":"hi"}`), http.StatusOK, `"html_url":"u42"`)
	if f.sent["body"] != "hi" {
		t.Errorf("sent %v", f.sent)
	}
	f.h.SetGitHub(f.connection(&githubtest.Kept{}))
	wantReply(t, f.do(http.MethodPost, "/api/github/comments", `{"repo":"a/b","number":42,"body":"hi"}`), http.StatusUnauthorized, `"github_not_connected"`)
}
