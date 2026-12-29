// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package issues_test

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
)

// A place is a tracker whose stand-in has the same two open issues as the others. Bob wrote
// the first one, which changed last and is the person's, and there are two comments. Anna
// wrote the second.
type place struct {
	tracker issues.Tracker
	source  string
	first   issues.Ref
	second  issues.Ref
	address string // of the first
	refuse  func(status int)
}

var (
	later  = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	sooner = later.Add(-24 * time.Hour)
)

// places makes each tracker, with the connection of a person or without one.
var places = map[string]func(t *testing.T, connected bool) place{"GitHub": onGitHub, "Linear": inLinear}

func onGitHub(t *testing.T, connected bool) place {
	gh := githubtest.New(t)
	kept := &githubtest.Kept{}
	if connected {
		kept = gh.Connected("octo")
	}
	by := func(login string) map[string]any { return map[string]any{"login": login} }
	nodes := func(all ...any) map[string]any { return map[string]any{"nodes": all} }
	gh.Graph(func(_, _ string, vars map[string]any) any {
		repository := map[string]any{}
		switch vars["number"] {
		case nil:
			repository["issues"] = nodes(
				map[string]any{"number": 12, "title": "The wrong week", "url": "u12", "updatedAt": later, "author": by("bob"), "assignees": nodes(by("octo"))},
				map[string]any{"number": 7, "title": "Dark colors", "url": "u7", "updatedAt": sooner, "author": by("anna"), "assignees": nodes()},
			)
		case 12.0:
			comments := nodes(map[string]any{"body": "Only west of UTC.", "author": by("anna")}, map[string]any{"body": "Same here.", "author": by("carl")})
			comments["totalCount"] = 2
			repository["issue"] = map[string]any{"title": "The wrong week", "url": "u12", "body": "It has the wrong week.", "author": by("bob"), "comments": comments}
		}
		data := map[string]any{"viewer": by("octo"), "repository": repository}
		if vars["name"] != "tally" {
			data["repository"] = nil
		}
		return map[string]any{"data": data}
	})
	return place{
		tracker: github.Tracker{Connection: github.NewConnection(func() github.App { return gh.App }, kept)},
		source:  "octo/tally", first: issues.Ref{Source: "octo/tally", ID: "12"}, second: issues.Ref{Source: "octo/tally", ID: "7"},
		address: gh.URL + "/octo/tally/issues/12",
		refuse: func(status int) {
			gh.Refuse("/api/graphql", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-RateLimit-Remaining", "9") // without any left, each refusal is for that
				httpjson.Write(w, status, map[string]string{"message": "no"})
			})
		},
	}
}

func inLinear(t *testing.T, connected bool) place {
	server := lineartest.New(t, "ENG")
	server.Set(
		lineartest.Issue{Name: "ENG-7", Title: "Dark colors", Author: "anna", UpdatedAt: sooner},
		lineartest.Issue{Name: "ENG-12", Title: "The wrong week", Text: "It has the wrong week.", Author: "bob", Mine: true, UpdatedAt: later, Comments: []lineartest.Comment{
			{Author: "anna", Text: "Only west of UTC."}, {Author: "carl", Text: "Same here."},
		}},
	)
	c := linear.NewConnection(server.URL, envconfig.Secret{EnvFile: filepath.Join(t.TempDir(), ".env"), Name: "linear"})
	if connected {
		if _, err := c.Connect(t.Context(), lineartest.Key); err != nil {
			t.Fatal(err)
		}
	}
	return place{
		tracker: c, source: "ENG", first: issues.Ref{Source: "ENG", ID: "ENG-12"}, second: issues.Ref{Source: "ENG", ID: "ENG-7"},
		address: "https://linear.app/" + lineartest.Workspace + "/issue/ENG-12/the-wrong-week",
		refuse:  func(status int) { server.Refuse("", lineartest.Refusal{Status: status}) },
	}
}

// eachPlace runs a test with every tracker.
func eachPlace(t *testing.T, connected bool, test func(t *testing.T, p place)) {
	for name, start := range places {
		t.Run(name, func(t *testing.T) { test(t, start(t, connected)) })
	}
}

func TestATrackerListsWhatIsOpen(t *testing.T) {
	eachPlace(t, true, func(t *testing.T, p place) {
		found, err := p.tracker.Open(t.Context(), p.source)
		if err != nil || len(found) != 2 {
			t.Fatalf("%+v, %v", found, err)
		}
		if i := found[0]; i.Ref != p.first || i.Title != "The wrong week" || i.URL == "" || i.Author != "bob" || !i.Mine || !i.UpdatedAt.Equal(later) {
			t.Errorf("the first is %+v", i)
		}
		if i := found[1]; i.Ref != p.second || i.Author != "anna" || i.Mine {
			t.Errorf("the second is %+v", i)
		}
	})
}

func sameWords(a, b issues.Post) bool { return a.Author == b.Author && a.Text == b.Text }

func TestATrackerReadsAnIssue(t *testing.T) {
	eachPlace(t, true, func(t *testing.T, p place) {
		text, err := p.tracker.Read(t.Context(), p.first)
		if err != nil {
			t.Fatal(err)
		}
		want := []issues.Post{{Author: "bob", Text: "It has the wrong week."}, {Author: "anna", Text: "Only west of UTC."}, {Author: "carl", Text: "Same here."}}
		if text.Ref != p.first || text.Title != "The wrong week" || text.URL == "" || text.Earlier != 0 || !slices.EqualFunc(text.Posts, want, sameWords) {
			t.Errorf("the issue is %+v", text)
		}
	})
}

func TestATrackerKnowsItsAddresses(t *testing.T) {
	eachPlace(t, true, func(t *testing.T, p place) {
		for address, want := range map[string]bool{
			p.address: true, p.address + "?from=mail#comment-7": true,
			"https://tracker.example/octo/tally/issues/12": false, "12": false, "ENG-12": false, "": false, "https://%zz": false,
		} {
			if ref, ok := p.tracker.At(address); ok != want || ok && ref != p.first {
				t.Errorf("%q is %v, %v; want %v", address, ref, ok, want)
			}
		}
	})
}

func TestATrackerSaysWhatIsWrongInTheSameWay(t *testing.T) {
	both := func(p place) []error {
		_, open := p.tracker.Open(t.Context(), p.source)
		_, read := p.tracker.Read(t.Context(), p.first)
		return []error{open, read}
	}
	eachPlace(t, false, func(t *testing.T, p place) {
		for _, err := range both(p) {
			if !errors.Is(err, issues.ErrNotConnected) {
				t.Errorf("without a connection: %v", err)
			}
		}
	})
	eachPlace(t, true, func(t *testing.T, p place) {
		_, open := p.tracker.Open(t.Context(), "GONE")
		_, read := p.tracker.Read(t.Context(), issues.Ref{Source: p.source, ID: "99"})
		if !errors.Is(open, issues.ErrNotFound) || !errors.Is(read, issues.ErrNotFound) {
			t.Errorf("what is not there: %v, %v", open, read)
		}
	})
	for status, want := range map[int]error{
		http.StatusUnauthorized: issues.ErrEnded, http.StatusForbidden: issues.ErrForbidden, http.StatusTooManyRequests: issues.ErrLimited,
	} {
		eachPlace(t, true, func(t *testing.T, p place) {
			p.refuse(status)
			for _, err := range both(p) {
				if !errors.Is(err, want) {
					t.Errorf("status %d: %v, want %v", status, err, want)
				}
			}
		})
	}
	eachPlace(t, true, func(t *testing.T, p place) {
		p.refuse(http.StatusBadGateway)
		for _, err := range both(p) {
			for _, kind := range []error{issues.ErrNotConnected, issues.ErrEnded, issues.ErrForbidden, issues.ErrNotFound, issues.ErrLimited, issues.ErrRefused} {
				if err == nil || errors.Is(err, kind) {
					t.Errorf("a server that is away: %v, which is %v", err, kind)
				}
			}
		}
	})
}
