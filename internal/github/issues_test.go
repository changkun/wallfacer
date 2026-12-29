// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/issues"
)

var twelve = issues.Ref{Source: "octo/tally", ID: "12"}

func by(login string) map[string]any { return map[string]any{"login": login} }

func nodes(all ...any) map[string]any { return map[string]any{"nodes": all} }

func ofRepository(what map[string]any) any {
	return map[string]any{"data": map[string]any{"viewer": by("octo"), "repository": what}}
}

func TestTheOpenIssues(t *testing.T) {
	gh := githubtest.New(t)
	c := github.Tracker{Connection: open(gh, gh.Connected("octo"))}
	gh.Graph(func(_, _ string, vars map[string]any) any {
		if vars["name"] != "tally" {
			return ofRepository(nil)
		}
		return ofRepository(map[string]any{"issues": nodes(
			map[string]any{"number": 12, "title": "The wrong week", "url": "u12", "updatedAt": "2026-12-20T10:00:00Z", "author": by("bob"), "assignees": nodes(by("anna"), by("octo"))},
			map[string]any{"number": 7, "title": "Dark colors", "url": "u7", "updatedAt": "2026-12-19T10:00:00Z", "author": nil, "assignees": nodes(by("anna"))},
		)})
	})
	found, err := c.Open(t.Context(), "octo/tally")
	if err != nil || len(found) != 2 {
		t.Fatalf("%+v, %v", found, err)
	}
	if i := found[0]; i.Ref != twelve || i.Title != "The wrong week" || i.URL != "u12" || i.Author != "bob" || !i.Mine || i.UpdatedAt.Day() != 20 {
		t.Errorf("the first is %+v", i)
	}
	if i := found[1]; i.Author != "ghost" || i.Mine {
		t.Errorf("the second is %+v", i)
	}
	for _, source := range []string{"octo/gone", "octo"} {
		if _, err := c.Open(t.Context(), source); !errors.Is(err, github.ErrNotFound) || !errors.Is(err, issues.ErrNotFound) {
			t.Errorf("a repository that is not there: %v", err)
		}
	}
}

func TestWhatIsWrittenInAnIssue(t *testing.T) {
	gh := githubtest.New(t)
	c := github.Tracker{Connection: open(gh, gh.Connected("octo"))}
	gh.Graph(func(_, _ string, vars map[string]any) any {
		if vars["number"] != 12.0 {
			return ofRepository(map[string]any{"issue": nil})
		}
		comments := nodes(
			map[string]any{"body": "Only west of UTC.", "authorAssociation": "MEMBER", "author": by("anna")},
			map[string]any{"body": "Buy my watches.", "authorAssociation": "NONE", "author": by("spam"), "isMinimized": true},
			map[string]any{"body": "Same here.", "authorAssociation": "CONTRIBUTOR", "author": by("carl")},
		)
		comments["totalCount"] = 8
		return ofRepository(map[string]any{"issue": map[string]any{
			"number": 12, "title": "The wrong week", "url": "u12", "body": "It has the wrong week.", "authorAssociation": "NONE", "author": by("bob"), "comments": comments,
		}})
	})
	issue, err := c.Read(t.Context(), twelve)
	if err != nil {
		t.Fatal(err)
	}
	want := []issues.Post{{Author: "bob", Text: "It has the wrong week.", Outsider: true}, {Author: "anna", Text: "Only west of UTC.", Known: true}, {Author: "carl", Text: "Same here.", Outsider: true}}
	if issue.Ref != twelve || issue.Title != "The wrong week" || issue.URL != "u12" || issue.Earlier != 5 || !slices.Equal(issue.Posts, want) {
		t.Errorf("the issue is %+v", issue)
	}
	// The number of a pull request is none of an issue.
	for _, id := range []string{"13", "x"} {
		if _, err := c.Read(t.Context(), issues.Ref{Source: "octo/tally", ID: id}); !errors.Is(err, issues.ErrNotFound) {
			t.Errorf("an issue that is not there: %v", err)
		}
	}
}

func TestAnAppThatMayNotReadIssues(t *testing.T) {
	gh := githubtest.New(t)
	c := github.Tracker{Connection: open(gh, gh.Connected("octo"))}
	gh.Handle("POST /api/graphql", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.Write(w, http.StatusOK, map[string]any{
			"data":   map[string]any{"repository": map[string]any{"issues": nil, "issue": nil}},
			"errors": []any{map[string]any{"type": "FORBIDDEN", "path": []any{"repository", "issues"}, "message": "Resource not accessible by integration"}},
		})
	})
	if _, err := c.Open(t.Context(), "octo/tally"); !errors.Is(err, issues.ErrForbidden) {
		t.Errorf("the list: %v", err)
	}
	if _, err := c.Read(t.Context(), twelve); !errors.Is(err, issues.ErrForbidden) {
		t.Errorf("one of them: %v", err)
	}
}

func TestTheIssueAtAnAddress(t *testing.T) {
	public := github.NewConnection(func() github.App { return github.Public }, nil)
	enterprise := github.NewConnection(func() github.App { return github.App{URL: "https://git.example.com:8443", ClientID: "x"} }, nil)
	for _, c := range []struct {
		on      *github.Connection
		address string
		want    bool
	}{
		{public, "https://github.com/octo/tally/issues/12", true},
		{public, "https://GitHub.com/octo/tally/issues/12/?from=mail#issuecomment-7", true},
		{public, "https://github.com/octo/tally/pull/12", false},
		{public, "https://github.com/octo/tally/issues", false},
		{public, "https://github.com/octo/tally/issues/new", false},
		{public, "https://github.com/octo/tally/issues/-1", false},
		{public, "http://github.com/octo/tally/issues/12", false},
		{public, "https://github.com.evil.example/octo/tally/issues/12", false},
		{public, "https://git.example.com:8443/octo/tally/issues/12", false},
		{public, "https://github.com/%zz", false},
		{enterprise, "https://git.example.com:8443/octo/tally/issues/12", true},
	} {
		ref, ok := github.Tracker{Connection: c.on}.At(c.address)
		if ok != c.want || ok && ref != twelve {
			t.Errorf("%s: %v, %v; want %v", c.address, ref, ok, c.want)
		}
	}
}
