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
	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/store"
)

func (a *api) pulls(t *testing.T) map[uuid.UUID]github.PullRequest {
	t.Helper()
	rec := a.do(http.MethodGet, "/api/tasks/pulls", "")
	wantReply(t, rec, http.StatusOK, `{"pulls":{`)
	return decode[struct {
		Pulls map[uuid.UUID]github.PullRequest `json:"pulls"`
	}](t, rec).Pulls
}

// onBranch creates a task with a branch in a clone of the GitHub repository.
func (f *taskPRFixture) onBranch(t *testing.T, repo, branch string) uuid.UUID {
	t.Helper()
	id := f.seed(t, store.TaskStatusDone, "")
	must(t, f.s.UpdateTaskWorktrees(context.Background(), id, map[string]string{repo: repo}, branch))
	return id
}

func githubClone(t *testing.T, name string) string {
	t.Helper()
	repo := newRepo(t)
	git(t, repo, "remote", "add", "origin", "https://github.com/"+name+".git")
	return repo
}

// GitHub is asked once for each repository, and further pages only while a
// branch has no pull request.
func TestTaskPulls_OneListForEachRepository(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	f.routes = map[string]http.HandlerFunc{
		"GET /repos/o/r/pulls": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" { // a full page
				others := strings.Repeat(`{"number":9,"state":"open","head":{"label":"fork:task/parser"}},`, 99)
				reply(http.StatusOK, `[`+others+`
					{"number":8,"state":"open","draft":true,"body":"A long text.","html_url":"https://github.com/o/r/pull/8","head":{"label":"o:task/lexer"}}]`)(w, r)
				return
			}
			reply(http.StatusOK, openPull)(w, r)
		},
		"GET /repos/o/closed/pulls": reply(http.StatusNotFound, `{"message":"Not Found"}`),
	}
	repo := githubClone(t, "o/r")
	lexer := f.onBranch(t, repo, "task/lexer")
	f.onBranch(t, repo, "")
	f.onBranch(t, newRepo(t), "task/elsewhere")
	f.onBranch(t, githubClone(t, "o/closed"), "task/hidden")
	archived := f.onBranch(t, repo, "task/old")
	must(t, f.s.SetTaskArchived(t.Context(), archived, true))

	want := map[uuid.UUID]github.PullRequest{
		f.id:  {Number: 7, Title: "Parser", Author: "me", State: "open", HTMLURL: "https://github.com/o/r/pull/7"},
		lexer: {Number: 8, State: "open", HTMLURL: "https://github.com/o/r/pull/8", Draft: true},
	}
	if got := f.pulls(t); !maps.Equal(got, want) {
		t.Errorf("pulls = %+v, want %+v", got, want)
	}
	slices.Sort(f.seen)
	if want := []string{"GET /repos/o/closed/pulls", "GET /repos/o/r/pulls", "GET /repos/o/r/pulls"}; !slices.Equal(f.seen, want) {
		t.Errorf("GitHub received %v, want %v", f.seen, want)
	}
}

func TestTaskPulls_WithoutGitHub(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	for name, provider := range map[string]*github.Provider{"not set up": nil, "not connected": {Store: savedToken{}}} {
		f.h.SetGitHub(provider)
		if got := f.pulls(t); len(got) != 0 {
			t.Errorf("%s: pulls = %v, want none", name, got)
		}
	}
	if len(f.seen) != 0 {
		t.Errorf("GitHub received %v, want nothing", f.seen)
	}
}

func TestTaskPulls_GitHubRefuses(t *testing.T) {
	t.Parallel()
	for answer, want := range map[int]struct {
		status int
		code   string
	}{
		http.StatusServiceUnavailable: {http.StatusBadGateway, "github_unavailable"},
		http.StatusUnauthorized:       {http.StatusUnauthorized, "github_connection_ended"},
	} {
		f := newTaskPRFixture(t, map[string]http.HandlerFunc{"GET /repos/o/r/pulls": reply(answer, `{}`)})
		wantReply(t, f.do(http.MethodGet, "/api/tasks/pulls", ""), want.status, want.code)
	}
}

// The pull requests of somebody else's tasks are left out, and GitHub is not
// asked for them.
func TestTaskPulls_OfAnotherPersonAreHidden(t *testing.T) {
	t.Parallel()
	f := newTaskPRFixture(t, nil)
	f.user = &authkit.Identity{Sub: "bob", OrgID: "globex"}
	if got := f.pulls(t); len(got) != 0 || len(f.seen) != 0 {
		t.Errorf("pulls = %+v after the requests %v, want none", got, f.seen)
	}
}
