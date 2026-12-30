// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

func runOf(command, folder, tree string) store.HookRun {
	hook := hooks.Hook{Run: command}
	return store.HookRun{Name: hook.Label(), Kind: hook.Kind(), Moment: hooks.Landing, Of: hook.Of(), Folder: folder, Trees: map[string]string{folder: tree}}
}

// ran stores a run that has ended.
func (b *mailbox) ran(run store.HookRun, how hooks.Outcome, output string) (id string) {
	b.t.Helper()
	id, err := b.BeginHook(b.t.Context(), b.id, run)
	must(b.t, err, b.EndHook(b.t.Context(), b.id, id, store.HookEnd{Outcome: how, Outputs: []string{output}}))
	return id
}

func (b *mailbox) wantOutput(run, want string) {
	b.t.Helper()
	if got, err := b.HookOutput(b.t.Context(), b.id, run, 0); err != nil || string(got) != want {
		b.t.Errorf("the output is %q, %v, want %q", got, err, want)
	}
}

// outputs counts the files with what hooks have printed.
func (b *mailbox) outputs() int {
	b.t.Helper()
	files, err := filepath.Glob(filepath.Join(b.DataDir(), b.id.String(), "hooks", "*"))
	must(b.t, err)
	return len(files)
}

func TestHooks_TheLastRunOfEachIsKept(t *testing.T) {
	b := accepted(t)
	first := b.ran(runOf("make check", "/repo", "one"), hooks.Failed, "broken")
	other := b.ran(runOf("make check", "/other", "one"), hooks.Passed, "")
	b.wantOutput(first, "broken")
	last := b.ran(runOf("make check", "/repo", "two"), hooks.Passed, "fine")

	b.restart()
	runs := b.task().Hooks
	if len(runs) != 2 || runs[0].ID != last || runs[1].ID != other || runs[0].Outcome != hooks.Passed || runs[0].Name != "make check" || runs[0].Ended.IsZero() {
		t.Errorf("the runs are %+v", runs)
	}
	b.wantOutput(last, "fine")
	if _, err := b.HookOutput(t.Context(), b.id, first, 0); !errors.Is(err, store.ErrHookRunNotFound) || b.outputs() != 2 {
		t.Errorf("the output of the run before: %v, %d files", err, b.outputs())
	}
	if _, err := b.HookOutput(t.Context(), b.id, "../task", 0); !errors.Is(err, store.ErrHookRunNotFound) {
		t.Errorf("another file of the task: %v", err)
	}

	for i := range 45 {
		b.ran(runOf(fmt.Sprintf("make %d", i), "/repo", "two"), hooks.Passed, "")
		b.ran(runOf("make check", "/repo", "two"), hooks.Passed, "") // the first in the list, and never the oldest
	}
	if runs := b.task().Hooks; len(runs) != 40 || runs[0].Name != "make check" || runs[1].Name != "make 6" || runs[39].Name != "make 44" || b.outputs() != 40 {
		t.Errorf("%d runs with %d outputs, from %q to %q", len(runs), b.outputs(), runs[0].Name, runs[len(runs)-1].Name)
	}
}

func TestHasPassed(t *testing.T) {
	b := accepted(t)
	b.ran(runOf("make check", "/repo", "one"), hooks.Passed, "")
	b.ran(runOf("make lint", "/repo", "one"), hooks.Failed, "")
	task := b.task()
	elsewhere := runOf("make check", "/repo", "one")
	elsewhere.Moment = "another"
	for _, c := range []struct {
		run  store.HookRun
		want bool
	}{
		{runOf("make check", "/repo", "one"), true},
		{elsewhere, true},
		{runOf("make check", "/repo", "two"), false},
		{runOf("make check", "/other", "one"), false},
		{runOf("make lint", "/repo", "one"), false},
		{runOf("make all", "/repo", "one"), false},
	} {
		if got := task.HasPassed(c.run); got != c.want {
			t.Errorf("%s of %v at %s: %t", c.run.Name, c.run.Trees, c.run.Moment, got)
		}
	}
}

// A run that the server has not seen the end of has said nothing.
func TestHooks_ThatRanWhenTheServerEnded(t *testing.T) {
	b := accepted(t)
	run, err := b.BeginHook(t.Context(), b.id, runOf("make check", "/repo", "one"))
	must(t, err)
	if _, err := b.HookOutput(t.Context(), b.id, run, 0); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a run that has not ended has an output: %v", err)
	}
	if got := b.task().Hooks[0]; got.Outcome != "" || got.Started.IsZero() || !got.Ended.IsZero() {
		t.Errorf("while it runs: %+v", got)
	}
	b.restart()
	if got := b.task().Hooks[0]; got.Outcome != hooks.Stopped {
		t.Errorf("after a restart: %+v", got)
	}
}

func TestHooks_GoWithTheWorkThatIsGivenUp(t *testing.T) {
	b := newMailbox(t, store.TaskStatusWaiting)
	b.ran(runOf("make check", "/repo", "one"), hooks.Passed, "fine")
	must(t, b.ResetTaskForRetry(t.Context(), b.id, "again", false))
	if got := b.task().Hooks; len(got) != 0 || b.outputs() != 0 {
		t.Errorf("runs %+v, %d outputs", got, b.outputs())
	}
}

// Several agents can work in one run. Each has an answer of its own, and all of them go with
// the run.
func TestHooks_KeepTheAnswerOfEachAgent(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	ask := hooks.Hook{Ask: "Look for dead code."}
	run := store.HookRun{
		Name: ask.Label(), Kind: ask.Kind(), Moment: hooks.Done, Of: ask.Of(),
		Trees: map[string]string{"/repo": "one", "/other": "one"}, Answers: []store.HookAnswer{{Turn: 3}, {Turn: 4}},
	}
	id, err := b.BeginHook(t.Context(), b.id, run)
	must(t, err)
	if got := b.task().Hooks[0].Answers; len(got) != 2 || got[1].Turn != 4 {
		t.Errorf("while they work: %+v", got)
	}
	must(t, b.EndHook(t.Context(), b.id, id, store.HookEnd{
		Outcome: hooks.Failed, Outputs: []string{"nothing there", "main.go has some"},
		Answers: []store.HookAnswer{{Turn: 3, Model: "opus", Outcome: hooks.Passed}, {Turn: 4, Model: "gpt", Outcome: hooks.Failed}},
		Trees:   map[string]string{"/repo": "two", "/other": "one"},
	}))

	b.restart()
	got := b.task().Hooks[0]
	if got.Outcome != hooks.Failed || got.Trees["/repo"] != "two" || len(got.Answers) != 2 || got.Answers[1] != (store.HookAnswer{Turn: 4, Model: "gpt", Outcome: hooks.Failed}) {
		t.Errorf("the run is %+v", got)
	}
	for n, want := range []string{"nothing there", "main.go has some"} {
		if said, err := b.HookOutput(t.Context(), b.id, id, n); err != nil || string(said) != want {
			t.Errorf("answer %d is %q, %v, want %q", n, said, err, want)
		}
	}
	for _, n := range []int{-1, 2} {
		if _, err := b.HookOutput(t.Context(), b.id, id, n); !errors.Is(err, store.ErrHookRunNotFound) {
			t.Errorf("answer %d: %v", n, err)
		}
	}
	if b.outputs() != 2 {
		t.Errorf("%d outputs", b.outputs())
	}
	b.ran(run, hooks.Passed, "")
	if b.outputs() != 1 {
		t.Errorf("%d outputs after the next run", b.outputs())
	}
}

// What counts is how a hook has ended on the files as they are.
func TestHookOn_AndWhatIsKeptOfAMoment(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	at := func(moment hooks.Moment, command, folder, tree string) store.HookRun {
		run := runOf(command, folder, tree)
		run.Moment = moment
		return run
	}
	b.ran(at(hooks.Landing, "make lint", "/repo", "one"), hooks.Failed, "")
	b.ran(at(hooks.Done, "make lint", "/repo", "one"), hooks.Failed, "bad")
	b.ran(at(hooks.Done, "make lint", "/other", "one"), hooks.Passed, "")
	b.ran(at(hooks.Done, "make tset", "/repo", "one"), hooks.Impossible, "")
	task := b.task()
	if last, ok := task.HookOn(at(hooks.Done, "make lint", "/repo", "one")); !ok || last.Outcome != hooks.Failed || last.Moment != hooks.Done {
		t.Errorf("on the same files: %+v, %t", last, ok)
	}
	for _, other := range []store.HookRun{at(hooks.Done, "make lint", "/repo", "two"), at(hooks.Done, "make", "/repo", "one"), at(hooks.Landing, "make lint", "/other", "one")} {
		if last, ok := task.HookOn(other); ok {
			t.Errorf("%s of %v at %s has ended as %+v", other.Name, other.Trees, other.Moment, last)
		}
	}

	must(t, b.KeepHooks(t.Context(), b.id, hooks.Done, []store.HookRun{at(hooks.Done, "make lint", "/repo", "two"), at(hooks.Done, "make test", "/repo", "two")}))
	var left []string
	for _, r := range b.task().Hooks {
		left = append(left, string(r.Moment)+" "+r.Name+" "+r.Folder)
	}
	if want := []string{"landing make lint /repo", "done make lint /repo"}; !slices.Equal(left, want) || b.outputs() != 2 {
		t.Errorf("%q are left with %d outputs, want %q", left, b.outputs(), want)
	}
}

// The agent goes on with what has failed, but not for ever without a word from the person.
func TestEndHooksFailed(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	fails := func(report string, want store.TaskStatus) {
		t.Helper()
		next, err := b.EndHooksFailed(t.Context(), b.id, report, 3)
		if err != nil || next != want || b.task().Status != want {
			t.Fatalf("after %q the task is %q, %v, want %q", report, next, err, want)
		}
		b.wantWaiting(report)
	}
	turn := func() {
		t.Helper()
		_, err := b.GiveMessages(t.Context(), b.id, b.task().Turns+1)
		must(t, err, b.MessagesRead(t.Context(), b.id))
	}
	threeTimes := func() {
		t.Helper()
		fails("one is wrong", store.TaskStatusInProgress)
		turn()
		fails("two is wrong", store.TaskStatusInProgress)
		turn()
		fails("three is wrong", store.TaskStatusWaiting)
	}
	threeTimes()
	if b.post(fromPerson("try the other library")); b.task().Status != store.TaskStatusInProgress {
		t.Fatalf("the task is %q after a word from its person", b.task().Status)
	}
	turn()
	threeTimes()

	// When everything has passed, the count begins again and nothing is left to be told.
	must(t, b.ForceUpdateTaskStatus(t.Context(), b.id, store.TaskStatusInProgress), b.HooksPassed(t.Context(), b.id))
	b.wantWaiting()
	threeTimes()
}

func TestEndHooksFailed_TheWorkDoesNotLand(t *testing.T) {
	b := accepted(t)
	must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), nil, true))
	if next, err := b.EndHooksFailed(t.Context(), b.id, "one is wrong", 2); err != nil || next != store.TaskStatusInProgress || b.task().Landing == nil {
		t.Fatalf("after the first time the task is %q, %v, accepted: %t", next, err, b.task().Landing != nil)
	}
	if next, err := b.EndHooksFailed(t.Context(), b.id, "two is wrong", 2); err != nil || next != store.TaskStatusWaiting || b.task().Landing != nil {
		t.Errorf("after the last time the task is %q, %v, accepted: %t", next, err, b.task().Landing != nil)
	}
}

func reviewOf(method hooks.Method, turn int, tree string) store.HookRun {
	hook := hooks.Hook{Review: method}
	return store.HookRun{
		Name: hook.Label(), Kind: hook.Kind(), Moment: hooks.Landing, Of: hook.Of(), Method: method,
		Trees: map[string]string{"/repo": tree, "/other": "one"}, Answers: []store.HookAnswer{{Turn: turn}},
	}
}

// reviewed stores a review that has ended with one vote.
func (b *mailbox) reviewed(run store.HookRun, how hooks.Outcome) (id string) {
	b.t.Helper()
	id, err := b.BeginHook(b.t.Context(), b.id, run)
	must(b.t, err, b.EndHook(b.t.Context(), b.id, id, store.HookEnd{
		Outcome: how, Outputs: []string{"I have looked."}, Answers: run.Answers,
		Verdict: verdictOf(how),
	}))
	return id
}

// verdictOf returns that of one reviewer, who names a fault unless the work passes.
func verdictOf(how hooks.Outcome) *review.Verdict {
	vote := review.Vote{Model: "opus", Outcome: how}
	if how == hooks.Failed {
		vote.Faults = []review.Fault{{File: "a.go", Says: "The sum is wrong."}}
	}
	return &review.Verdict{Outcome: how, Votes: []review.Vote{vote}}
}

func TestVerdict(t *testing.T) {
	b := newMailbox(t, store.TaskStatusWaiting)
	command := b.ran(runOf("make check", "/repo", "one"), hooks.Failed, "broken")
	first := b.reviewed(reviewOf(hooks.OneReviewer, 1, "one"), hooks.Failed)
	b.restart()
	if last, _ := b.task().Reviewed(); last.Problems != 1 {
		t.Errorf("%d problems are stored, want 1", last.Problems)
	}
	if v, err := b.Verdict(t.Context(), b.id, first); err != nil || v.Outcome != hooks.Failed || len(v.Votes) != 1 || v.Votes[0].Model != "opus" {
		t.Errorf("the verdict is %+v, %v", v, err)
	}
	for _, other := range []string{command, "../task", ""} {
		if _, err := b.Verdict(t.Context(), b.id, other); !errors.Is(err, store.ErrHookRunNotFound) {
			t.Errorf("the verdict of the run %q: %v", other, err)
		}
	}
	// A review takes the place of the one before, whatever its method is.
	second := b.reviewed(reviewOf(hooks.Debate, 2, "two"), hooks.Passed)
	if _, err := b.Verdict(t.Context(), b.id, first); !errors.Is(err, store.ErrHookRunNotFound) || b.outputs() != 3 {
		t.Errorf("the verdict of the review before: %v, %d files", err, b.outputs())
	}
	if last, ran := b.task().Reviewed(); !ran || last.ID != second || last.Method != hooks.Debate {
		t.Errorf("the last review is %+v, %t", last, ran)
	}
	run, err := b.BeginHook(t.Context(), b.id, reviewOf(hooks.Consensus, 3, "two"))
	must(t, err)
	if _, err := b.Verdict(t.Context(), b.id, run); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a review that has not ended has a verdict: %v", err)
	}
	if last, ran := b.task().Reviewed(); ran {
		t.Errorf("a review that has not ended is %+v", last)
	}
}

// Work that was put on commits of others is the same work, so its review counts. How many came
// in is stored, because nobody has reviewed the two together.
func TestReviewMoved(t *testing.T) {
	b := newMailbox(t, store.TaskStatusWaiting)
	b.ran(runOf("make check", "/repo", "one"), hooks.Passed, "")
	b.reviewed(reviewOf(hooks.OneReviewer, 1, "one"), hooks.Passed)
	moved := func(folder, from, to string, commits int) {
		t.Helper()
		must(t, b.ReviewMoved(t.Context(), b.id, folder, from, to, commits))
	}
	moved("/repo", "one", "two", 3)
	moved("/other", "another", "two", 5) // the review was not of these files
	moved("/repo", "two", "three", 1)
	b.restart()
	task := b.task()
	if got := task.Hooks[1]; got.Since != 4 || got.Trees["/repo"] != "three" || got.Trees["/other"] != "one" || !task.HasPassed(reviewOf(hooks.Consensus, 9, "three")) {
		t.Errorf("the review is %+v", got)
	}
	if got := task.Hooks[0]; got.Since != 0 || got.Trees["/repo"] != "one" {
		t.Errorf("a command says nothing about other files: %+v", got)
	}
}

// A review counts against the work until an agent has worked on it again, and so does what has
// not passed when the work was done.
func TestNotPassed(t *testing.T) {
	b := newMailbox(t, store.TaskStatusWaiting)
	against := func(want string) {
		t.Helper()
		if run, found := b.task().NotPassed(); found != (want != "") || run.Name != want {
			t.Errorf("against the work is %q, want %q", run.Name, want)
		}
	}
	b.ran(runOf("make check", "/repo", "one"), hooks.Failed, "") // the merge has said so itself
	against("")
	must(t, b.UpdateTaskTurns(t.Context(), b.id, 2))
	b.reviewed(reviewOf(hooks.OneReviewer, 2, "one"), hooks.Impossible)
	against("Review")
	must(t, b.UpdateTaskTurns(t.Context(), b.id, 3))
	against("")
	b.reviewed(reviewOf(hooks.OneReviewer, 3, "two"), hooks.Passed)
	against("")
	run := runOf("make lint", "/repo", "one")
	run.Moment = hooks.Done
	b.ran(run, hooks.Failed, "")
	against("make lint")
}

func TestLacksReview(t *testing.T) {
	wanted := rules.Rules{Review: rules.ByAgent}
	b := newMailbox(t, store.TaskStatusWaiting)
	want := func(when string, byPerson, bySwitch bool) {
		t.Helper()
		task := b.task()
		if got := [2]bool{task.LacksReview(wanted, true), task.LacksReview(wanted, false)}; got != [2]bool{byPerson, bySwitch} {
			t.Errorf("%s: a person needs a review: %t, the automation: %t", when, got[0], got[1])
		}
		if task.LacksReview(rules.Rules{}, false) {
			t.Errorf("%s: a review is wanted without a rule", when)
		}
	}
	want("before a review", true, true)
	for outcome, needs := range map[hooks.Outcome][2]bool{
		hooks.Impossible: {true, true}, hooks.Stopped: {true, true}, hooks.Failed: {false, true}, hooks.Passed: {false, false},
	} {
		b.reviewed(reviewOf(hooks.OneReviewer, 1, "one"), outcome)
		want("after one that ended as "+string(outcome), needs[0], needs[1])
	}
	back, err := b.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "undo it"})
	must(t, err)
	back.TakesBack = new(uuid.New())
	if back.WantsReview(wanted) {
		t.Error("work that git has taken back needs a review")
	}
	back.SessionID = new("an agent helped")
	if !back.WantsReview(wanted) {
		t.Error("work that an agent has taken back needs none")
	}
}

// Before the first turn nothing can be told to the agent, so what the person has written waits
// with the task. Later it has the task go on.
func TestHoldForHooks_AndWhatThePersonHasWritten(t *testing.T) {
	for _, c := range []struct {
		at    hooks.Moment
		wrote bool
		next  store.TaskStatus
	}{
		{hooks.Made, false, store.TaskStatusWaiting},
		{hooks.Made, true, store.TaskStatusWaiting},
		{hooks.Done, false, store.TaskStatusWaiting},
		{hooks.Done, true, store.TaskStatusInProgress},
	} {
		b := newMailbox(t, store.TaskStatusInProgress)
		if c.wrote {
			b.post(fromPerson("try the other library"))
		}
		held := store.HeldHooks{Moment: c.at, Folder: "/srv/app"}
		next, err := b.HoldForHooks(t.Context(), b.id, held)
		task := b.task()
		if err != nil || next != c.next || task.Status != c.next || (task.HeldHooks != nil) != (c.next == store.TaskStatusWaiting) {
			t.Errorf("held at %q, written %t: the task is %q, %v, held by %+v, want it to be %q", c.at, c.wrote, next, err, task.HeldHooks, c.next)
		}
		if task.HeldHooks != nil && *task.HeldHooks != held {
			t.Errorf("it is held by %+v", task.HeldHooks)
		}
	}
}

// What comes after the landing is stored with it, so that a server which ends in between leaves
// a trace. It begins, ends or is dropped later, and does not begin again by itself.
func TestLanded_WithTheHooksThatComeAfter(t *testing.T) {
	b := accepted(t)
	after := func(id, command string) store.HookRun {
		run := runOf(command, "/repo", "")
		run.ID, run.Moment, run.Commit, run.Trees = id, hooks.Landed, "c1", nil
		return run
	}
	runs := func(all ...store.HookRun) store.Following { return store.Following{Runs: all} }
	must(t, b.Landed(t.Context(), b.id, runs(after("a", "make deploy"), after("b", "make announce"), after("c", "make clean"))))
	if task := b.task(); task.Status != store.TaskStatusDone || len(task.Hooks) != 3 || task.Hooks[0].Outcome != "" || task.Hooks[0].Commit != "c1" {
		t.Fatalf("the task is %s with %+v", task.Status, task.Hooks)
	}
	must(t, b.StartHook(t.Context(), b.id, "a"), b.EndHook(t.Context(), b.id, "a", store.HookEnd{Outcome: hooks.Failed, Outputs: []string{"no access"}}),
		b.DropHooks(t.Context(), b.id, []string{"b"}))
	if runs := b.task().Hooks; len(runs) != 2 || runs[0].Started.IsZero() || runs[0].Outcome != hooks.Failed || runs[1].ID != "c" {
		t.Errorf("the runs are %+v", runs)
	}
	if err := b.StartHook(t.Context(), b.id, "b"); !errors.Is(err, store.ErrHookRunNotFound) {
		t.Errorf("one that is dropped begins: %v", err)
	}
	b.restart()
	if runs := b.task().Hooks; runs[1].Outcome != hooks.Stopped {
		t.Errorf("the one that never began is %+v", runs[1])
	}

	// The next landing takes the place of the first.
	b.wantOutput("a", "no access")
	must(t, b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusInProgress), b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusWaiting),
		b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser}), b.Landed(t.Context(), b.id, runs(after("d", "make deploy"))))
	if runs := b.task().Hooks; len(runs) != 2 || runs[0].ID != "d" || b.outputs() != 0 {
		t.Errorf("after the next landing the runs are %+v, with %d outputs", runs, b.outputs())
	}
}

// Work lands before the hooks for after it are allowed. The task is done and still waits with
// them, until it goes on with new work.
func TestLanded_WithHooksThatAreNotAllowed(t *testing.T) {
	held := &store.HeldHooks{Moment: hooks.Landed, Folder: "/repo"}
	b := accepted(t)
	must(t, b.Landed(t.Context(), b.id, store.Following{Held: held}))
	b.restart()
	if task := b.task(); task.Status != store.TaskStatusDone || task.HeldHooks == nil || *task.HeldHooks != *held {
		t.Fatalf("the task is %s, held at %+v", task.Status, task.HeldHooks)
	}
	run := runOf("make deploy", "/repo", "")
	run.ID, run.Moment, run.Trees = "a", hooks.Landed, nil
	must(t, b.GoOnAfterLanding(t.Context(), b.id, store.Following{Runs: []store.HookRun{run}}))
	if task := b.task(); task.Status != store.TaskStatusDone || task.HeldHooks != nil || len(task.Hooks) != 1 {
		t.Errorf("after the answer the task is %s with %+v, held at %+v", task.Status, task.Hooks, task.HeldHooks)
	}
	if err := b.GoOnAfterLanding(t.Context(), b.id, store.Following{Runs: []store.HookRun{run}}); !errors.Is(err, store.ErrNotLanded) {
		t.Errorf("a second time: %v", err)
	}

	b = accepted(t)
	must(t, b.Landed(t.Context(), b.id, store.Following{Held: held}))
	if !b.post(fromPerson("one more thing")).Starts {
		t.Error("a message does not have the agent go on")
	}
	if _, err := b.GiveMessages(t.Context(), b.id, 1); err != nil || b.task().HeldHooks != nil {
		t.Errorf("with new work it is held at %+v (%v)", b.task().HeldHooks, err)
	}
}
