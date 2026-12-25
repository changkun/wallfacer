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
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

func TestTaskAction_CompleteCommitsTheWork(t *testing.T) {
	cases := []struct {
		name      string
		commitErr error
		status    store.TaskStatus
		event     store.EventType
		text      string
	}{
		{"committed", nil, store.TaskStatusDone, store.EventTypeStateChange, `"to":"done"`},
		{"commit fails", errors.New("hook refused"), store.TaskStatusFailed, store.EventTypeError, "commit failed: hook refused"},
	}
	repo := newRepo(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			a.r.commitErr = tc.commitErr
			id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo)
			wantReply(t, a.post(id, "/done", ""), http.StatusOK, `"ok"`)
			a.settle(t)
			if got := a.task(t, id).Status; got != tc.status {
				t.Errorf("status = %s, want %s", got, tc.status)
			}
			if !a.hasEvent(t, id, tc.event, tc.text) {
				t.Errorf("no %s event with %q", tc.event, tc.text)
			}
			if !a.hasEvent(t, id, store.EventTypeStateChange, `"to":"committing"`) {
				t.Error("the move to committing is not recorded")
			}
		})
	}
}

// The worktrees say whether there is work to commit. Some agents, and fleets
// that work in a fixed sequence, name no session.
func TestTaskAction_CompleteCommitsWhatHasWorktrees(t *testing.T) {
	repo := newRepo(t)
	for _, session := range []string{"", "sess-1"} {
		a := newAPI(t)
		worked := a.seedWith(t, store.TaskStatusWaiting, session, repo, repo)
		wantReply(t, a.post(worked, "/done", ""), http.StatusOK, `"ok"`)
		a.settle(t)
		idle := a.seed(t, store.TaskStatusWaiting, session)
		wantReply(t, a.post(idle, "/done", ""), http.StatusOK, `"ok"`)
		if got := a.r.CommitCallsSnapshot(); !slices.Equal(got, []uuid.UUID{worked}) {
			t.Errorf("session %q: committed %v, want only the task with a worktree", session, got)
		}
		if a.status(t, worked) != store.TaskStatusDone || a.status(t, idle) != store.TaskStatusDone {
			t.Errorf("session %q: %s and %s, want both done", session, a.status(t, worked), a.status(t, idle))
		}
	}
}

// Work can only be committed from worktrees that are there.
func TestTaskAction_CompleteNeedsWorktrees(t *testing.T) {
	repo := newRepo(t)
	cases := []struct {
		name, worktree string
		ensureErr      error
		code           int
		text           string
	}{
		{"never created", "", nil, http.StatusConflict, "task worktree missing for: " + repo},
		{"removed", filepath.Join(t.TempDir(), "gone"), nil, http.StatusConflict, "task worktree missing for: " + repo},
		{"not a git repository", t.TempDir(), nil, http.StatusConflict, "task worktree missing for: " + repo},
		{"cannot be restored", "", errors.New("branch is gone"), http.StatusInternalServerError, "branch is gone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			a.r.ensureErr = tc.ensureErr
			id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, tc.worktree)
			wantReply(t, a.post(id, "/done", ""), tc.code, tc.text)
			if got := a.task(t, id).Status; got != store.TaskStatusWaiting {
				t.Errorf("status = %s, want it to stay waiting", got)
			}
			if a.r.started() != 0 {
				t.Error("a commit started without a worktree")
			}
		})
	}
}

// The test agent starts in a session of its own and is told what was asked,
// what was reported and what changed.
func TestTaskAction_TestPromptDescribesTheWork(t *testing.T) {
	repo := newRepo(t)
	wt := addWorktree(t, repo, "task/a")
	commitFile(t, wt, "parser.go", "package parser\n")

	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusBacklog, "sess-1", repo, wt)
	wantReply(t, a.patch(id, `{"criteria":"numbers are read"}`), http.StatusOK, "")
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	prompt := func(body string) string {
		t.Helper()
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
		wantReply(t, a.post(id, "/test", body), http.StatusOK, "testing")
		run, ok := a.r.run(id)
		if !ok || run.session != "" {
			t.Fatalf("run = %+v (%v), want one in a new session", run, ok)
		}
		return run.prompt
	}

	got := prompt("")
	for _, want := range []string{"add a parser", "parser added", "numbers are read", "+package parser"} {
		if !strings.Contains(got, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	got = prompt(`{"criteria":"signs are read"}`)
	if !strings.Contains(got, "signs are read") || strings.Contains(got, "numbers are read") {
		t.Error("criteria of the request do not replace those of the task")
	}

	// With several repositories each diff is named after its own, and a long
	// diff is cut.
	other := newRepo(t)
	otherWT := addWorktree(t, other, "task/b")
	commitFile(t, otherWT, "big.txt", strings.Repeat("0123456789\n", 3000))
	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: wt, other: otherWT, t.TempDir(): t.TempDir()}, "task/a"))
	got = prompt("")
	if !strings.Contains(got, "# "+filepath.Base(other)+"\n") {
		t.Error("the diff does not name the repository")
	}
	if !strings.Contains(got, "(diff truncated)") {
		t.Error("the long diff is not marked as cut")
	}
	if !a.hasEvent(t, id, store.EventTypeSystem, "Test verification started") {
		t.Error("the start of the test run is not recorded")
	}
}

func TestTaskAction_Refusals(t *testing.T) {
	a := newAPI(t)
	waiting := a.seed(t, store.TaskStatusWaiting, "")
	cases := []struct {
		name, path, body string
		id               uuid.UUID
		code             int
		text             string
	}{
		{"test: malformed", "/test", `{`, waiting, http.StatusBadRequest, "invalid JSON"},
		{"test: unknown task", "/test", "", uuid.New(), http.StatusNotFound, "task not found"},
		{"resume: malformed", "/resume", `{`, waiting, http.StatusBadRequest, "invalid JSON"},
		{"review: unknown task", "/review", "", uuid.New(), http.StatusNotFound, "task not found"},
		{"review: no session", "/review", "", waiting, http.StatusBadRequest, "task has no session"},
		{"sync: no worktrees", "/sync", "", waiting, http.StatusBadRequest, "no worktrees to sync"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantReply(t, a.post(tc.id, tc.path, tc.body), tc.code, tc.text)
		})
	}
	if a.r.started() != 0 {
		t.Error("a refused request started an agent")
	}
}

func TestTaskAction_SyncContinuesTheSession(t *testing.T) {
	repo := newRepo(t)
	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusFailed, "sess-1", repo, repo)
	if rec := a.post(id, "/sync", ""); rec.Code/100 != 2 {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
	if session, _ := a.r.syncedWith(id); session != "sess-1" {
		t.Errorf("synced with session %q, want sess-1", session)
	}
	wantReply(t, a.post(id, "/sync", ""), http.StatusOK, "already_syncing")
}

// Cancelling the last live run of a routine stops the routine. Runs of other
// routines and tasks that merely carry the tag have no such effect.
func TestTaskAction_CancelStopsOnlyItsOwnRoutine(t *testing.T) {
	a := newAPI(t)
	create := func(opts store.TaskCreateOptions) uuid.UUID {
		t.Helper()
		opts.Prompt = "tidy"
		task, err := a.s.CreateTaskWithOptions(t.Context(), opts)
		must(t, err)
		return task.ID
	}
	routine := func(enabled bool) uuid.UUID {
		return create(store.TaskCreateOptions{Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 60, RoutineEnabled: enabled})
	}
	runOf := func(id uuid.UUID) uuid.UUID {
		return create(store.TaskCreateOptions{Tags: []string{"spawned-by:" + id.String()}})
	}
	const cancel = `{"status":"cancelled"}`
	auto := "routine:auto_disabled"

	live, paused, plain := routine(true), routine(false), create(store.TaskCreateOptions{})
	for _, parent := range []uuid.UUID{paused, plain, uuid.New()} {
		wantReply(t, a.patch(runOf(parent), cancel), http.StatusOK, `"status":"cancelled"`)
	}
	if a.hasEvent(t, paused, store.EventTypeSystem, auto) || a.hasEvent(t, plain, store.EventTypeSystem, auto) {
		t.Error("a routine that was not running is reported as stopped")
	}
	if !a.task(t, live).RoutineEnabled {
		t.Fatal("cancelling runs of other routines stopped this one")
	}
	wantReply(t, a.patch(runOf(live), cancel), http.StatusOK, `"status":"cancelled"`)
	if a.task(t, live).RoutineEnabled || !a.hasEvent(t, live, store.EventTypeSystem, auto) {
		t.Error("the routine still runs after its last run was cancelled")
	}
}

// oneRoundReview limits a review to a single round of one critic, which the
// test answers itself, so that no agent is needed to defend the work.
func oneRoundReview(t *testing.T, a *api, critic func(ctx context.Context, cwd string) (string, error)) {
	t.Helper()
	must(t, os.WriteFile(a.env, []byte("WALLFACER_REVIEW_FORKS=1\nWALLFACER_REVIEW_ROUNDS=1\n"), 0o600))
	a.r.RunCriticRoundFn = func(ctx context.Context, _ string, _ harness.ID, cwd string, _ time.Duration) (runner.CriticRoundResult, error) {
		text, err := critic(ctx, cwd)
		return runner.CriticRoundResult{Text: text, InputTokens: 100, OutputTokens: 20, CostUSD: 0.5}, err
	}
}

// criticPrompt lets see read the prompt of each critic round before it runs.
func criticPrompt(see func(prompt string), next criticRound) criticRound {
	return func(ctx context.Context, prompt string, id harness.ID, cwd string, limit time.Duration) (runner.CriticRoundResult, error) {
		see(prompt)
		return next(ctx, prompt, id, cwd, limit)
	}
}

type criticRound = func(context.Context, string, harness.ID, string, time.Duration) (runner.CriticRoundResult, error)

const (
	noAttacks = "# Critic 1 - round 1 attacks\n\naspect: safety\n"
	oneAttack = noAttacks + "\n## c1-1 [parser.go:3]\n\nclaim: The parser reads past the end of its input.\n\n" +
		"expected violation: An empty input causes a panic.\n\nreproduction:\n```\ngo test -run Empty\n```\n"
)

func TestTaskAction_ReviewStoresTheVerdict(t *testing.T) {
	cases := []struct {
		name, answer string
		unresolved   int
		event        string
	}{
		{"nothing found", noAttacks, 0, "no unresolved attacks"},
		{"attack stands", oneAttack, 1, "1 unresolved attack(s)"},
	}
	repo := newRepo(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			wt := addWorktree(t, repo, "task/"+strings.ReplaceAll(tc.name, " ", "-"))
			oneRoundReview(t, a, func(_ context.Context, cwd string) (string, error) {
				if cwd == wt {
					t.Error("the critic works in the task's own worktree")
				}
				return tc.answer, nil
			})
			id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt)
			wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
			a.settle(t)

			task := a.task(t, id)
			if task.ReviewUnresolved == nil || *task.ReviewUnresolved != tc.unresolved {
				t.Fatalf("unresolved = %v, want %d", task.ReviewUnresolved, tc.unresolved)
			}
			if !a.hasEvent(t, id, store.EventTypeSystem, tc.event) {
				t.Errorf("no event with %q", tc.event)
			}
			if usage := task.UsageBreakdown[store.SandboxActivityReview]; usage.CostUSD != 0.5 || usage.InputTokens != 100 || usage.OutputTokens != 20 {
				t.Errorf("usage of the review = %+v, want what the critic spent", usage)
			}
			wantReply(t, a.get(id, "/review/transcript"), http.StatusOK, `"running":false`)
		})
	}
}

// A review that fails leaves no verdict and can be asked for again, and
// a second one is refused while the first still runs.
func TestTaskAction_ReviewFailureAndSecondRequest(t *testing.T) {
	repo := newRepo(t)
	a := newAPI(t)
	answer := make(chan error)
	oneRoundReview(t, a, func(context.Context, string) (string, error) { return "", <-answer })
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))

	wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
	wantReply(t, a.post(id, "/review", ""), http.StatusConflict, "already running")
	answer <- errors.New("no credits")
	a.settle(t)
	if got := a.task(t, id); got.ReviewUnresolved != nil || got.Status != store.TaskStatusWaiting {
		t.Errorf("unresolved = %v in %s, want no verdict and a waiting task", got.ReviewUnresolved, got.Status)
	}
	if !a.hasEvent(t, id, store.EventTypeSystem, "Review: not finished") || !a.hasEvent(t, id, store.EventTypeSystem, "no credits") {
		t.Error("the failure is not recorded with its cause")
	}
}
