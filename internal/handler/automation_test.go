// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// switchOn turns an automation on and waits for the pass that this starts.
// Doing it again starts another pass.
func (a *api) switchOn(t *testing.T, names ...string) {
	t.Helper()
	fields := map[string]bool{}
	for _, name := range names {
		fields[name] = true
	}
	wantReply(t, a.do(http.MethodPut, "/automation", toJSON(t, fields)), http.StatusOK, "")
	a.settle(t)
}

// pausedFor returns why the named watcher is paused, and whether it is.
func (a *api) pausedFor(t *testing.T, watcher string) (string, bool) {
	t.Helper()
	cfg := decode[struct {
		Watchers []struct {
			Name       string `json:"name"`
			Healthy    bool   `json:"healthy"`
			LastReason string `json:"last_reason"`
		} `json:"watcher_health"`
	}](t, a.do(http.MethodGet, "", ""))
	for _, w := range cfg.Watchers {
		if w.Name == watcher {
			return w.LastReason, !w.Healthy
		}
	}
	t.Fatalf("no watcher named %s", watcher)
	return "", false
}

func (a *api) status(t *testing.T, id uuid.UUID) store.TaskStatus {
	t.Helper()
	return a.task(t, id).Status
}

// newUnrelated creates a repository that shares no commit with any other.
func newUnrelated(t *testing.T) string {
	t.Helper()
	return testrepo.New(t, "other.txt", "other\n")
}

// With one free slot the task that holds up others goes first, then the lower
// position, then the older one.
func TestAutomation_StartsTheMostBlockingTaskFirst(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	create := func(position int, deps ...string) uuid.UUID {
		t.Helper()
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", DependsOn: deps})
		must(t, err)
		must(t, a.s.UpdateTaskPosition(t.Context(), task.ID, position))
		waitForClock(t)
		return task.ID
	}
	older, newer, low, blocking := create(5), create(5), create(1), create(9)
	last := create(0, blocking.String())
	for _, want := range []uuid.UUID{blocking, last, low, older, newer} {
		a.switchOn(t, "autoimplement")
		if got := a.status(t, want); got != store.TaskStatusInProgress {
			t.Fatalf("status = %s, want this task to be started next", got)
		}
		if n := len(a.r.RunCalls()); a.s.CountRegularInProgress() != 1 {
			t.Fatalf("%d tasks run at once (%d started), want 1", a.s.CountRegularInProgress(), n)
		}
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), want, store.TaskStatusDone))
	}
}

// A task that a person starts while there is no room starts as soon as there is: on the next
// server too, although the workspace starts none by itself, and whatever its date and what it
// depends on. The first one is first, and one that they took back stays.
func TestAutomation_StartsWhatAPersonHasQueued(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	create := func(opts store.TaskCreateOptions) uuid.UUID {
		t.Helper()
		opts.Prompt = "p"
		task, err := a.s.CreateTaskWithOptions(t.Context(), opts)
		must(t, err)
		return task.ID
	}
	busy, open := a.seed(t, store.TaskStatusInProgress, "s"), a.seed(t, store.TaskStatusBacklog, "")
	first := create(store.TaskCreateOptions{DependsOn: []string{open.String()}, ScheduledAt: new(time.Now().Add(time.Hour))})
	taken, second := create(store.TaskCreateOptions{}), create(store.TaskCreateOptions{})
	due := create(store.TaskCreateOptions{ScheduledAt: new(time.Now())}) // starts by itself
	must(t, errors.Join(a.s.UpdateTaskPosition(t.Context(), due, -200), a.s.UpdateTaskPosition(t.Context(), second, -100)))
	for _, id := range []uuid.UUID{first, taken, second} {
		waitForClock(t)
		wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusOK, `"queued_at":"`)
	}
	wantReply(t, a.patch(taken, `{"status":"backlog"}`), http.StatusOK, `"status":"backlog"`)
	if at := a.task(t, taken).QueuedAt; at != nil {
		t.Errorf("the task is still queued, at %v", at)
	}

	next := a.restart(t)
	next.openStore(t)
	next.automate(t)
	for _, step := range []struct{ ends, starts uuid.UUID }{{busy, first}, {first, second}, {second, due}} {
		if n := next.s.CountRegularInProgress(); n != 1 {
			t.Fatalf("%d tasks run at once, want 1", n)
		}
		must(t, next.s.ForceUpdateTaskStatus(t.Context(), step.ends, store.TaskStatusDone))
		waittest.For(t, waitLimit, func() bool { return slices.Contains(next.r.RunCalls(), step.starts) })
	}
	if got := next.r.RunCalls(); !slices.Equal(got, []uuid.UUID{first, second, due}) {
		t.Errorf("%v have started, want %s, %s and then %s", got, first, second, due)
	}
}

// Automation starts as many tasks as may run at once, in one pass.
func TestAutomation_FillsTheLimitAndNoMore(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	must(t, os.WriteFile(a.env, []byte("WALLFACER_MAX_PARALLEL=2\n"), 0o600))
	for range 5 {
		a.seed(t, store.TaskStatusBacklog, "")
	}
	for range 2 {
		a.switchOn(t, "autoimplement")
		if n := a.r.started(); n != 2 {
			t.Fatalf("%d tasks were started, want 2", n)
		}
	}
}

func TestAutomation_StartContinuesASession(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "sess-1")
	a.switchOn(t, "autoimplement")
	if run, _ := a.r.run(id); run.session != "sess-1" || run.prompt != "add a parser" {
		t.Errorf("run = %+v, want the task's prompt in sess-1", run)
	}
	if !a.hasEvent(t, id, store.EventTypeStateChange, string(store.TriggerAutoPromote)) {
		t.Error("the start is not attributed to the automation")
	}
}

// While agents cannot be started at all, tasks stay in the backlog instead of
// failing one after the other.
func TestAutomation_StartsNothingWhileAgentsCannotRun(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.r.circuitOpen.Store(true)
	id := a.seed(t, store.TaskStatusBacklog, "")
	a.switchOn(t, "autoimplement")
	if a.status(t, id) != store.TaskStatusBacklog || a.r.started() != 0 {
		t.Errorf("status = %s with %d runs, want the task untouched", a.status(t, id), a.r.started())
	}
}

// The first agent after such a time is a trial, and only one task is its.
func TestAutomation_StartsOneTaskAsATrial(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	must(t, os.WriteFile(a.env, []byte("WALLFACER_MAX_PARALLEL=3\n"), 0o600))
	a.r.circuitTry = true
	a.seed(t, store.TaskStatusBacklog, "")
	a.seed(t, store.TaskStatusBacklog, "")
	a.switchOn(t, "autoimplement")
	if n := a.r.started(); n != 1 {
		t.Errorf("%d tasks were started, want one", n)
	}
	a.r.circuitTry = false
	a.switchOn(t, "autoimplement")
	if n := a.r.started(); n != 2 {
		t.Errorf("%d tasks were started, want both once agents can run again", n)
	}
}

// A task whose test failed goes on with the test's feedback, even when no slot
// is free, until it has failed too often in a row.
func TestAutomation_FailedTestSendsTheTaskBack(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.seed(t, store.TaskStatusInProgress, "")
	failed := func(session string, times int) uuid.UUID {
		t.Helper()
		id := a.seed(t, store.TaskStatusWaiting, session)
		a.failTests(t, id, "signs are not read", times)
		return id
	}
	resumed, noSession, tooOften := failed("sess-1", 1), failed("", 1), failed("sess-2", 3)
	a.switchOn(t, "autoimplement")

	if run, _ := a.r.run(resumed); run != (agentRun{"signs are not read", "sess-1"}) {
		t.Errorf("run = %+v, want the feedback in sess-1", run)
	}
	if !a.hasEvent(t, resumed, store.EventTypeSystem, "Automation sent the agent what the test said") {
		t.Error("it is not recorded that automation went on")
	}
	// The watcher looks at the task again, and says it only once.
	a.switchOn(t, "autoimplement")
	events, err := a.s.GetEvents(t.Context(), tooOften)
	must(t, err)
	said := 0
	for _, e := range events {
		if strings.Contains(string(e.Data), "The test failed 3 times in a row") {
			said++
		}
	}
	if said != 1 {
		t.Errorf("the history of the task that failed too often has the reason %d times, want it once", said)
	}
	for name, id := range map[string]uuid.UUID{"without a session": noSession, "that failed too often": tooOften} {
		if got := a.status(t, id); got != store.TaskStatusWaiting {
			t.Errorf("a task %s is %s, want it to wait for a person", name, got)
		}
	}
}

// An automation that cannot store its change pauses, says why, and leaves the
// next task alone.
func TestAutomation_PausesWhenItsChangeCannotBeStored(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	cases := []struct {
		toggle, watcher string
		saves           int
		seed            func(*api) uuid.UUID
	}{
		{"autoimplement", "auto-promote", 0, func(a *api) uuid.UUID { return a.seed(t, store.TaskStatusBacklog, "") }},
		{"autoimplement", "auto-promote", 0, func(a *api) uuid.UUID {
			id := a.seed(t, store.TaskStatusWaiting, "sess-1")
			a.failTests(t, id, "signs are not read", 1)
			return id
		}},
		{"autotest", "auto-test", 0, func(a *api) uuid.UUID { return a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo) }},
		{"autotest", "auto-test", 1, func(a *api) uuid.UUID { return a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo) }},
		{"autosubmit", "auto-submit", 0, func(a *api) uuid.UUID { return a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo) }},
	}
	for _, tc := range cases {
		t.Run(tc.watcher, func(t *testing.T) {
			a := newAPI(t)
			tc.seed(a)
			a.b.failSavesAfter(tc.saves)
			a.switchOn(t, tc.toggle)
			if reason, paused := a.pausedFor(t, tc.watcher); !paused || reason != "disk full" {
				t.Fatalf("paused = %v for %q, want a pause because the disk is full", paused, reason)
			}
			a.b.failSavesAfter(-1)
			next := tc.seed(a)
			before := a.status(t, next)
			a.switchOn(t, tc.toggle)
			if got := a.status(t, next); got != before || a.r.started() != 0 {
				t.Errorf("status = %s with %d runs, want nothing to happen during the pause", got, a.r.started())
			}
		})
	}
}

// What went well in the same pass does not end the pause after what did not.
func TestAutomation_PausesAlsoWhenTheNextTaskIsSubmitted(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t)
	for range 2 {
		a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo)
	}
	a.b.failOneSaveAfter(0)
	a.switchOn(t, "autosubmit")
	if reason, paused := a.pausedFor(t, "auto-submit"); !paused || len(a.r.Landing()) != 1 {
		t.Errorf("paused = %v for %q after %d landings, want a pause after one", paused, reason, len(a.r.Landing()))
	}
}

// A task whose test could not be started waits as before, and can be tested.
func TestTest_ThatDidNotStartCanStartLater(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	for name, start := range map[string]func(*api, uuid.UUID){
		"by a person":   func(a *api, id uuid.UUID) { a.post(id, "/test", "") },
		"by automation": func(a *api, _ uuid.UUID) { a.switchOn(t, "autotest") },
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo)
			a.b.failOneSaveAfter(1)
			start(a, id)
			if task := a.task(t, id); task.Status != store.TaskStatusWaiting || task.IsTestRun || a.r.started() != 0 {
				t.Fatalf("status = %s, tested = %v, want a task that waits as before", task.Status, task.IsTestRun)
			}
			wantReply(t, a.post(id, "/test", ""), http.StatusOK, "testing")
		})
	}
}

// The test agent is started for finished work that is up to date. Work that is
// behind, or cannot be compared, is left for later.
func TestAutomation_TestsWorkThatIsUpToDate(t *testing.T) {
	t.Parallel()
	repo, _ := newClone(t)
	ready, behind := addWorktree(t, repo, "task/ready"), addWorktree(t, repo, "task/behind")
	commitFile(t, repo, "new.txt", "new\n")
	git(t, ready, "merge", "-q", "main")
	commitFile(t, ready, "parser.go", "package parser\n")
	git(t, repo, "push", "-q", "origin", "main")

	a := newAPI(t)
	want := a.seedWith(t, store.TaskStatusBacklog, "sess-1", repo, ready)
	wantReply(t, a.patch(want, `{"criteria":"numbers are read"}`), http.StatusOK, "")
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), want, store.TaskStatusWaiting))
	skipped := map[string]uuid.UUID{
		"behind":               a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, behind),
		"in an unrelated tree": a.seedWith(t, store.TaskStatusWaiting, "sess-3", repo, newUnrelated(t)),
		"without a worktree":   a.seed(t, store.TaskStatusWaiting, "sess-4"),
	}
	a.switchOn(t, "autotest")

	run, _ := a.r.run(want)
	for _, text := range []string{"add a parser", "parser added", "numbers are read", "git diff --stat"} {
		if !strings.Contains(run.prompt, text) {
			t.Errorf("the test prompt lacks %q", text)
		}
	}
	if got := a.task(t, want); !got.IsTestRun || got.Status != store.TaskStatusInProgress {
		t.Errorf("task is %s, test run = %v, want a running test", got.Status, got.IsTestRun)
	}
	for name, id := range skipped {
		if got := a.status(t, id); got != store.TaskStatusWaiting {
			t.Errorf("a task %s is %s, want it to wait", name, got)
		}
	}
}

// Finished work is committed without a person once it is up to date and free of
// conflicts.
func TestAutomation_SubmitsFinishedWork(t *testing.T) {
	t.Parallel()
	t.Run("in a session", func(t *testing.T) { submitsFinishedWork(t, "sess-1") })
	t.Run("without a session", func(t *testing.T) { submitsFinishedWork(t, "") })
}

func submitsFinishedWork(t *testing.T, session string) {
	repo, _ := newClone(t)
	ready, conflict, unreadable := addWorktree(t, repo, "task/ready"), addWorktree(t, repo, "task/conflict"), addWorktree(t, repo, "task/unreadable")
	commitFile(t, conflict, "file.txt", "mine\n")
	git(t, conflict, "branch", "theirs", "main")
	git(t, conflict, "checkout", "-q", "theirs")
	commitFile(t, conflict, "file.txt", "theirs\n")
	git(t, conflict, "checkout", "-q", "task/conflict")
	mergeWithConflict(t, conflict, "theirs")
	index := git(t, unreadable, "rev-parse", "--git-path", "index")
	must(t, os.WriteFile(index, []byte("no index"), 0o600))

	a := newAPI(t)
	want := a.seedWith(t, store.TaskStatusWaiting, session, repo, ready)
	must(t, a.s.UpdateTaskResult(t.Context(), want, "parser added", session, "end_turn", 1))
	waiting := map[string]uuid.UUID{
		"with a conflict":       a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, conflict),
		"in an unreadable tree": a.seedWith(t, store.TaskStatusWaiting, "sess-3", repo, unreadable),
		"in an unrelated tree":  a.seedWith(t, store.TaskStatusWaiting, "sess-4", repo, newUnrelated(t)),
	}
	a.switchOn(t, "autosubmit")

	if got := a.status(t, want); got != store.TaskStatusCommitting || !slices.Equal(a.r.Landing(), []uuid.UUID{want}) {
		t.Errorf("status = %s, and %v land, want the finished task alone", got, a.r.Landing())
	}
	for name, id := range waiting {
		if got := a.status(t, id); got != store.TaskStatusWaiting {
			t.Errorf("a task %s is %s, want it to wait", name, got)
		}
	}
}

// TestAutomation_LeavesWhatWasNotCheckedToThePerson although the test has passed: the task waits,
// it and the notice say why, and only the person can accept it.
func TestAutomation_LeavesWhatWasNotCheckedToThePerson(t *testing.T) {
	shown := evidence.Entry{Given: 1, Says: "It parses", By: evidence.Output, Run: "tally parse", After: "ok"}
	old := shown
	old.Old = true
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		wantReply(t, a.do(http.MethodPut, "/automation", `{"autosubmit":true}`), http.StatusOK, "")
		repo := newRepo(t)
		for name, test := range map[string]struct {
			criteria string
			shows    []evidence.Entry
			count    evidence.Count
		}{
			"all of it":            {"It parses", []evidence.Entry{shown}, evidence.Count{Shown: 1}},
			"not what it found":    {"It parses", []evidence.Entry{shown, {Says: "It is fast", By: evidence.None}}, evidence.Count{Shown: 1, NotChecked: 1}},
			"before a change":      {"It parses", []evidence.Entry{old}, evidence.Count{NotChecked: 1}},
			"nothing of its agent": {"It parses\nIt is fast", nil, evidence.Count{NotChecked: 2}},
			"nothing at all":       {"", nil, evidence.Count{Nothing: true}},
		} {
			id := a.seed(t, store.TaskStatusBacklog, "sess-1")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: repo}, "task/x"))
			must(t, a.s.EditTask(t.Context(), id, store.TaskEdit{Criteria: &test.criteria}))
			must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
			if test.shows != nil {
				must(t, a.s.KeepEvidence(t.Context(), id, test.shows, nil))
			}
			must(t, a.s.UpdateTaskTestRun(t.Context(), id, false, "pass"))
			must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
			time.Sleep(aMoment)

			task := a.task(t, id)
			if task.Evidence != test.count {
				t.Errorf("%s: the task has %+v, want %+v", name, task.Evidence, test.count)
			}
			if !test.count.LacksSomething() {
				if task.Status != store.TaskStatusCommitting {
					t.Errorf("%s: the task is %s", name, task.Status)
				}
				wantTold(t, told())
				continue
			}
			if task.Status != store.TaskStatusWaiting {
				t.Errorf("%s: the task is %s", name, task.Status)
			}
			what := "Some requirements were"
			if test.count.Nothing {
				what = "The changes were"
			}
			wantTold(t, told(), notice.Notice{
				Title: "add a parser", Text: what + " not checked. Have the agent check them, or merge the work · parser", Path: "/board?task=" + id.String(), Workspace: a.ws,
			})
			wantReply(t, a.post(id, "/done", ""), http.StatusOK, "ok")
		}
	})
}

// A test that ended without an answer says nothing about the work. No
// automation acts on it, while each acts on the task beside it.
func TestAutomation_LeavesATestWithoutAnAnswerToThePerson(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ toggle, verdict string }{
		{"autotest", ""}, {"autosubmit", "pass"}, {"autoimplement", "fail"},
	} {
		t.Run(tc.toggle, func(t *testing.T) {
			repo := newRepo(t)
			a := newAPI(t)
			tested := func(branch, session, verdict string) uuid.UUID {
				t.Helper()
				id := a.seedWith(t, store.TaskStatusWaiting, session, repo, addWorktree(t, repo, branch))
				a.failTests(t, id, "found by an earlier test", 1)
				must(t, a.s.UpdateTaskTestRun(t.Context(), id, false, verdict))
				return id
			}
			unanswered, control := tested("task/unanswered", "sess-1", "unknown"), tested("task/control", "sess-2", tc.verdict)
			a.switchOn(t, tc.toggle)
			if got := a.status(t, control); got == store.TaskStatusWaiting {
				t.Errorf("a task with the verdict %q still waits", tc.verdict)
			}
			if got := a.task(t, unanswered); got.Status != store.TaskStatusWaiting || got.IsTestRun || got.LastTestResult != "unknown" {
				t.Errorf("status %s, testing %v, verdict %q, want the task untouched", got.Status, got.IsTestRun, got.LastTestResult)
			}
		})
	}
}

// mergeWithConflict merges a branch that conflicts and leaves the conflict.
func mergeWithConflict(t *testing.T, dir, branch string) {
	t.Helper()
	if out, err := gitCommand(dir, "merge", "-q", branch).CombinedOutput(); err == nil {
		t.Fatalf("the merge of %s has no conflict: %s", branch, out)
	}
}

// Work that was accepted and could not land stays with its person. Automation does
// not accept it again, or it would go around in circles.
func TestAutomation_LeavesWorkThatCouldNotLand(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo)
	a.switchOn(t, "autosubmit")
	if got := a.status(t, id); got != store.TaskStatusCommitting {
		t.Fatalf("status = %s, want the work accepted", got)
	}
	must(t, a.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemRefused, Text: "The remote does not take it."}))
	a.settle(t)
	a.switchOn(t, "autosubmit")
	if got := a.task(t, id); got.Status != store.TaskStatusWaiting || got.Landing == nil || got.Landing.Stop == nil {
		t.Errorf("status %s with landing %+v, want the task waiting with the reason", got.Status, got.Landing)
	}
}

// With reviews on, only a review without open attacks lets work be submitted,
// and the test agent is not used for the same work.
func TestAutomation_ReviewDecidesWhatIsSubmitted(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := newRepo(t)
	clean, attacked := addWorktree(t, repo, "task/clean"), addWorktree(t, repo, "task/attacked")
	commitFile(t, attacked, "attack.txt", "x\n")
	a := newAPI(t)
	oneRoundReview(t, a, func(_ context.Context, cwd string) (string, error) {
		if _, err := os.Stat(filepath.Join(cwd, "attack.txt")); err == nil {
			return oneAttack, nil
		}
		return noAttacks, nil
	})
	good := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, clean)
	bad := a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, attacked)
	a.switchOn(t, "review")
	a.switchOn(t, "autotest", "autosubmit")
	if got := a.status(t, good); got != store.TaskStatusCommitting {
		t.Errorf("work with a clean review is %s, want it accepted", got)
	}
	if got := a.status(t, bad); got != store.TaskStatusWaiting {
		t.Errorf("work with an open attack is %s, want it to wait for a person", got)
	}
	if n := len(a.r.RunCalls()); n != 0 {
		t.Errorf("%d test agents started although reviews are on", n)
	}
}

func TestAutomation_ReviewPausesAfterAFailure(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := newRepo(t)
	a := newAPI(t)
	calls := 0
	oneRoundReview(t, a, func(context.Context, string) (string, error) { calls++; return "", errDiskFull })
	a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))
	a.switchOn(t, "review")
	if reason, paused := a.pausedFor(t, "auto-review"); !paused || !strings.Contains(reason, "disk full") {
		t.Fatalf("paused = %v for %q, want a pause with the cause", paused, reason)
	}
	a.switchOn(t, "review")
	if calls != 1 {
		t.Errorf("the critic was asked %d times, want 1", calls)
	}
}

// Waiting work that fell behind its origin is brought up to date in its session.
// Work that cannot be compared is skipped, and an origin that cannot be reached
// is noted on the task.
func TestAutomation_SyncsWorkThatFellBehind(t *testing.T) {
	t.Parallel()
	repo, _ := newClone(t)
	behind, current := addWorktree(t, repo, "task/behind"), addWorktree(t, repo, "task/current")
	commitFile(t, repo, "new.txt", "new\n")
	git(t, repo, "push", "-q", "origin", "main")
	git(t, current, "merge", "-q", "main")
	offline, origin := newClone(t)
	offlineWT := addWorktree(t, offline, "task/offline")
	must(t, os.RemoveAll(origin))

	a := newAPI(t)
	want := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, behind)
	unreachable := a.seedWith(t, store.TaskStatusWaiting, "sess-2", offline, offlineWT)
	skipped := map[string]uuid.UUID{
		"that is up to date":         a.seedWith(t, store.TaskStatusWaiting, "sess-3", repo, current),
		"without its worktree":       a.seedWith(t, store.TaskStatusWaiting, "sess-4", repo, filepath.Join(t.TempDir(), "gone")),
		"in a folder without git":    a.seedWith(t, store.TaskStatusWaiting, "sess-5", repo, t.TempDir()),
		"in an unrelated tree":       a.seedWith(t, store.TaskStatusWaiting, "sess-6", repo, newUnrelated(t)),
		"with an unreachable origin": unreachable,
	}
	a.switchOn(t, "autosync")

	if !a.r.wasSynced(want) {
		t.Errorf("the task that is behind was not synced")
	}
	if !a.hasEvent(t, want, store.EventTypeStateChange, string(store.TriggerSync)) {
		t.Error("the sync is not recorded")
	}
	for name, id := range skipped {
		if a.r.wasSynced(id) || a.status(t, id) != store.TaskStatusWaiting {
			t.Errorf("a task %s was synced", name)
		}
	}
	if got := a.task(t, unreachable); got.LastFetchErrorAt == nil || !strings.Contains(got.LastFetchError, "git fetch: ") {
		t.Errorf("fetch error = %q at %v, want it on the task", got.LastFetchError, got.LastFetchErrorAt)
	}
}

// answersWith has the remote of a repository run a script in place of git, with the
// questions to it as lines in the file that is returned.
func answersWith(t *testing.T, repo, script string) (asked func() int) {
	t.Helper()
	dir := filepath.ToSlash(t.TempDir())
	must(t, os.WriteFile(dir+"/answer.sh", []byte("echo asked >> '"+dir+"/asked'\n"+script+"\n"), 0o600))
	git(t, repo, "config", "remote.origin.uploadpack", "sh '"+dir+"/answer.sh'")
	return func() int {
		lines, err := os.ReadFile(dir + "/asked")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
		return strings.Count(string(lines), "\n")
	}
}

// One answer of a remote is for all tasks of its repository, also when it is an error.
func TestAutomation_AsksARemoteOnceForAllTasks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		script string
		fails  bool
	}{
		"it answers":         {script: `exec git-upload-pack "$@"`},
		"it does not answer": {script: "exit 1", fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			repo, _ := newClone(t)
			asked := answersWith(t, repo, tc.script)
			var tasks []uuid.UUID
			for _, branch := range []string{"task/a", "task/b", "task/c"} {
				tasks = append(tasks, a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, branch)))
			}
			a.switchOn(t, "autosync")
			if n := asked(); n != 1 {
				t.Errorf("the remote was asked %d times, want once", n)
			}
			for _, id := range tasks {
				if got := a.task(t, id).LastFetchErrorAt; (got != nil) != tc.fails {
					t.Errorf("a task has a failed fetch at %v, want that it failed = %v", got, tc.fails)
				}
			}
		})
	}
}

// A server that stops does not wait for a remote that takes its time, and asks no other one.
func TestAutomation_StopsWhileARemoteDoesNotAnswer(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	var asked []func() int
	var tasks []uuid.UUID
	for range 2 {
		repo, _ := newClone(t)
		asked = append(asked, answersWith(t, repo, "exec sleep 60"))
		tasks = append(tasks, a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a")))
	}
	wantReply(t, a.do(http.MethodPut, "/automation", `{"autosync":true}`), http.StatusOK, "")
	total := func() int { return asked[0]() + asked[1]() }
	waittest.For(t, waitLimit, func() bool { return total() == 1 })

	a.h.Close()
	a.settle(t)
	if n := total(); n != 1 {
		t.Errorf("%d remotes were asked, want none after the stop", n)
	}
	for _, id := range tasks {
		if got := a.task(t, id); got.LastFetchError != "" {
			t.Errorf("a task has the error %q of a fetch that was stopped", got.LastFetchError)
		}
	}
}

func TestAutomation_SyncPausesWhenItCannotBeStored(t *testing.T) {
	t.Parallel()
	repo, _ := newClone(t)
	wt := addWorktree(t, repo, "task/behind")
	commitFile(t, repo, "new.txt", "new\n")
	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt)
	a.b.failSavesAfter(0)
	a.switchOn(t, "autosync")
	if reason, paused := a.pausedFor(t, "auto-sync"); !paused || reason != "disk full" {
		t.Errorf("paused = %v for %q, want a pause with the cause", paused, reason)
	}
	if a.r.wasSynced(id) {
		t.Error("the sync started although it could not be stored")
	}
}

// Failures that are known to pass by themselves are tried again, others are
// left for a person.
func TestAutomation_RetriesPassingFailures(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	failed := func(cat store.FailureCategory) uuid.UUID {
		t.Helper()
		id := a.seed(t, store.TaskStatusFailed, "sess-1")
		must(t, a.s.SetTaskFailureCategory(t.Context(), id, cat))
		return id
	}
	final := failed(store.FailureCategoryBudget)
	passing := failed(store.FailureCategoryWorktree)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	a.h.StartAutomation(ctx)
	waittest.For(t, waitLimit, func() bool { return a.status(t, passing) == store.TaskStatusInProgress })
	cancel()
	a.settle(t)
	if !a.hasEvent(t, passing, store.EventTypeStateChange, string(store.TriggerAutoRetry)) {
		t.Error("the history of the task does not say that it was tried again")
	}
	if got := a.status(t, final); got != store.TaskStatusFailed {
		t.Errorf("status = %s, want a failure of this kind to stay", got)
	}
}

// A failure that keeps coming back is retried a few times and then left for a
// person, whose own retry grants the task a new round.
func TestAutomation_StopsRetryingAFailureThatStays(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		failures []store.FailureCategory // one for each run
	}{
		{"of one kind", []store.FailureCategory{
			store.FailureCategoryContainerCrash, store.FailureCategoryContainerCrash, store.FailureCategoryContainerCrash,
		}},
		{"of several kinds", []store.FailureCategory{
			store.FailureCategorySyncError, store.FailureCategorySyncError, store.FailureCategoryContainerCrash, store.FailureCategoryContainerCrash,
		}},
		{"of the worktree", []store.FailureCategory{store.FailureCategoryWorktree, store.FailureCategoryWorktree}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusBacklog, "sess-1")
			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			a.h.StartAutomation(ctx)
			fail := func(cat store.FailureCategory) {
				t.Helper()
				must(t, a.s.SetTaskFailureCategory(ctx, id, cat))
				must(t, a.s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusFailed))
			}
			retried := func(round int) {
				t.Helper()
				waittest.For(t, waitLimit, func() bool {
					task := a.task(t, id)
					return task.Status == store.TaskStatusInProgress && len(task.RetryHistory) == round
				})
			}

			last := len(tc.failures) - 1
			for i, cat := range tc.failures[:last] {
				fail(cat)
				retried(i + 1)
				if got := a.task(t, id).AutoRetryCount; got != i+1 {
					t.Fatalf("after %d retries the task counts %d", i+1, got)
				}
			}
			fail(tc.failures[last])
			// The answer to a second task shows that the watcher has seen the first.
			other := a.seed(t, store.TaskStatusFailed, "")
			must(t, a.s.SetTaskFailureCategory(ctx, other, store.FailureCategoryWorktree))
			waittest.For(t, waitLimit, func() bool { return a.status(t, other) == store.TaskStatusInProgress })
			if got := a.status(t, id); got != store.TaskStatusFailed {
				t.Fatalf("status = %s, want the task left for a person after %d retries", got, last)
			}
			must(t, a.s.ForceUpdateTaskStatus(ctx, other, store.TaskStatusCancelled)) // there is room for one

			if rec := a.patch(id, `{"status":"backlog"}`); rec.Code != http.StatusOK {
				t.Fatalf("retry by a person: %d %s", rec.Code, rec.Body)
			}
			rounds := len(a.task(t, id).RetryHistory)
			fail(tc.failures[last])
			retried(rounds + 1)
			cancel()
			a.settle(t)
		})
	}
}

// Crashes are not retried while no agent can be started at all.
func TestAutomation_RetriesNoCrashWhileAgentsCannotRun(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.r.circuitOpen.Store(true)
	crashed := a.seed(t, store.TaskStatusFailed, "")
	must(t, a.s.SetTaskFailureCategory(t.Context(), crashed, store.FailureCategoryContainerCrash))
	unsynced := a.seed(t, store.TaskStatusFailed, "")
	must(t, a.s.SetTaskFailureCategory(t.Context(), unsynced, store.FailureCategorySyncError))
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	a.h.StartAutomation(ctx)
	waittest.For(t, waitLimit, func() bool { return a.task(t, unsynced).AutoRetryCount == 1 })
	cancel()
	a.settle(t)
	if got := a.status(t, crashed); got != store.TaskStatusFailed {
		t.Errorf("status = %s, want the crashed task left alone", got)
	}
}

// The end of such a time changes no task, and a crash is retried after it all the same.
func TestAutomation_RetriesACrashOnceAgentsCanRunAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newAPI(t)
		a.r.circuitOpen.Store(true)
		crashed := a.seed(t, store.TaskStatusFailed, "")
		must(t, a.s.SetTaskFailureCategory(t.Context(), crashed, store.FailureCategoryContainerCrash))
		a.automate(t)
		synctest.Wait()
		if got := a.status(t, crashed); got != store.TaskStatusFailed {
			t.Fatalf("status = %s although no agent can run", got)
		}
		a.r.circuitOpen.Store(false)
		time.Sleep(constants.AutoPromoteInterval)
		synctest.Wait()
		if got := a.task(t, crashed).AutoRetryCount; got != 1 {
			t.Errorf("the task was retried %d times, want once", got)
		}
	})
}
