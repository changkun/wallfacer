// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
)

func listed(number int, label string) string {
	return fmt.Sprintf(`{"number":%d,"title":"Pull %d","html_url":"u%d","draft":true,"user":{"login":"me"},"head":{"label":%q}}`, number, number, number, label)
}

// GitHub lists every open pull request when it does not understand the filter, and
// a fork can have a branch of the same name.
func TestThePullRequestOfABranch(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	gh.Handle("GET /api/v3/repos/octo/tally/pulls", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("[" + strings.Join([]string{listed(1, "octo:other"), listed(2, "bob:task/logo"), listed(3, "octo:TASK/logo"), listed(4, "Octo:task/logo")}, ",") + "]"))
	})
	for branch, want := range map[string]int{"task/logo": 4, "bob:task/logo": 2, "task/none": 0} {
		pull, err := c.PullOf(t.Context(), tally, branch)
		if err != nil || (pull == nil) != (want == 0) || pull != nil && (pull.Number != want || !pull.Draft || pull.Author != "me") {
			t.Errorf("%s: %+v, %v; want #%d", branch, pull, err, want)
		}
	}
}

func TestThePullRequestsOfManyBranchesAreOneList(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	const address = "GET /api/v3/repos/octo/tally/pulls"
	gh.Handle(address, func(w http.ResponseWriter, r *http.Request) {
		page := make([]string, 100)
		for i := range page {
			page[i] = listed(100+i, "bob:task/logo")
		}
		page[7] = listed(1, "octo:task/logo")
		if r.URL.Query().Get("page") == "2" {
			page = []string{listed(2, "octo:task/menus")}
		}
		_, _ = w.Write([]byte("[" + strings.Join(page, ",") + "]"))
	})
	pulls := func(branches ...string) map[string]github.Pull {
		t.Helper()
		found, err := c.PullsOf(t.Context(), tally, branches)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if got := pulls("task/logo"); len(got) != 1 || got["task/logo"].Number != 1 || gh.Requests(address) != 1 {
		t.Errorf("one branch: %+v after %d requests", got, gh.Requests(address))
	}
	if got := pulls("task/logo", "task/menus", "task/none"); len(got) != 2 || got["task/menus"].Number != 2 || gh.Requests(address) != 3 {
		t.Errorf("three branches: %+v after %d requests", got, gh.Requests(address))
	}
}

func TestTheRepositoryOfARemote(t *testing.T) {
	enterprise := github.NewConnection(func() github.App { return github.App{URL: "https://git.example.com:8443", ClientID: "x"} }, nil)
	public := github.NewConnection(func() github.App { return github.Public }, nil)
	for _, c := range []struct {
		on     *github.Connection
		remote string
		want   string
	}{
		{public, "github.com/octo/tally", "octo/tally"},
		{public, "ssh.github.com/octo/tally", "octo/tally"},
		{public, "gitlab.com/octo/tally", ""},
		{public, "github.com/octo", ""},
		{public, "github.com/octo/tally/more", ""},
		{public, "", ""},
		{enterprise, "git.example.com/octo/tally", "octo/tally"},
		{enterprise, "github.com/octo/tally", ""},
	} {
		repo, ok := c.on.Repo(c.remote)
		if ok != (c.want != "") || ok && repo.String() != c.want {
			t.Errorf("%s: %v, %v; want %q", c.remote, repo, ok, c.want)
		}
	}
}

// A pull request that somebody has pushed onto the branch by hand has no commit of
// its own, and one that was deleted with its repository is not there any more.
func TestWhatBecameOfAPullRequest(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	gh.Graph(func(_, _ string, vars map[string]any) any {
		nodes := map[string]any{
			"P1": map[string]any{"id": "P1", "number": 1, "url": "u1", "headRefName": "task/logo", "headRefOid": "aa", "state": "OPEN"},
			"P2": map[string]any{"id": "P2", "number": 2, "headRefOid": "aa", "state": "MERGED", "mergeCommit": map[string]any{"oid": "bb"}},
			"P3": map[string]any{"id": "P3", "number": 3, "headRefOid": "aa", "state": "MERGED", "mergeCommit": nil},
			"P4": map[string]any{"id": "P4", "number": 4, "headRefOid": "aa", "state": "CLOSED"},
			"I5": map[string]any{}, // an issue
		}
		return map[string]any{"data": map[string]any{"node": nodes[fmt.Sprint(vars["id"])]}}
	})
	for id, want := range map[string]github.Pull{
		"P1": {Number: 1, State: github.PullOpen},
		"P2": {Number: 2, State: github.PullMerged, Merged: "bb"},
		"P3": {Number: 3, State: github.PullMerged, Merged: "aa"},
		"P4": {Number: 4, State: github.PullClosed},
	} {
		got, err := c.Pull(t.Context(), id)
		if err != nil || got.ID != id || got.Number != want.Number || got.State != want.State || got.Merged != want.Merged || got.Head != "aa" {
			t.Errorf("%s: %+v, %v; want %+v", id, got, err, want)
		}
		if ref := fmt.Sprintf("refs/pull/%d/head", want.Number); got.Ref() != ref {
			t.Errorf("%s has the ref %s, want %s", id, got.Ref(), ref)
		}
	}
	for _, id := range []string{"I5", "gone"} {
		if _, err := c.Pull(t.Context(), id); !errors.Is(err, github.ErrNotFound) {
			t.Errorf("%s: %v, want not found", id, err)
		}
	}
}
