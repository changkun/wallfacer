// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"errors"
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
)

// A refusal means one thing only, because callers do something else for each.
func TestARefusalHasOneMeaning(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	meanings := []error{github.ErrForbidden, github.ErrRateLimited, github.ErrNotFound, github.ErrRefused, github.ErrUnauthorized}
	for _, answer := range []struct {
		name   string
		status int
		header map[string]string
		want   error
	}{
		{"no access", http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "42"}, github.ErrForbidden},
		{"the requests of this hour are used up", http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0"}, github.ErrRateLimited},
		{"too many at once", http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "42", "Retry-After": "60"}, github.ErrRateLimited},
		{"too many requests", http.StatusTooManyRequests, nil, github.ErrRateLimited},
		{"unknown", http.StatusNotFound, nil, github.ErrNotFound},
		{"not done", http.StatusUnprocessableEntity, nil, github.ErrRefused},
		{"out of order", http.StatusBadGateway, nil, nil},
	} {
		gh.Refuse("/api/v3/repos/octo/tally/branches/main", func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range answer.header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(answer.status)
			_, _ = w.Write([]byte(`{"message":"No."}`))
		})
		_, err := c.HasBranch(t.Context(), tally, "main")
		if errors.Is(answer.want, github.ErrNotFound) {
			// Of a branch this is an answer; of a list of pull requests it is not.
			if err != nil {
				t.Errorf("%s: %v", answer.name, err)
			}
			continue
		}
		if err == nil || github.Said(err) != "No." {
			t.Errorf("%s: %v, said %q", answer.name, err, github.Said(err))
		}
		for _, meaning := range meanings {
			if got := errors.Is(err, meaning); got != errors.Is(answer.want, meaning) {
				t.Errorf("%s: is %q: %v", answer.name, meaning, got)
			}
		}
	}
}

// What GitHub could not process has its reason beside a message that says nothing.
func TestSaid(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	for body, want := range map[string]string{
		`{"message":"Validation Failed","errors":[{"resource":"PullRequest","code":"custom","message":"No commits between main and work"}]}`: "No commits between main and work",
		`{"message":"Unprocessable Entity","errors":["Line could not be resolved","Path could not be resolved"]}`:                            "Line could not be resolved. Path could not be resolved",
		`{"message":"Validation Failed","errors":[{"resource":"Issue","code":"missing"}]}`:                                                   "Validation Failed",
		`{"message":"Validation Failed","errors":"none"}`:                                                                                    `{"message":"Validation Failed","errors":"none"}`,
	} {
		gh.Refuse("/api/v3/repos/octo/tally/branches/main", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(body))
		})
		if _, err := c.HasBranch(t.Context(), tally, "main"); github.Said(err) != want {
			t.Errorf("%s is told as %q, want %q", body, github.Said(err), want)
		}
	}
}
