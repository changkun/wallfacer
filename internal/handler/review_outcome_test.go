// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/store"
)

// A review that ends before the critics are done says nothing about the work:
// it is stored as not finished with its reason, submits nothing, and runs again
// only when a person asks for it.
func TestReviewOutcome_UnfinishedReviewSubmitsNothing(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := newRepo(t)
	for name, tc := range map[string]struct {
		env    string
		answer string
		err    error
		reason string
	}{
		"the token limit is reached":         {env: "WALLFACER_REVIEW_COST_CAP=50\nWALLFACER_REVIEW_FORKS=2\n", answer: noAttacks, reason: "token limit"},
		"the critic answers in another form": {answer: "Your credit balance is too low.", reason: "stopped with an error"},
		"the critic cannot run":              {err: errors.New("no credits"), reason: "could not be run"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPI(t)
			calls := 0
			oneRoundReview(t, a, func(context.Context, string) (string, error) { calls++; return tc.answer, tc.err })
			if tc.env != "" {
				must(t, os.WriteFile(a.env, []byte("WALLFACER_REVIEW_ROUNDS=1\n"+tc.env), 0o600))
			}
			id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/"+strings.ReplaceAll(name, " ", "-")))
			a.switchOn(t, "review", "autosubmit")
			a.switchOn(t, "review", "autosubmit")

			task := a.task(t, id)
			if task.Status != store.TaskStatusWaiting {
				t.Errorf("status = %s, want the task to wait for a person", task.Status)
			}
			if task.ReviewOutcome != store.ReviewUnfinished || !strings.Contains(task.ReviewReason, tc.reason) {
				t.Errorf("outcome = %q because %q, want not finished because of %q", task.ReviewOutcome, task.ReviewReason, tc.reason)
			}
			if task.ReviewUnresolved != nil {
				t.Errorf("unresolved = %d, want no number", *task.ReviewUnresolved)
			}
			if !a.hasEvent(t, id, store.EventTypeSystem, "The review was not finished") {
				t.Error("the timeline does not say that the review is not finished")
			}
			before := calls
			a.settle(t)
			if calls != before || calls != 1 {
				t.Errorf("the critic was asked %d times, want once", calls)
			}

			// Asked again, the review can still come to a verdict.
			oneRoundReview(t, a, func(context.Context, string) (string, error) { return noAttacks, nil })
			wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
			a.settle(t)
			if task := a.task(t, id); task.ReviewOutcome != store.ReviewClean || task.ReviewReason != "" {
				t.Errorf("outcome = %q because %q, want clean", task.ReviewOutcome, task.ReviewReason)
			}
		})
	}
}

// A review takes minutes. When the agent has changed the work in the meantime and the task waits
// again, what the review says is about other work: it is not stored, and the timeline says so.
// The work as it is now can be reviewed.
func TestReviewOutcome_OfEarlierWorkDoesNotCount(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := newRepo(t)
	for name, says := range map[string]error{"nothing found": nil, "not finished": errors.New("no credits")} {
		t.Run(name, func(t *testing.T) {
			a := newAPI(t)
			begun, answer := make(chan struct{}), make(chan struct{})
			oneRoundReview(t, a, func(context.Context, string) (string, error) {
				begun <- struct{}{}
				<-answer
				return noAttacks, says
			})
			id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/"+strings.ReplaceAll(name, " ", "-")))
			wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
			<-begun

			wantReply(t, a.post(id, "/feedback", `{"message":"use a map"}`), http.StatusOK, "")
			_, err := a.s.GiveMessages(t.Context(), id, 2)
			must(t, err)
			must(t, a.s.MessagesRead(t.Context(), id))
			if next, err := a.s.EndTurn(t.Context(), id, 5); next != store.TaskStatusWaiting || err != nil {
				t.Fatalf("after the turn the task is %s, %v", next, err)
			}
			close(answer)
			a.settle(t)

			if task := a.task(t, id); task.ReviewOutcome != "" || task.ReviewReason != "" {
				t.Errorf("the changed work has the outcome %q because %q", task.ReviewOutcome, task.ReviewReason)
			}
			if !a.hasEvent(t, id, store.EventTypeSystem, "What the review came to does not count") {
				t.Error("the timeline does not say that the review does not count")
			}

			reviewed := 0
			oneRoundReview(t, a, func(context.Context, string) (string, error) { reviewed++; return noAttacks, nil })
			wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
			a.settle(t)
			if task := a.task(t, id); reviewed != 1 || task.ReviewOutcome != store.ReviewClean {
				t.Errorf("the changed work was reviewed %d times and has the outcome %q", reviewed, task.ReviewOutcome)
			}
		})
	}
}

// Attacks that stand are reported as such even when the review was cut short.
func TestReviewOutcome_OpenAttacksOutweighAnUnfinishedReview(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := newRepo(t)
	a := newAPI(t)
	oneRoundReview(t, a, func(context.Context, string) (string, error) { return oneAttack, nil })
	must(t, os.WriteFile(a.env, []byte("WALLFACER_REVIEW_FORKS=2\nWALLFACER_REVIEW_ROUNDS=1\nWALLFACER_REVIEW_COST_CAP=50\n"), 0o600))
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))
	wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
	a.settle(t)
	task := a.task(t, id)
	if task.ReviewOutcome != store.ReviewAttacks || task.ReviewUnresolved == nil || *task.ReviewUnresolved != 1 {
		t.Errorf("outcome = %q with %v open, want one open attack", task.ReviewOutcome, task.ReviewUnresolved)
	}
}
