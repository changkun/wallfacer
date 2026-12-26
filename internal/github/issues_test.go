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
)

func by(login string) map[string]any { return map[string]any{"login": login} }

func nodes(all ...any) map[string]any { return map[string]any{"nodes": all} }

func ofRepository(what map[string]any) any {
	return map[string]any{"data": map[string]any{"viewer": by("octo"), "repository": what}}
}

func TestTheOpenIssues(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	gh.Graph(func(_, _ string, vars map[string]any) any {
		if vars["name"] != "tally" {
			return ofRepository(nil)
		}
		return ofRepository(map[string]any{"issues": nodes(
			map[string]any{"number": 12, "title": "The wrong week", "url": "u12", "updatedAt": "2026-12-20T10:00:00Z", "author": by("bob"), "assignees": nodes(by("anna"), by("octo"))},
			map[string]any{"number": 7, "title": "Dark colors", "url": "u7", "updatedAt": "2026-12-19T10:00:00Z", "author": nil, "assignees": nodes(by("anna"))},
		)})
	})
	issues, err := c.Issues(t.Context(), tally)
	if err != nil || len(issues) != 2 {
		t.Fatalf("%+v, %v", issues, err)
	}
	if i := issues[0]; i.Number != 12 || i.Title != "The wrong week" || i.URL != "u12" || i.Author != "bob" || !i.Mine || i.UpdatedAt.Day() != 20 {
		t.Errorf("the first is %+v", i)
	}
	if i := issues[1]; i.Author != "ghost" || i.Mine {
		t.Errorf("the second is %+v", i)
	}
	if _, err := c.Issues(t.Context(), github.Repo{Owner: "octo", Name: "gone"}); !errors.Is(err, github.ErrNotFound) {
		t.Errorf("a repository that is not there: %v", err)
	}
}

func TestWhatIsWrittenInAnIssue(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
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
			"number": 12, "title": "The wrong week", "url": "u12", "body": "It has\r\nthe wrong\rweek.", "authorAssociation": "NONE", "author": by("bob"), "comments": comments,
		}})
	})
	issue, err := c.Issue(t.Context(), tally, 12)
	if err != nil {
		t.Fatal(err)
	}
	want := []github.Post{{Author: "bob", Text: "It has\nthe wrong\nweek."}, {Author: "anna", Text: "Only west of UTC.", Known: true}, {Author: "carl", Text: "Same here."}}
	if issue.Repo != tally || issue.Number != 12 || issue.Title != "The wrong week" || issue.URL != "u12" || issue.Earlier != 5 || !slices.Equal(issue.Posts, want) {
		t.Errorf("the issue is %+v", issue)
	}
	// The number of a pull request is none of an issue.
	if _, err := c.Issue(t.Context(), tally, 13); !errors.Is(err, github.ErrNotFound) {
		t.Errorf("an issue that is not there: %v", err)
	}
}

func TestAnAppThatMayNotReadIssues(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	gh.Handle("POST /api/graphql", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.Write(w, http.StatusOK, map[string]any{
			"data":   map[string]any{"repository": map[string]any{"issues": nil, "issue": nil}},
			"errors": []any{map[string]any{"type": "FORBIDDEN", "path": []any{"repository", "issues"}, "message": "Resource not accessible by integration"}},
		})
	})
	if _, err := c.Issues(t.Context(), tally); !errors.Is(err, github.ErrForbidden) {
		t.Errorf("the list: %v", err)
	}
	if _, err := c.Issue(t.Context(), tally, 12); !errors.Is(err, github.ErrForbidden) {
		t.Errorf("one of them: %v", err)
	}
}

func TestTheIssueAtAnAddress(t *testing.T) {
	public := github.NewConnection(func() github.App { return github.Public }, nil)
	enterprise := github.NewConnection(func() github.App { return github.App{URL: "https://git.example.com:8443", ClientID: "x"} }, nil)
	for _, c := range []struct {
		on      *github.Connection
		address string
		want    int
	}{
		{public, "https://github.com/octo/tally/issues/12", 12},
		{public, "https://GitHub.com/octo/tally/issues/12/?from=mail#issuecomment-7", 12},
		{public, "https://github.com/octo/tally/pull/12", 0},
		{public, "https://github.com/octo/tally/issues", 0},
		{public, "https://github.com/octo/tally/issues/new", 0},
		{public, "https://github.com/octo/tally/issues/-1", 0},
		{public, "http://github.com/octo/tally/issues/12", 0},
		{public, "https://github.com.evil.example/octo/tally/issues/12", 0},
		{public, "https://git.example.com:8443/octo/tally/issues/12", 0},
		{public, "https://github.com/%zz", 0},
		{enterprise, "https://git.example.com:8443/octo/tally/issues/12", 12},
	} {
		repo, number, ok := c.on.IssueAt(c.address)
		if ok != (c.want > 0) || ok && (number != c.want || repo != tally) {
			t.Errorf("%s: %v, %d, %v; want %d", c.address, repo, number, ok, c.want)
		}
	}
}
