// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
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

	repo := f.changed(t, "o/r")
	f.id = f.seed(t, store.TaskStatusWaiting, "")
	ctx := context.Background()
	must(t, f.s.UpdateTaskWorktrees(ctx, f.id, map[string]string{repo: repo}, "task/parser"))
	must(t, f.s.UpdateTaskCommitMessage(ctx, f.id, "parser: read numbers\n\nIt needs them."))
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

// changed is clone with a file that a task has added.
func (f *taskPRFixture) changed(t *testing.T, name string) string {
	t.Helper()
	repo := f.clone(t, name)
	must(t, os.WriteFile(filepath.Join(repo, "parser.go"), []byte("package parser\n"), 0o600))
	return repo
}

// onBranch creates a task with a branch in a clone of the GitHub repository.
func (f *taskPRFixture) onBranch(t *testing.T, repo, branch string) uuid.UUID {
	t.Helper()
	id := f.seed(t, store.TaskStatusDone, "")
	must(t, f.s.UpdateTaskWorktrees(context.Background(), id, map[string]string{repo: repo}, branch))
	return id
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
		Repositories []struct {
			Repository  string    `json:"repository"`
			PullRequest *taskPull `json:"pull_request"`
		} `json:"repositories"`
		Offered bool `json:"offered"`
	}](t, rec)
	if len(got.Repositories) != 1 || got.Repositories[0].Repository != "o/r" || got.Offered {
		t.Fatalf("answer = %+v, want one of o/r and no offer of another", got)
	}
	want := taskPull{Number: 7, Title: "Parser", State: "open", Author: "me", HTMLURL: "https://github.com/o/r/pull/7"}
	if pull := got.Repositories[0].PullRequest; pull == nil || *pull != want {
		t.Errorf("pull_request = %+v, want %+v", pull, want)
	}
}

// A branch without a pull request is a normal answer, not an error. One is offered for work
// that waits and would land in another way.
func TestTaskPR_StatusWithoutPull(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone})
	none := reply(http.StatusOK, `[]`)
	f.gh.Handle("GET /api/v3/repos/o/r/pulls", func(w http.ResponseWriter, r *http.Request) { none(w, r) })
	offered := func(id uuid.UUID, want bool) {
		t.Helper()
		wantReply(t, f.get(id, "/pr"), http.StatusOK, fmt.Sprintf(`{"repositories":[{"repository":"o/r","branch":"task/x","pull_request":null,"unknown":false}],"offered":%t}`, want))
	}
	worktree := addWorktree(t, f.repo, "task/x")
	must(t, os.WriteFile(filepath.Join(worktree, "parser.go"), []byte("package parser\n"), 0o600))
	waits := f.seedWith(t, store.TaskStatusWaiting, "", f.repo, worktree)
	offered(waits, true)
	offered(f.seedWith(t, store.TaskStatusInProgress, "", f.repo, worktree), false)
	f.choose(t, shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone})
	offered(waits, true)
	f.choose(t, byPull)
	offered(waits, false)

	none = reply(http.StatusInternalServerError, `{}`)
	wantReply(t, f.get(waits, "/pr"), http.StatusBadGateway, `"github_unavailable"`)
}

// Work that is accepted for a pull request keeps to it, in each folder that can have one.
func TestTaskPR_IsAskedForWithTheWork(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	elsewhere := f.seedWith(t, store.TaskStatusWaiting, "", newRepo(t), t.TempDir())
	wantReply(t, f.post(elsewhere, "/done", `{"pull_request":true}`), http.StatusConflict, `"task_not_on_github"`)
	if got := f.task(t, elsewhere); got.Status != store.TaskStatusWaiting {
		t.Errorf("the work that can have none is %s", got.Status)
	}

	folders := slices.Sorted(maps.Keys(f.task(t, f.id).WorktreePaths))
	both := map[string]string{folders[0]: folders[0], newRepo(t): t.TempDir()}
	must(t, f.s.UpdateTaskWorktrees(t.Context(), f.id, both, "task/parser"))
	wantReply(t, f.post(f.id, "/done", `{"pull_request":true}`), http.StatusOK, "ok")
	if got := f.task(t, f.id); got.Status != store.TaskStatusCommitting || !slices.Equal(got.Landing.InPull, folders) {
		t.Errorf("the task is %s with %+v, want pull requests for %v", got.Status, got.Landing, folders)
	}
}

// Where there can be no pull request, or nothing is changed, the answer names no repository, and
// GitHub is not asked. The person needs no connection to learn that.
func TestTaskPR_StatusWhereThereCanBeNone(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	f.h.SetGitHub(f.connection(&githubtest.Kept{}))
	fresh := f.seed(t, store.TaskStatusBacklog, "")
	elsewhere := f.onBranch(t, newRepo(t), "task/x")
	noBranch := f.onBranch(t, f.clone(t, "o/r"), "")
	unchanged := f.onBranch(t, f.clone(t, "o/r"), "task/x")
	for _, id := range []uuid.UUID{fresh, elsewhere, noBranch, unchanged} {
		wantReply(t, f.get(id, "/pr"), http.StatusOK, `{"repositories":[],"offered":false}`)
	}
	f.h.SetGitHub(nil)
	wantReply(t, f.get(f.id, "/pr"), http.StatusOK, `{"repositories":[],"offered":false}`)
}

// The route needs a known task and a connected account. It asks GitHub for nothing otherwise.
func TestTaskPR_Preconditions(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	wantReply(t, f.get(uuid.New(), "/pr"), http.StatusNotFound, `"task_not_found"`)
	f.h.SetGitHub(f.connection(&githubtest.Kept{}))
	wantReply(t, f.get(f.id, "/pr"), http.StatusUnauthorized, `"github_not_connected"`)
	if len(f.seen) != 0 {
		t.Errorf("GitHub received %v, want nothing", f.seen)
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
			f.routes = map[string]http.HandlerFunc{"GET /repos/o/r/pulls": fail}
			wantReply(t, f.get(f.id, "/pr"), tc.code, tc.text)
		})
	}
}

// A task has a pull request for each repository that it has changed, and one that GitHub does
// not know hides none of the others.
func TestTaskPR_OneForEachChangedRepository(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, map[string]http.HandlerFunc{
		"GET /repos/o/open/pulls": reply(http.StatusOK, openPull), "GET /repos/o/none/pulls": reply(http.StatusOK, `[]`),
		"GET /repos/o/kept/pulls": reply(http.StatusOK, `[]`), "GET /repos/o/away/pulls": reply(http.StatusNotFound, ``),
	})
	elsewhere := newRepo(t)
	git(t, elsewhere, "remote", "add", "origin", "https://gitlab.com/o/r.git")
	must(t, os.WriteFile(filepath.Join(elsewhere, "parser.go"), []byte("package parser\n"), 0o600))
	kept := f.clone(t, "o/kept") // everything in it is on a branch of somebody else already
	worktrees := map[string]string{elsewhere: elsewhere, kept: kept}
	for _, folder := range []string{f.changed(t, "o/open"), f.changed(t, "o/none"), f.changed(t, "o/away"), f.clone(t, "o/unchanged")} {
		worktrees[folder] = folder
	}
	id := f.seed(t, store.TaskStatusWaiting, "")
	must(t, f.s.UpdateTaskWorktrees(t.Context(), id, worktrees, "task/parser"))
	must(t, f.s.SetPull(t.Context(), id, kept, store.PullRef{Branch: "theirs"}))

	type row struct {
		Repository  string    `json:"repository"`
		Branch      string    `json:"branch"`
		PullRequest *struct{} `json:"pull_request"`
		Unknown     bool      `json:"unknown"`
	}
	got := map[string]string{}
	for _, of := range decode[struct {
		Repositories []row `json:"repositories"`
	}](t, f.get(id, "/pr")).Repositories {
		got[of.Repository] = fmt.Sprintf("%s, open %t, unknown %t", of.Branch, of.PullRequest != nil, of.Unknown)
	}
	want := map[string]string{
		"o/open": "task/parser, open true, unknown false", "o/none": "task/parser, open false, unknown false",
		"o/kept": "theirs, open false, unknown false", "o/away": "task/parser, open false, unknown true",
	}
	if !maps.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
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
