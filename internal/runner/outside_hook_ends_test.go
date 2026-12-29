// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// wantStopped checks that a task waits because its person has stopped it, with these runs of hooks,
// and that its agent would hear of nothing.
func wantStopped(t *testing.T, got *store.Task, runs string) {
	t.Helper()
	if got.Status != store.TaskStatusWaiting || !got.IsStopped() || outcomes(got) != runs || len(got.Inbox) != 0 {
		t.Errorf("the task is %s, stopped %v, with the runs %q and the messages %+v, want the runs %q", got.Status, got.IsStopped(), outcomes(got), got.Inbox, runs)
	}
}

// An agent that looks at the work is stopped with the task, and what it had found out until then
// is not held against the work.
func TestDone_AnAgentThatLooksIsStopped(t *testing.T) {
	t.Parallel()
	b := whenDone(t, []hooks.Hook{{Ask: "Look at it.", Name: "Look"}}, []reply{held(says("The name is wrong.\nFAIL"))}, []reply{edits("done", "work.txt", "new")}, runner.NewRepo(t))
	task := b.begin()
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent looks", func() bool { return len(b.taskLaunches()) == 2 })
	if err := b.store.StopTurn(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(task.ID)
	b.settle()
	got := b.task(task)
	wantStopped(t, got, "Look: stopped")
	if step := got.Steps[1]; step.Name != "Look" || step.Outcome != store.StepStopped {
		t.Errorf("the turn of the agent that looks is %+v", step)
	}
}

// An agent whose answer is cut off has not judged the work, whatever the part of it says.
func TestDone_AnAnswerThatIsCutOff(t *testing.T) {
	t.Parallel()
	b := whenDone(t, []hooks.Hook{{Ask: "Look at it.", Name: "Look"}}, []reply{ends("At first sight it is a\nPASS", "max_tokens", false)}, []reply{edits("done", "work.txt", "new")}, runner.NewRepo(t))
	task := b.run(b.begin())
	wantWaits(t, task, "Look: impossible")
	if said := b.outputOf(task, 0, 0); !strings.Contains(said, "reached a limit before it had answered") || len(task.Inbox) != 0 {
		t.Errorf("the output is %q, and the agent would hear %+v", said, task.Inbox)
	}
}

// Of a long answer the agent of the task hears the end, and where all of it is.
func TestDone_ALongAnswerIsInAFile(t *testing.T) {
	t.Parallel()
	long := "The first thing is the name.\n" + strings.Repeat("And this line is wrong as well.\n", 500) + "FAIL"
	b := whenDone(t, []hooks.Hook{{Ask: "Look at it.", Name: "Look"}}, []reply{says(long), says("PASS")}, []reply{edits("done", "work.txt", "new"), edits("better", "work.txt", "newer")}, runner.NewRepo(t))
	task := b.run(b.begin())
	wantWaits(t, task, "Look: passed")
	at := filepath.Join(b.taskDir(task), "hooks", "look.log")
	if told := b.told(2); strings.Contains(told, "The first thing") || !strings.Contains(told, "as well.\nFAIL") || !strings.Contains(told, "All of its output is in "+at) {
		t.Errorf("the agent is told %d bytes, which do not name %s", len(told), at)
	}
	if got := readFile(at); got != long {
		t.Errorf("the file has %d bytes, want all %d of the answer", len(got), len(long))
	}
}

// An agent that works on several repositories hears in which of them a command fails.
func TestDone_WhereACommandFails(t *testing.T) {
	t.Parallel()
	first, second := namedRepo(t, "first"), namedRepo(t, "second")
	b := whenDone(t, nil, nil, []reply{edits("done", filepath.Join("..", "second", "bad.txt"), "yes"), says("I need your help")}, first, second)
	b.atDone(hooks.Hook{Run: testrepo.Command(t, first, "test ! -e bad.txt"), Name: "Unit"})
	task := b.run(b.begin())
	if told := b.told(1); !strings.Contains(told, "fails in "+task.WorktreePaths[second]+" (") {
		t.Errorf("the agent is told %q, want the copy of the second", told)
	}
}

// A task that is stopped while its hook waits for others to end does not run it afterwards.
func TestDone_StoppedWhileItsHookWaits(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	slow, begun, release := holding(t, repo)
	defer release()
	// The agent that works before the command needs no place, and tells that the hooks have begun.
	b := whenDone(t, []hooks.Hook{{Ask: "Make it shorter.", Name: "Simplify", Changes: true}, slow}, []reply{says("PASS"), says("PASS")},
		[]reply{edits("done", "a.txt", "new"), edits("done", "b.txt", "new")}, repo)
	b.set(func(w *workspace.Workspace) { w.MaxTestParallel = new(1) })
	first, second := b.begin(), b.begin()
	b.RunBackground(first.ID)
	runner.WaitUntil(t, "the first hook runs", func() bool { return begun() == 1 })
	b.RunBackground(second.ID)
	runner.WaitUntil(t, "the hooks of the second have begun", func() bool { return outcomes(b.task(second)) == "Simplify: passed" })
	if err := b.store.StopTurn(t.Context(), second.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(second.ID)
	runner.WaitUntil(t, "the second waits for its person", func() bool { return b.task(second).Status == store.TaskStatusWaiting })
	release()
	b.settle()
	wantWaits(t, b.task(first), "Simplify: passed, Slow: passed")
	if wantStopped(t, b.task(second), "Simplify: passed"); begun() != 1 {
		t.Errorf("%d hooks have run, want only that of the first", begun())
	}
}

// A person who writes while the hooks run is answered when they have ended.
func TestDone_AMessageWhileItsHooksRunAgain(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := whenDone(t, nil, nil, []reply{edits("done", "work.txt", "new"), says("dark as well")}, repo)
	task := b.run(b.begin())
	slow, begun, release := holding(t, repo)
	b.atDone(slow)
	if err := b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.HooksBackground(task.ID, "")
	runner.WaitUntil(t, "the hook runs", func() bool { return begun() == 1 })
	b.say(task, "make it dark too")
	release()
	runner.WaitUntil(t, "the agent has answered", func() bool { return text(b.task(task).Result) == "dark as well" })
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || !strings.Contains(b.told(1), "make it dark too") {
		t.Errorf("status %s, and the agent was told %q", got.Status, b.told(1))
	}
}

// A hook that gets a copy ready cannot do so any more after the agent has worked. That is nothing
// that the agent could put right, and the work stays with its person.
func TestDone_TheCopyCannotBeMadeReady(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	breaks := edits("done", "lock", "new")
	breaks.Files["broken"] = "yes"
	b := whenDone(t, []hooks.Hook{{Run: command + " unit", Name: "Unit"}}, nil, []reply{breaks}, repo)
	install := testrepo.Command(t, repo, "test ! -e broken || exit 127")
	b.set(func(w *workspace.Workspace) {
		w.Hooks[hooks.Made] = []hooks.Hook{{Run: install, Name: "Install", Again: []string{"lock"}}}
	})
	task := b.run(b.begin())
	wantWaits(t, task, "Install: impossible")
	if ran() != "" || len(b.taskLaunches()) != 1 {
		t.Errorf("ran %q after it, and %d turns", ran(), len(b.taskLaunches()))
	}
	if said := b.events(task, store.EventTypeSystem); !strings.Contains(said, "`"+install+"` did not finish in ") {
		t.Errorf("the timeline does not name the hook:\n%s", said)
	}
}

// A hook that runs again for what is a folder cannot tell whether that has changed. The task
// fails before an agent begins, and says so.
func TestMade_AgainNamesAFolder(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, "packages/a.txt", "a")
	b := ships(t, here, taskRules(says("done")), repo)
	b.atMade(hooks.Hook{Run: "git status", Name: "Install", Again: []string{"packages"}})
	task := b.run(b.begin())
	if task.Status != store.TaskStatusFailed || task.FailureCategory != store.FailureCategoryHook || len(b.taskLaunches()) != 0 {
		t.Errorf("status %s, failure %q after %d turns", task.Status, task.FailureCategory, len(b.taskLaunches()))
	}
	if said := b.events(task, store.EventTypeError); !strings.Contains(said, "`git status`") || !strings.Contains(said, "packages: ") {
		t.Errorf("the timeline does not name the hook and the folder:\n%s", said)
	}
}

// A task that is taken out of the line while an agent looks at its work waits with it.
func TestLandingHooks_TakenOutWhileAnAgentLooks(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, among(rule{Match: hookPrompt, Replies: []reply{held(says("PASS"))}}), repo)
	b.atLanding(hooks.Hook{Ask: "Look at the names.", Name: "Names"})
	task := b.addWork("work.txt", "edit")
	b.accept(task)
	runner.WaitUntil(t, "the agent looks", func() bool { return len(b.taskLaunches()) == 1 })
	if err := b.TakeOut(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.settle()
	got := b.task(task)
	if wantWaits(t, got, "Names: stopped"); got.Landing != nil || exists(filepath.Join(repo, "work.txt")) {
		t.Errorf("the landing is %+v, and the work is there: %v", got.Landing, exists(filepath.Join(repo, "work.txt")))
	}
}

// Accepted work waits for its person when the agent that has to look at it cannot work.
func TestLandingHooks_AnAgentThatCannotLook(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, among(rule{Match: hookPrompt, Replies: []reply{ends("no such model", "", true)}}), repo)
	b.atLanding(hooks.Hook{Ask: "Look at the names.", Name: "Names"})
	got := b.land(b.addWork("work.txt", "edit"))
	wantStop(t, got, store.ProblemCheck, "The check `Names` could not run. no such model")
	if outcomes(got) != "Names: impossible" || exists(filepath.Join(repo, "work.txt")) {
		t.Errorf("the runs are %s, and the work is there: %v", outcomes(got), exists(filepath.Join(repo, "work.txt")))
	}
}
