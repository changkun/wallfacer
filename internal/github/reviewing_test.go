// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func TestSubmission(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	gh.Graph(func(_, _ string, vars map[string]any) any {
		if vars["number"] != 8.0 {
			return ofRepository(map[string]any{"pullRequest": nil})
		}
		return ofRepository(map[string]any{"pullRequest": map[string]any{
			"title": "Retry in the queue", "url": "u8", "body": "One.\r\nTwo.", "state": "OPEN", "headRefOid": "h", "baseRefOid": "b", "viewerDidAuthor": true, "author": nil,
		}})
	})
	got, err := c.Submission(t.Context(), tally, 8)
	want := github.Submission{Repo: tally, Number: 8, Title: "Retry in the queue", URL: "u8", Author: "ghost", Text: "One.\nTwo.", Head: "h", Target: "b", State: github.PullOpen, Mine: true}
	if err != nil || got != want {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
	if _, err := c.Submission(t.Context(), tally, 9); !errors.Is(err, github.ErrNotFound) {
		t.Errorf("a pull request that is not there: %v", err)
	}
}

func TestPost(t *testing.T) {
	gh := githubtest.New(t)
	c := open(gh, gh.Connected("octo"))
	var sent map[string]any
	gh.Handle("POST /api/v3/repos/octo/tally/pulls/8/reviews", func(w http.ResponseWriter, r *http.Request) {
		sent = nil
		if err := json.UnmarshalRead(r.Body, &sent, jsonopt.Read); err != nil {
			t.Error(err)
		}
		if sent["event"] == "APPROVE" {
			httpjson.Write(w, http.StatusUnprocessableEntity, map[string]any{"message": "Unprocessable Entity", "errors": []string{"Review Can not approve your own pull request"}})
			return
		}
		httpjson.Write(w, http.StatusOK, map[string]any{"id": 1})
	})
	err := c.Post(t.Context(), tally, 8, "h", github.VerdictChanges, "Two things.", []github.LineComment{
		{Path: "a.go", Line: 3, Text: "It never ends."}, {Path: "b.go", Line: 7, Removed: true, Text: "Keep this."},
	})
	want := map[string]any{"commit_id": "h", "event": "REQUEST_CHANGES", "body": "Two things.", "comments": []any{
		map[string]any{"path": "a.go", "line": 3.0, "side": "RIGHT", "body": "It never ends."}, map[string]any{"path": "b.go", "line": 7.0, "side": "LEFT", "body": "Keep this."},
	}}
	if err != nil || !reflect.DeepEqual(sent, want) {
		t.Errorf("sent %v, %v, want %v", sent, err, want)
	}
	err = c.Post(t.Context(), tally, 8, "h", github.VerdictApprove, "", nil)
	if !errors.Is(err, github.ErrRefused) || !strings.Contains(github.Said(err), "your own pull request") {
		t.Errorf("a review that GitHub does not take: %v, it said %q", err, github.Said(err))
	}
	if github.Verdict("no").IsValid() || !github.VerdictComment.IsValid() {
		t.Error("the verdicts are not told from other words")
	}
}
