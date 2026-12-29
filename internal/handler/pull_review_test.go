// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pullreview"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// proposed has somebody else open the pull request 8, from a branch that is only on the host. It
// returns its last commit.
func (f *shippingFixture) proposed(t *testing.T) string {
	t.Helper()
	target := f.commit(t, "a.go")
	theirs := filepath.Join(t.TempDir(), "theirs")
	git(t, filepath.Dir(theirs), "clone", "-q", f.origin, theirs)
	setIdentity(t, theirs)
	commitFile(t, theirs, "a.go", "a.go\nretry()\n")
	git(t, theirs, "push", "-q", "origin", "HEAD:refs/pull/8/head")
	head := testrepo.Tip(t, theirs, "HEAD")
	f.pullIs(target, head, "OPEN")
	return head
}

func (f *shippingFixture) pullIs(target, head, state string) {
	f.answers = map[string]any{"repository": data("repository", map[string]any{"pullRequest": map[string]any{
		"title": "Retry", "url": "https://x/8", "body": "It retries.", "state": state, "headRefOid": head, "baseRefOid": target, "author": map[string]any{"login": "bob"},
	}})}
}

func (f *shippingFixture) reading(t *testing.T) *pullreview.Reading {
	t.Helper()
	rec := f.do(http.MethodGet, "/shipping/review/reading?number=8&folder="+queryEscape(f.repo), "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct {
		Reading *pullreview.Reading `json:"reading"`
	}](t, rec).Reading
}

func (f *shippingFixture) read(t *testing.T, status int, want string) {
	t.Helper()
	wantReply(t, f.do(http.MethodPost, "/shipping/review/reading", toJSON(t, map[string]any{"folder": f.repo, "number": 8})), status, want)
}

func TestPullToReview_FetchesWhatIsNotHere(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	head := f.proposed(t)
	refs := git(t, f.repo, "for-each-ref")
	open := "/shipping/review?number=8&folder=" + queryEscape(f.repo)
	rec := f.do(http.MethodGet, open, "")
	wantReply(t, rec, http.StatusOK, "")
	got := decode[struct {
		Title, URL, Author, Text, Head, Diff string
		Number                               int
	}](t, rec)
	if got.Title != "Retry" || got.Author != "bob" || got.Text != "It retries." || got.Head != head || got.Number != 8 || !strings.Contains(got.Diff, "+retry()") {
		t.Errorf("the pull request is %+v", got)
	}
	if now := git(t, f.repo, "for-each-ref"); now != refs {
		t.Errorf("the repository shows\n%s\nand has shown\n%s", now, refs)
	}

	f.pullIs(head, strings.Repeat("0123", 10), "OPEN") // which the remote does not have
	wantReply(t, f.do(http.MethodGet, open, ""), http.StatusBadGateway, "pull_request_not_fetched")
	f.pullIs(head, head, "MERGED")
	wantReply(t, f.do(http.MethodGet, open, ""), http.StatusNotFound, "pull_request_not_open")
	f.answers = map[string]any{"repository": data("repository", map[string]any{"pullRequest": nil})}
	wantReply(t, f.do(http.MethodGet, open, ""), http.StatusNotFound, "pull_request_not_open")
	f.connect("")
	wantReply(t, f.do(http.MethodGet, open, ""), http.StatusUnauthorized, "github_not_connected")
}

// Commits that have nothing in common have no change between them.
func TestPullToReview_WithoutACommonCommit(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.proposed(t)
	alone := git(t, f.repo, "commit-tree", "HEAD^{tree}", "-m", "alone")
	f.pullIs(testrepo.Tip(t, f.repo, "HEAD"), alone, "OPEN")
	wantReply(t, f.do(http.MethodGet, "/shipping/review?number=8&folder="+queryEscape(f.repo), ""), http.StatusConflict, "pull_request_not_readable")
}

func TestReadPull_TwoAgentsAndNothingIsPosted(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	head := f.proposed(t)
	if r := f.reading(t); r != nil {
		t.Fatalf("before the first time there is %+v", r)
	}
	turns, goOn := make(chan runner.AnswerTurn, 9), make(chan struct{}, 9)
	next := func() (turn runner.AnswerTurn) {
		t.Helper()
		select {
		case turn = <-turns:
		case <-time.After(waitLimit):
			t.Fatal("no agent was asked")
		}
		return turn
	}
	t.Cleanup(func() { close(goOn) })
	f.r.AnswerFn = func(_ context.Context, turn runner.AnswerTurn) (runner.Answer, error) {
		turns <- turn
		<-goOn
		text := `{"want":[],"summary":"It retries.","findings":[{"path":"a.go","line":2,"title":"It never ends","text":"Nothing counts."},{"path":"a.go","line":2,"title":"Wrong","text":"No."}]}`
		if turn.Second {
			text = `{"want":[],"verdicts":[{"finding":1,"why":"True.","holds":true},{"finding":2,"why":"Not so.","holds":false}]}`
		}
		return runner.Answer{Text: text, Usage: store.TurnUsageRecord{SubAgent: turn.Activity, CostUSD: 0.5}}, nil
	}
	f.read(t, http.StatusAccepted, `"state":"looking"`)
	first := next()
	if first.Second || first.Activity != store.SandboxActivityPullReview || !strings.Contains(first.Prompt, "+retry()") || !strings.Contains(first.Prompt, "It retries.") {
		t.Errorf("the first agent was asked %+v", first)
	}
	f.read(t, http.StatusAccepted, `"state":"looking"`) // who presses twice starts nothing
	goOn <- struct{}{}
	if second := next(); !second.Second {
		t.Error("the second agent is the first once more")
	}
	if r := f.reading(t); r.State != pullreview.Checking {
		t.Errorf("while the second one checks, it is %q", r.State)
	}
	goOn <- struct{}{}
	f.settle(t)
	if r := f.reading(t); r.State != pullreview.Done || r.Head != head || len(r.Findings) != 1 || r.Findings[0].Title != "It never ends" || r.Refuted != 1 {
		t.Errorf("at the end there is %+v", r)
	}
	spent, err := store.ReadAgentSessionUsage(f.config, dataKey(t, f.api), time.Time{})
	if err != nil || len(spent) != 2 || spent[0].SubAgent != store.SandboxActivityPullReview {
		t.Errorf("booked: %+v, %v", spent, err)
	}
}

func TestReadPull_SaysWhyItFailed(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.proposed(t)
	f.r.AnswerFn = func(context.Context, runner.AnswerTurn) (runner.Answer, error) {
		return runner.Answer{}, runner.ErrLimit
	}
	f.read(t, http.StatusAccepted, "")
	waittest.For(t, 5*time.Second, func() bool { return f.reading(t).State == pullreview.Failed })
	if r := f.reading(t); r.Problem != ask.AtLimit {
		t.Errorf("the reading says %+v", r)
	}
	f.pullIs("", "", "CLOSED")
	f.read(t, http.StatusNotFound, "pull_request_not_open")
}

func TestPostReview_InTheNameOfThePerson(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	head := f.proposed(t)
	f.r.AnswerFn = func(context.Context, runner.AnswerTurn) (runner.Answer, error) {
		return runner.Answer{}, errors.New("no")
	}
	f.read(t, http.StatusAccepted, "")
	waittest.For(t, 5*time.Second, func() bool { return f.reading(t).State == pullreview.Failed })

	var sent map[string]any
	refuse := false
	f.gh.Handle("POST /api/v3/repos/o/r/pulls/8/reviews", func(w http.ResponseWriter, r *http.Request) {
		must(t, json.UnmarshalRead(r.Body, &sent, jsonopt.Read))
		if refuse {
			reply(http.StatusUnprocessableEntity, `{"message":"Unprocessable Entity","errors":["Line could not be resolved"]}`)(w, r)
			return
		}
		reply(http.StatusOK, `{}`)(w, r)
	})
	post := func(verdict github.Verdict, text string, comments []github.LineComment, status int, want string) {
		t.Helper()
		wantReply(t, f.do(http.MethodPost, "/shipping/review", toJSON(t, map[string]any{
			"folder": f.repo, "number": 8, "head": head, "verdict": cmp.Or(verdict, "x"), "text": text, "comments": comments,
		})), status, want)
	}
	post("", "Fine", nil, http.StatusBadRequest, "pull_review_verdict_unknown")
	post(github.VerdictComment, " ", nil, http.StatusBadRequest, "pull_review_empty")
	refuse = true
	post(github.VerdictComment, "", []github.LineComment{{Path: "a.go", Line: 99, Text: "Here"}}, http.StatusConflict, "Line could not be resolved")
	if f.reading(t) == nil {
		t.Error("what the agents found is gone, and the review is not posted")
	}
	refuse = false
	post(github.VerdictChanges, "One thing.", []github.LineComment{{Path: "a.go", Line: 2, Text: "It never ends"}}, http.StatusCreated, "ok")
	if sent["commit_id"] != head || sent["event"] != "REQUEST_CHANGES" || sent["body"] != "One thing." || len(sent["comments"].([]any)) != 1 {
		t.Errorf("GitHub got %v", sent)
	}
	if r := f.reading(t); r != nil {
		t.Errorf("after the review there is still %+v", r)
	}
	post(github.VerdictApprove, "", nil, http.StatusCreated, "ok")
}

// Agents that read end with the server, also when that ends without a word.
func TestReadPull_AfterARestart(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	head := f.proposed(t)
	begun := make(chan struct{})
	f.r.AnswerFn = func(ctx context.Context, _ runner.AnswerTurn) (runner.Answer, error) {
		close(begun)
		<-ctx.Done()
		return runner.Answer{}, ctx.Err()
	}
	f.read(t, http.StatusAccepted, "")
	<-begun
	f.api = f.restart(t)
	f.connect("me")
	if r := f.reading(t); r.State != pullreview.Failed || r.Problem != ask.Interrupted {
		t.Errorf("after the server stopped the reading says %+v", r)
	}

	pull := pullreview.Pull{Repository: "o/r", Number: 8}
	if _, err := pullreview.Of(filepath.Join(f.config, "data", dataKey(t, f.api))).Begin(pull, head); err != nil {
		t.Fatal(err)
	}
	f.api = f.restart(t)
	f.connect("me")
	if r := f.reading(t); r.State != pullreview.Failed || r.Problem != ask.Interrupted {
		t.Errorf("after the server crashed the reading says %+v", r)
	}
}
