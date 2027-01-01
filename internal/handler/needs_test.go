// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// aMoment is enough for the watcher to see a change.
const aMoment = 10 * time.Second

// listens has a person want to be told what the settings name. told returns what they
// were told since it was asked last.
func (a *api) listens(t *testing.T, settings string) (told func() []notice.Notice) {
	t.Helper()
	notices := make(chan notice.Notice, 16)
	a.app.SetCrier(func(_ context.Context, n notice.Notice) { notices <- n })
	wantReply(t, a.do(http.MethodPut, "/api/env", settings), http.StatusNoContent, "")
	return func() (told []notice.Notice) {
		for len(notices) > 0 {
			told = append(told, <-notices)
		}
		return told
	}
}

// waits runs a test on a workspace whose person wants to be told when work waits for
// them. Its clock is not the real one.
func waits(t *testing.T, test func(t *testing.T, a *api, told func() []notice.Notice)) {
	t.Helper()
	waitsUnder(t, nil, test)
}

// waitsUnder is waits where something is set up before the server begins to work by itself, as
// the rules of an organization are.
func waitsUnder(t *testing.T, first func(t *testing.T, a *api), test func(t *testing.T, a *api, told func() []notice.Notice)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		if first != nil {
			first(t, a)
		}
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"name":"parser"}`), http.StatusOK, "")
		told := a.listens(t, `{"notify_waiting":true}`)
		a.automate(t)
		time.Sleep(aMoment)
		test(t, a, told)
	})
}

func wantTold(t *testing.T, got []notice.Notice, want ...notice.Notice) {
	t.Helper()
	if !reflect.DeepEqual(got, want) && len(got)+len(want) > 0 {
		t.Errorf("the person is told:\n %+v\nwant:\n %+v", got, want)
	}
}

// hookEnds has a hook run on the finished work of a task.
func hookEnds(how hooks.Outcome) func(ctx context.Context, s *store.Store, id uuid.UUID) error {
	return func(ctx context.Context, s *store.Store, id uuid.UUID) error {
		run, err := s.BeginHook(ctx, id, store.HookRun{Name: "make test", Moment: hooks.Done, Of: "a", Folder: "/repo"})
		if err != nil {
			return err
		}
		return s.EndHook(ctx, id, run, store.HookEnd{Outcome: how, Outputs: []string{"2 tests"}})
	}
}

// reviewEnds has agents review the finished work of a task.
func reviewEnds(how hooks.Outcome) func(ctx context.Context, s *store.Store, id uuid.UUID) error {
	return func(ctx context.Context, s *store.Store, id uuid.UUID) error {
		task, err := s.GetTask(ctx, id)
		if err != nil {
			return err
		}
		return endReview(ctx, s, task, how)
	}
}

func TestNeeds_WhyATaskWaits(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		status  store.TaskStatus
		becomes func(ctx context.Context, s *store.Store, id uuid.UUID) error
		why     string // and what to do; empty when the person is told nothing
	}{
		"waits":                 {status: store.TaskStatusWaiting, why: "Waiting for you. Read the agent's answer"},
		"failed":                {status: store.TaskStatusFailed, why: "The task failed. See why, then retry it"},
		"runs":                  {status: store.TaskStatusInProgress},
		"done":                  {status: store.TaskStatusDone},
		"a hook failed":         {status: store.TaskStatusWaiting, why: "“make test” failed. Have the agent fix it, or accept the work", becomes: hookEnds(hooks.Failed)},
		"a hook cannot run":     {status: store.TaskStatusWaiting, why: "“make test” could not run. Run it again, or review the work yourself", becomes: hookEnds(hooks.Impossible)},
		"the hooks have passed": {status: store.TaskStatusWaiting, why: "Waiting for you. Read the agent's answer", becomes: hookEnds(hooks.Passed)},
		"the agent hung": {status: store.TaskStatusWaiting, why: "The agent did not respond and was stopped. Send it a message to continue", becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			return s.SetTaskFailureCategory(ctx, id, store.FailureCategorySilent)
		}},
		"the server ended": {status: store.TaskStatusWaiting, why: "Wallfacer restarted and the agent was stopped. Select Resume to continue", becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			return s.SetTaskFailureCategory(ctx, id, store.FailureCategoryInterrupted)
		}},
		"review found faults":   {status: store.TaskStatusWaiting, why: "“Review” failed. Have the agent fix it, or accept the work", becomes: reviewEnds(hooks.Failed)},
		"review was impossible": {status: store.TaskStatusWaiting, why: "“Review” could not run. Run it again, or review the work yourself", becomes: reviewEnds(hooks.Impossible)},
		"did not land": {status: store.TaskStatusCommitting, why: "The remote does not take it.", becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			return s.StopLanding(ctx, id, store.LandingStop{Problem: store.ProblemRefused, Text: "The remote does not take it."})
		}},
		"the agent asks": {status: store.TaskStatusWaiting, why: "The agent has a question. Answer it to continue", becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			return s.SetQuestion(ctx, id, "Which one?")
		}},
		"waits for another task": {status: store.TaskStatusWaiting, becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			other, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "other"})
			if err != nil {
				return err
			}
			return s.Send(ctx, id, other.ID, store.Message{ID: uuid.New(), Text: "Is it Find now?", Asks: true})
		}},
		"failed and is tried again": {status: store.TaskStatusFailed, becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			return s.SetTaskFailureCategory(ctx, id, store.FailureCategoryWorktree)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
				id := a.seed(t, test.status, "")
				if test.becomes != nil {
					must(t, test.becomes(t.Context(), a.s, id))
				}
				time.Sleep(aMoment)
				if test.why == "" {
					wantTold(t, told())
					return
				}
				wantTold(t, told(), notice.Notice{Title: "add a parser", Text: test.why + " · parser", Path: "/board?task=" + id.String(), Workspace: a.ws, Waits: true})
				time.Sleep(time.Hour)
				wantTold(t, told())
			})
		})
	}
}

func TestNeeds_AgainAfterTheTaskWentOn(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		id := a.seed(t, store.TaskStatusWaiting, "")
		for range 2 {
			time.Sleep(aMoment)
			if got := told(); len(got) != 1 {
				t.Fatalf("the person is told %+v, want one notice", got)
			}
			must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
			time.Sleep(aMoment)
			must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
		}
	})
}

func TestNeeds_SeveralAreOneNotice(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		a.seed(t, store.TaskStatusWaiting, "")
		a.seed(t, store.TaskStatusFailed, "")
		time.Sleep(aMoment)
		wantTold(t, told(), notice.Notice{Title: "2 things wait for you", Text: "add a parser, add a parser · parser", Path: "/inbox", Workspace: a.ws, Waits: true})
	})
}

// What a host says first has been there before, and is no news. What it says next is.
func TestNeeds_OfAHost(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byPull)
	told := f.listens(t, `{"notify_waiting":true}`)
	review := func(number int, title string) map[string]any {
		return map[string]any{
			"id": title, "number": number, "title": title, "state": "OPEN", "headRefName": title, "author": map[string]any{"login": "bob"},
			"reviewRequests": map[string]any{"nodes": []map[string]any{{"requestedReviewer": map[string]any{"login": "me"}}}},
		}
	}
	// looks has GitHub asked, and then all that waits looked at.
	looks := func() []notice.Notice {
		t.Helper()
		f.connect("me") // forgets what GitHub said before
		f.page(t)
		wantReply(t, f.do(http.MethodPut, "/api/env", `{"notify_waiting":true}`), http.StatusNoContent, "")
		f.settle(t)
		return told()
	}
	f.settle(t)
	f.pulls = []map[string]any{review(7, "old")}
	f.checks[f.commit(t, "a.txt")] = "SUCCESS"
	wantTold(t, looks())
	f.pulls = append(f.pulls, review(9, "new"))
	f.checks[f.commit(t, "b.txt")] = "FAILURE" // of which the person is told with a switch of its own
	got := looks()
	if len(got) != 1 || got[0].Title != "new" || !strings.HasPrefix(got[0].Text, "Waiting for your review · ") || !strings.HasSuffix(got[0].Path, "&number=9") {
		t.Errorf("the person is told %+v", got)
	}
}

// Whoever switches the notices on hears of what comes, and not of all that has waited.
func TestNeeds_OnlyWhatIsNew(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"notify_waiting":false}`), http.StatusNoContent, "")
		a.seed(t, store.TaskStatusWaiting, "")
		time.Sleep(aMoment)
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"notify_waiting":true}`), http.StatusNoContent, "")
		synctest.Wait()
		wantTold(t, told())
		a.seed(t, store.TaskStatusWaiting, "")
		time.Sleep(aMoment)
		if got := told(); len(got) != 1 || got[0].Title != "add a parser" {
			t.Errorf("the person is told %+v, want the new task alone", got)
		}
	})
}

// The person decides about a branch at once. That the remote does not answer often
// ends by itself.
func TestNeeds_NothingLands(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		question runner.Question
		why      string
		after    time.Duration
	}{
		"both have gone on": {question: runner.Question{Branch: "main", Here: 1, Remote: 2}, why: "Local and remote main have diverged. Rebase your commits"},
		"no answer":         {question: runner.Question{Branch: "main", NoAnswer: "timeout"}, why: "The remote is unreachable. Check the network and your access", after: 10 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
				test.question.Folder = "/src/lib"
				a.r.Questions = map[string]*runner.Question{a.folders(t)[0]: &test.question}
				a.seed(t, store.TaskStatusCommitting, "")
				if test.after > 0 {
					time.Sleep(test.after - time.Minute)
					wantTold(t, told())
					time.Sleep(3 * constants.NeedsInterval)
				}
				time.Sleep(aMoment)
				wantTold(t, told(), notice.Notice{Title: "Merging is paused in lib", Text: test.why + " · parser", Path: "/board", Workspace: a.ws, Waits: true})
			})
		})
	}
}

func TestNeeds_ABranchBeginsToFail(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	told := f.listens(t, `{"notify_failing":true}`)
	looks := func() []notice.Notice {
		f.connect("me") // forgets what GitHub said before
		f.switchOn(t, "repair")
		return told()
	}
	first := f.commit(t, "a.txt")
	f.checks = map[string]string{first: "FAILURE"}
	wantTold(t, looks()) // it failed before
	good := f.commit(t, "b.txt")
	f.checks[good] = "SUCCESS"
	wantTold(t, looks())
	bad := f.commit(t, "c.txt")
	f.checks[bad] = "FAILURE"
	want := notice.Notice{Title: "main fails in " + f.only(t).Name, Text: "Since “write c.txt” · " + f.only(t).Name, Path: "/shipping", Workspace: f.ws, Waits: true}
	wantTold(t, looks(), want)
	wantTold(t, looks())
	f.checks[f.commit(t, "d.txt")] = "FAILURE" // which c.txt broke
	wantTold(t, looks())
}

// The checks of work end some time after it has landed, when nobody may look at the
// workspace any more.
func TestNeeds_WatchesTheBranchAfterALanding(t *testing.T) {
	t.Parallel()
	for settings, stays := range map[string]bool{`{"notify_failing":true}`: true, `{"notify_failing":false}`: false} {
		t.Run(settings, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				a := newManagedAPI(t)
				a.listens(t, settings)
				watched := a.in(a.createWorkspace(t, "parser", t.TempDir()))
				a.automate(t)
				id := watched.createTask(t, "add a parser")
				opened, leave, err := a.m.Open(watched.ws)
				must(t, err)
				must(t, opened.Store.UpdateTaskCommitHashes(t.Context(), id, map[string]string{"/src/lib": "c1"}))
				must(t, opened.Store.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusDone))
				must(t, opened.Store.SetTaskArchived(t.Context(), id, true))
				leave()
				isOpen := func() bool { return slices.Contains(a.openWorkspaces(), watched.ws) }

				time.Sleep(3 * constants.BoardIdleTimeout)
				if isOpen() != stays {
					t.Errorf("the workspace is open after the landing: %t, want %t", !stays, stays)
				}
				time.Sleep(3 * time.Hour)
				if isOpen() {
					t.Error("the workspace is still open long after its work has landed")
				}
			})
		})
	}
}
