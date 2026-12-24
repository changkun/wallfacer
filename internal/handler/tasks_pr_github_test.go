// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// openPull is GitHub's answer to a list of the open pull requests of a branch.
const openPull = `[{"number":7,"title":"Parser","state":"open","html_url":"https://github.com/o/r/pull/7","user":{"login":"me"}}]`

// taskPRFixture is a handler connected to a fake GitHub, and a task whose
// branch belongs to the GitHub repository o/r.
type taskPRFixture struct {
	h  *Handler
	s  *store.Store
	id uuid.UUID

	routes map[string]http.HandlerFunc // GitHub's answers, by method and path
	seen   []string                    // method and path of each request GitHub received
	sent   map[string]any              // last request body GitHub received
}

func newTaskPRFixture(t *testing.T, routes map[string]http.HandlerFunc) *taskPRFixture {
	t.Helper()
	f := &taskPRFixture{routes: routes}
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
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
	}))
	t.Cleanup(gh.Close)

	h, s, _ := newStubHandler(t, newStubRunner())
	h.github = githubHandlerWithMock(t, gh).github

	repo := gitRepoWithOrigin(t, "https://github.com/o/r.git")
	id := seedTaskIn(t, s, store.TaskStatusWaiting, "")
	ctx := context.Background()
	if err := s.UpdateTaskWorktrees(ctx, id, map[string]string{repo: repo}, "task/parser"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskCommitMessage(ctx, id, "parser: read numbers"); err != nil {
		t.Fatal(err)
	}
	f.h, f.s, f.id = h, s, id
	return f
}

// reply answers with a status code and a JSON body.
func reply(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func TestTaskPR_StatusReturnsTheOpenPull(t *testing.T) {
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"GET /repos/o/r/pulls": func(w http.ResponseWriter, r *http.Request) {
			if got := r.URL.Query().Get("head"); got != "o:task/parser" {
				t.Errorf("head filter = %q, want the task's branch", got)
			}
			_, _ = w.Write([]byte(openPull))
		},
	})
	rec := serve(idCall(f.h.TaskPRStatus, f.id), http.MethodGet, "/", "", "")
	wantReply(t, rec, http.StatusOK, "")
	got := decodeReply[struct {
		PullRequest *github.PullRequest `json:"pull_request"`
	}](t, rec)
	if got.PullRequest == nil || got.PullRequest.Number != 7 {
		t.Errorf("pull_request = %+v, want number 7", got.PullRequest)
	}
}

// A branch without a pull request is a normal answer, not an error.
func TestTaskPR_StatusWithoutPullIsNull(t *testing.T) {
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{"GET /repos/o/r/pulls": reply(http.StatusOK, `[]`)})
	rec := serve(idCall(f.h.TaskPRStatus, f.id), http.MethodGet, "/", "", "")
	wantReply(t, rec, http.StatusOK, `"pull_request":null`)
}

func TestTaskPR_CreateFillsMissingFieldsFromTheTask(t *testing.T) {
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
				if err := f.s.UpdateTaskTitle(context.Background(), f.id, tc.taskTitle); err != nil {
					t.Fatal(err)
				}
			}
			rec := serve(idCall(f.h.CreateTaskPR, f.id), http.MethodPost, "/", tc.request, "")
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

func TestTaskPR_CommentGoesToTheOpenPull(t *testing.T) {
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"GET /repos/o/r/pulls":              reply(http.StatusOK, openPull),
		"POST /repos/o/r/issues/7/comments": reply(http.StatusCreated, `{"body":"ready","user":{"login":"me"}}`),
	})
	rec := serve(idCall(f.h.TaskPRComment, f.id), http.MethodPost, "/", `{"body":"ready"}`, "")
	wantReply(t, rec, http.StatusOK, `"body":"ready"`)
	if f.sent["body"] != "ready" {
		t.Errorf("comment sent to GitHub = %v, want ready", f.sent["body"])
	}
}

func TestTaskPR_CommentRefusals(t *testing.T) {
	cases := []struct {
		name, request string
		routes        map[string]http.HandlerFunc
		code          int
		text          string
	}{
		{"malformed body", `{`, nil, http.StatusBadRequest, "invalid JSON"},
		{"blank comment", `{"body":"  "}`, nil, http.StatusBadRequest, "body is required"},
		{
			"no pull request yet", `{"body":"x"}`,
			map[string]http.HandlerFunc{"GET /repos/o/r/pulls": reply(http.StatusOK, `[]`)},
			http.StatusNotFound, "no pull request for this task yet",
		},
		{
			"comment rejected", `{"body":"x"}`,
			map[string]http.HandlerFunc{
				"GET /repos/o/r/pulls":              reply(http.StatusOK, openPull),
				"POST /repos/o/r/issues/7/comments": reply(http.StatusNotFound, `{}`),
			},
			http.StatusNotFound, "github not found",
		},
	}
	f := newTaskPRFixture(t, nil)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.routes = tc.routes
			wantReply(t, serve(idCall(f.h.TaskPRComment, f.id), http.MethodPost, "/", tc.request, ""), tc.code, tc.text)
		})
	}
}

// Every pull request endpoint needs a known task with a GitHub branch and a
// connected account, and asks GitHub for nothing otherwise.
func TestTaskPR_Preconditions(t *testing.T) {
	endpoints := []struct {
		name string
		fn   taskMethod
		body string
	}{
		{"status", (*Handler).TaskPRStatus, ""},
		{"create", (*Handler).CreateTaskPR, ""},
		{"comment", (*Handler).TaskPRComment, `{"body":"x"}`},
	}
	f := newTaskPRFixture(t, nil)
	connected := f.h.github
	for _, ep := range endpoints {
		t.Run(ep.name, func(t *testing.T) {
			f.h.SetGitHub(connected)
			call := func(id uuid.UUID) *httptest.ResponseRecorder {
				return serve(onTask(ep.fn, f.h, id), http.MethodPost, "/", ep.body, "")
			}
			wantReply(t, call(uuid.New()), http.StatusNotFound, "task not found")
			wantReply(t, call(seedTaskIn(t, f.s, store.TaskStatusWaiting, "")), http.StatusBadRequest, "task has no GitHub branch")

			empty, err := github.NewFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f.h.SetGitHub(&github.Provider{Store: empty})
			wantReply(t, call(f.id), http.StatusUnauthorized, "github not connected")

			f.h.SetGitHub(nil)
			wantReply(t, call(f.id), http.StatusServiceUnavailable, "github not configured")

			if len(f.seen) != 0 {
				t.Errorf("GitHub received %v, want nothing", f.seen)
			}
		})
	}
}

// A GitHub failure keeps its meaning on the way to the browser.
func TestTaskPR_GitHubErrorsKeepTheirMeaning(t *testing.T) {
	cases := []struct {
		name      string
		github    int
		remaining string
		code      int
		text      string
	}{
		{"expired token", http.StatusUnauthorized, "", http.StatusUnauthorized, "github unauthorized"},
		{"too many requests", http.StatusTooManyRequests, "", http.StatusTooManyRequests, "github rate limited"},
		{"budget used up", http.StatusForbidden, "0", http.StatusTooManyRequests, "github rate limited"},
		{"outside the organization", http.StatusForbidden, "10", http.StatusForbidden, "github forbidden"},
		{"unknown repository", http.StatusNotFound, "", http.StatusNotFound, "github not found"},
		{"GitHub is down", http.StatusInternalServerError, "", http.StatusBadGateway, "github request failed"},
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
			wantReply(t, serve(idCall(f.h.TaskPRStatus, f.id), http.MethodGet, "/", "", ""), tc.code, tc.text)
			wantReply(t, serve(idCall(f.h.CreateTaskPR, f.id), http.MethodPost, "/", "", ""), tc.code, tc.text)
			wantReply(t, serve(idCall(f.h.TaskPRComment, f.id), http.MethodPost, "/", `{"body":"x"}`, ""), tc.code, tc.text)
		})
	}
}

// The title falls back to the branch when a task has neither title nor prompt,
// and a worktree entry that is no git repository is passed over.
func TestTaskPR_FallbacksForSparseTasks(t *testing.T) {
	if got := prTitleForTask(&store.Task{BranchName: "task/x"}); got != "Changes from task/x" {
		t.Errorf("title = %q, want it to name the branch", got)
	}
	plain := t.TempDir()
	task := &store.Task{BranchName: "task/x", WorktreePaths: map[string]string{plain: plain}}
	if owner, name, _, _, ok := taskRepoRef(task); ok {
		t.Errorf("a folder without git resolved to %s/%s", owner, name)
	}
}
