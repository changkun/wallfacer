// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping"
)

// details answers what a host knows about one commit and one pull request.
type details struct {
	checks  []github.Check
	logs    map[int64]string // without one GitHub has deleted it
	reviews []github.Review
	limits  []int // of the logs that were asked for
}

func (d *details) Checks(context.Context, github.Repo, string, int) ([]github.Check, error) {
	return slices.Clone(d.checks), nil
}

func (d *details) Log(_ context.Context, _ github.Repo, job int64, limit int) (string, error) {
	d.limits = append(d.limits, limit)
	if log, ok := d.logs[job]; ok {
		return log, nil
	}
	return "", fmt.Errorf("the job %d: %w", job, github.ErrNotFound)
}

func (d *details) Reviews(context.Context, string) ([]github.Review, error) { return d.reviews, nil }

func wantText(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%q is not in:\n%s", part, text)
		}
	}
}

func TestNewsOf(t *testing.T) {
	t.Parallel()
	failed := github.Checks{Failed: 1}
	review := []github.ReviewMark{{ID: "R1"}, {ID: "R2"}}
	for name, c := range map[string]struct {
		pull github.Pull
		told []string
		want []string
	}{
		"nothing":                    {github.Pull{Checks: github.Checks{Passed: 3}}, nil, nil},
		"all at once":                {github.Pull{Checks: failed, Conflict: true, Reviews: review}, nil, []string{"checks:h", "conflict:h", "review:R1", "review:R2"}},
		"what was told":              {github.Pull{Checks: failed, Reviews: review}, []string{"checks:h", "review:R1"}, []string{"review:R2"}},
		"a new commit fails":         {github.Pull{Checks: failed}, []string{"checks:older"}, []string{"checks:h"}},
		"the other checks still run": {github.Pull{Checks: github.Checks{Failed: 1, Running: 1}}, nil, nil},
		"it is closed":               {github.Pull{Checks: failed, State: github.PullClosed}, nil, nil},
	} {
		if c.pull.Head = "h"; c.pull.State == "" {
			c.pull.State = github.PullOpen
		}
		if got := shipping.NewsOf(c.pull, c.told); !slices.Equal(got, c.want) {
			t.Errorf("%s: news = %q, want %q", name, got, c.want)
		}
	}
}

func TestAboutPull(t *testing.T) {
	t.Parallel()
	host := &details{
		checks: []github.Check{
			{ID: 1, Name: "lint", State: github.CheckFailed}, {ID: 2, Name: "test", State: github.CheckPassed},
			{Name: "scan", State: github.CheckFailed, Text: "2 problems", URL: "https://scan.example/7"}, {ID: 3, Name: "old", State: github.CheckFailed},
		},
		logs: map[int64]string{1: "a.go:3: unused\n```\nexit code 1"},
		reviews: []github.Review{
			{ID: "R1", Author: "anna", Changes: true, Text: "Use a map.\nIt is faster.", Comments: []github.ReviewComment{
				{Path: "a.go", Line: 12, Text: "This one"}, {Path: "b.go", Text: "And here"}, {Path: "c.go", Line: 1, Text: "Settled", Resolved: true},
			}},
			{ID: "R2", Author: "bob", Text: "Told before"},
		},
	}
	pull := github.Pull{Number: 8, Head: "0123456789", State: github.PullOpen, Conflict: true, Checks: github.Checks{Failed: 3}, Reviews: []github.ReviewMark{{ID: "R1"}, {ID: "R2"}}}
	news := shipping.NewsOf(pull, []string{"review:R2"})
	letter, err := shipping.AboutPull(t.Context(), host, github.Repo{}, pull, news)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(letter.News, news) || len(news) != 3 {
		t.Errorf("the letter has the news %q", letter.News)
	}
	wantText(t, letter.Text, "pull request #8", "conflicts",
		"The check `lint` failed at 01234567. The end of its log:\n\n````\na.go:3: unused\n```\nexit code 1\n````",
		"The check `scan` failed at 01234567. It says: 2 problems Its page is https://scan.example/7", "The check `old` failed",
		"anna asks for changes:\n\n> Use a map.\n> It is faster.\n\nOn `a.go`, line 12:\n\n> This one\n\nOn `b.go`:\n\n> And here")
	for _, part := range []string{"`test`", "Settled", "Told before"} {
		if strings.Contains(letter.Text, part) {
			t.Errorf("%q is in the letter", part)
		}
	}
}

// Many logs share the room of one, and the checks without a log are still named.
func TestFailedChecksShareTheRoom(t *testing.T) {
	t.Parallel()
	host := &details{logs: map[int64]string{}}
	for i := range int64(6) {
		host.checks = append(host.checks, github.Check{ID: i + 1, Name: fmt.Sprintf("job-%d", i+1), State: github.CheckFailed})
		host.logs[i+1] = "it broke"
	}
	letter, err := shipping.AboutPull(t.Context(), host, github.Repo{}, github.Pull{Head: "h"}, []string{"checks:h"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{4096, 4096, 4096, 4096}; !slices.Equal(host.limits, want) {
		t.Errorf("limits = %v, want %v", host.limits, want)
	}
	wantText(t, letter.Text, "`job-4` failed at h. The end of its log", "These failed as well: `job-5`, `job-6`.")
}

func TestAboutFailure(t *testing.T) {
	t.Parallel()
	host := &details{checks: []github.Check{{Name: "ci", State: github.CheckFailed}}}
	source := shipping.Source{Name: "tally", Branch: "main", History: release.History{
		Waiting:  []release.Commit{{Hash: "c3c3c3c3c3", Subject: "store: one lock"}, {Hash: "c2c2c2c2c2", Subject: "a typo"}},
		Releases: []release.Release{{Tag: "v1", Commits: []release.Commit{{Hash: "c1c1c1c1c1", Subject: "first"}}}},
	}}
	letter, err := shipping.AboutFailure(t.Context(), host, github.Repo{}, source, shipping.Failure{
		First: "c3c3c3c3c3", Newest: "c4c4c4c4c4", Passed: "c1c1c1c1c1", Suspects: []string{"c3c3c3c3c3", "c2c2c2c2c2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"fails:c3c3c3c3c3"}; !slices.Equal(letter.News, want) {
		t.Errorf("news = %q, want %q", letter.News, want)
	}
	wantText(t, letter.Text, "The branch `main` of the repository `tally` fails its checks since c3c3c3c3 \"store: one lock\".", "`ci` failed at c4c4c4c4",
		"passed at c1c1c1c1 \"first\"", "- c3c3c3c3 \"store: one lock\"\n- c2c2c2c2 \"a typo\"")
}
