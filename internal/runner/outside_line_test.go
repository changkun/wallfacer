// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// committed waits until the work of a task that lands is committed, so that it only waits for its
// turn.
func (b *bench) committed(task *store.Task) {
	b.t.Helper()
	runner.WaitUntil(b.t, "the work is committed", func() bool {
		return strings.Contains(b.events(task, store.EventTypeSpanEnd), `"label":"commit"`)
	})
}

// TestLine_ATaskIsInTheLineOnce has the same task enter the line twice, as when the server opens
// its workspace while the person accepts it. It keeps one place and lands once.
func TestLine_ATaskIsInTheLineOnce(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task := b.addWork("work.txt", "edit")
	release := b.hold(repo)
	b.accept(task)
	b.Land(task.ID)
	runner.WaitUntil(t, "the task waits for its turn", func() bool {
		line := storetest.Line(t.Context(), b.store)
		return len(line) == 1 && line[0].Place > 0 && line[0].Step == ""
	})
	if place := storetest.Line(t.Context(), b.store)[0].Place; place != 1 {
		t.Errorf("the only task has place %d", place)
	}
	release()
	b.settle()
	wantDone(t, b.task(task))
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change work.txt" {
		t.Errorf("main has %s", got)
	}
}

// TestLine_WhatOthersMayHaveIsNotTakenOut refuses to take a task out of the line while its work
// is pushed: nobody could take it back from there.
func TestLine_WhatOthersMayHaveIsNotTakenOut(t *testing.T) {
	t.Parallel()
	repo, dir := runner.NewRepo(t), t.TempDir()
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	task := b.addWork("work.txt", "edit")
	inHook(t, repo, "pre-push", waitFor(dir))
	b.accept(task)
	runner.WaitUntil(t, "the work is pushed", func() bool { return exists(filepath.Join(dir, "reached")) })
	if err := b.TakeOut(t.Context(), task.ID); !errors.Is(err, store.ErrPublished) {
		t.Errorf("err = %v, want that others may have the work", err)
	}
	writeFile(t, filepath.Join(dir, "go"), "")
	b.settle()
	wantDone(t, b.task(task))
	wantBoth(t, origin, repo, "change work.txt")
	if _, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo}); err != nil {
		t.Errorf("a repository in which nothing is open cannot be settled: %v", err)
	}
}

// TestLine_WhoeverGivesUpHoldsNothing lets a command that must not run beside a landing give up
// while it waits for one. The next task lands as if it had never asked.
func TestLine_WhoeverGivesUpHoldsNothing(t *testing.T) {
	t.Parallel()
	repo, dir := runner.NewRepo(t), t.TempDir()
	b := ships(t, here, nil, repo).checked(testrepo.Command(t, repo, waitFor(dir)))
	first, second := b.addWork("first.txt", "work"), b.addWork("second.txt", "work")
	b.accept(first)
	runner.WaitUntil(t, "the first is checked", func() bool { return exists(filepath.Join(dir, "reached")) })

	ctx, giveUp := context.WithCancel(t.Context())
	gaveUp := make(chan error)
	go func() {
		_, err := b.HoldRepository(ctx, repo)
		gaveUp <- err
	}()
	b.accept(second)
	b.committed(second)
	giveUp()
	if err := <-gaveUp; !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want that it was given up", err)
	}
	writeFile(t, filepath.Join(dir, "go"), "")
	b.settle()
	wantDone(t, b.task(first))
	wantDone(t, b.task(second))
}

// TestLine_TheTargetGoesWhileATaskWaits stops for the person when the branch that the work goes
// onto was renamed before the turn of the task.
func TestLine_TheTargetGoesWhileATaskWaits(t *testing.T) {
	t.Parallel()
	repo := namedRepo(t, "shop")
	b := newBench(t, []string{repo}, nil)
	task := b.addWork("work.txt", "edit")
	release := b.hold(repo)
	b.accept(task)
	b.committed(task)
	git(t, repo, "branch", "-m", "main", "trunk")
	release()
	b.settle()
	wantStop(t, b.task(task), store.ProblemLost, "The branch main no longer exists in shop.")
	if got := strings.Join(history(t, repo, "trunk"), ","); got != "start" {
		t.Errorf("trunk has %s", got)
	}
}

// TestLine_TheTargetGoesDuringTheMerge says the same when the branch goes after the merge has begun.
func TestLine_TheTargetGoesDuringTheMerge(t *testing.T) {
	t.Parallel()
	for name, during := range map[string]func(t *testing.T, b *bench, repo, command string){
		"the commit": func(t *testing.T, _ *bench, repo, command string) {
			inHook(t, repo, "pre-commit", "unset $(git rev-parse --local-env-vars)\n"+command)
		},
		"a hook": func(t *testing.T, b *bench, repo, command string) { b.checked(testrepo.Command(t, repo, command)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := namedRepo(t, "shop")
			b := ships(t, here, taskRules(says("done")), repo)
			during(t, b, repo, "git -C '"+filepath.ToSlash(repo)+"' branch -m main trunk")
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			writeFile(t, filepath.Join(wt, "work.txt"), "edit")
			b.showChecked(task)
			b.accept(task)
			b.settle()
			wantStop(t, b.task(task), store.ProblemLost, "The branch main no longer exists in shop.")
		})
	}
}

// TestLine_AMessageWhileTheWorkIsHeldUp has the agent go on with what its person wrote while
// the work was on its way, although the landing has stopped meanwhile.
func TestLine_AMessageWhileTheWorkIsHeldUp(t *testing.T) {
	t.Parallel()
	repo, dir := runner.NewRepo(t), t.TempDir()
	b := ships(t, here, taskRules(says("dark as well")), repo).checked(testrepo.Command(t, repo, waitFor(dir)))
	task := b.addWork("README.md", "edit")
	writeFile(t, filepath.Join(repo, "README.md"), "mine")
	b.accept(task)
	runner.WaitUntil(t, "the work is checked", func() bool { return exists(filepath.Join(dir, "reached")) })
	b.say(task, "make it dark too")
	writeFile(t, filepath.Join(dir, "go"), "")
	runner.WaitUntil(t, "the agent has answered", func() bool { return text(b.task(task).Result) == "dark as well" })
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || readFile(filepath.Join(repo, "README.md")) != "mine" {
		t.Errorf("status %s, and the person's file has %q", got.Status, readFile(filepath.Join(repo, "README.md")))
	}
}

// TestLine_TakenOutOfItsCheck ends the check of a task that its person takes out of the line, and
// keeps its work where it was.
func TestLine_TakenOutOfItsCheck(t *testing.T) {
	t.Parallel()
	repo, dir := runner.NewRepo(t), t.TempDir()
	b := ships(t, here, nil, repo).checked(testrepo.Command(t, repo, waitFor(dir)))
	task := b.addWork("work.txt", "edit")
	b.accept(task)
	runner.WaitUntil(t, "the work is checked", func() bool { return exists(filepath.Join(dir, "reached")) })
	if err := b.TakeOut(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	if got := b.task(task); got.Status != store.TaskStatusWaiting || got.Landing != nil || !exists(filepath.Join(got.WorktreePaths[repo], "work.txt")) {
		t.Errorf("status %s with landing %+v, want it to wait with its work", got.Status, got.Landing)
	}
	if exists(filepath.Join(repo, "work.txt")) || strings.Contains(b.events(task, store.EventTypeError), "error") {
		t.Errorf("the work has landed, or the timeline names an error:\n%s", b.events(task, store.EventTypeError))
	}
}

// TestLine_ATaskWithoutAFolder is done as soon as it is accepted.
func TestLine_ATaskWithoutAFolder(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, nil)
	wantDone(t, b.land(b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{Prompt: "look something up"})))
}

// TestLine_AConflictInManyFiles names some of them to the person and all of them to the agent.
func TestLine_AConflictInManyFiles(t *testing.T) {
	t.Parallel()
	repo := namedRepo(t, "shop")
	b := newBench(t, []string{repo}, taskRules(says("I need your help")))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		writeFile(t, filepath.Join(wt, name), "of the task\n")
		writeFile(t, filepath.Join(repo, name), "of others\n")
	}
	commit(t, wt, "e.txt", "of the task\n")
	commit(t, repo, "e.txt", "of others\n")
	b.land(task)
	if notes := b.events(task, store.EventTypeSystem); !strings.Contains(notes, "The work conflicts with main of shop in `a.txt`, `b.txt`, `c.txt` and 2 more.") {
		t.Errorf("the timeline does not name the files:\n%s", notes)
	}
	if told := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(told, "d.txt") || !strings.Contains(told, "e.txt") {
		t.Errorf("the agent was told %q, want all files", told)
	}
}

// TestLine_ThePersonHasRemovedTheFile tells the agent of a folder without git that a file which
// it has changed is gone there, and leaves the folder as it is.
func TestLine_ThePersonHasRemovedTheFile(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "notes.txt"), "start\n")
	b := newBench(t, []string{folder}, taskRules(says("I keep it")))
	task := b.addWork("notes.txt", "of the task\n")
	remove(t, filepath.Join(folder, "notes.txt"))
	if got := b.land(task); got.Status != store.TaskStatusWaiting || exists(filepath.Join(folder, "notes.txt")) {
		t.Errorf("status %s, and the file is back: %v", got.Status, exists(filepath.Join(folder, "notes.txt")))
	}
	if told := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(told, "- `notes.txt`: removed") {
		t.Errorf("the agent was told %q", told)
	}
}

// TestLine_AnUnfinishedRebase is for the agent that has left it, because a commit would not have
// all of the work.
func TestLine_AnUnfinishedRebase(t *testing.T) {
	t.Parallel()
	repo := namedRepo(t, "shop")
	b := newBench(t, []string{repo}, taskRules(reply{Git: [][]string{{"rebase", "--abort"}}, Stdout: says("took it back").Stdout}))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	if exec.Command("git", "-C", wt, "rebase", testrepo.Tip(t, repo, "main")).Run() == nil {
		t.Fatal("there is no conflict")
	}
	b.accept(task)
	runner.WaitUntil(t, "the agent was told", func() bool { return len(b.taskLaunches()) > 0 })
	b.StopAgents(task.ID)
	b.settle()
	if told := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(told, "`git rebase` is not finished in "+wt) || !strings.Contains(told, "`git rebase --abort`") {
		t.Errorf("the agent was told %q", told)
	}
	if notes := b.events(task, store.EventTypeSystem); !strings.Contains(notes, "The agent has left an unfinished git rebase in shop.") {
		t.Errorf("the timeline does not say why the work did not land:\n%s", notes)
	}
}

// TestPublish_TheRemoteEndsThePush keeps the line where it is when the remote answers and then
// does not take the work, and lands it once the remote is in order.
func TestPublish_TheRemoteEndsThePush(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	task := b.addWork("work.txt", "edit")
	git(t, repo, "config", "remote.origin.receivepack", "false")
	b.accept(task)
	runner.WaitUntil(t, "the line stands still", func() bool { return b.Question(t.Context(), repo) != nil })
	if q := b.Question(t.Context(), repo); q.NoAnswer == "" || q.Branch != "main" || b.task(task).Status != store.TaskStatusCommitting {
		t.Errorf("the question is %+v, and the task is %s", q, b.task(task).Status)
	}
	git(t, repo, "config", "--unset", "remote.origin.receivepack")
	if _, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo}); err != nil {
		t.Fatal(err)
	}
	b.settle()
	wantDone(t, b.task(task))
	wantBoth(t, origin, repo, "change work.txt")
}

// TestPublish_ARestartBetweenTwoRepositories brings the work to the second one only: the first
// has it since before the server stopped.
func TestPublish_ARestartBetweenTwoRepositories(t *testing.T) {
	t.Parallel()
	first, second := namedRepo(t, "a-first"), namedRepo(t, "b-second")
	origins := map[string]string{first: testrepo.Publish(t, first), second: testrepo.Publish(t, second)}
	dir := shipsFrom(t, push, first, second)
	b := serverIn(t, dir, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	for _, repo := range []string{first, second} {
		commit(t, task.WorktreePaths[repo], "work.txt", "edit")
	}
	git(t, second, "config", "remote.origin.receivepack", "false")
	b.accept(task)
	runner.WaitUntil(t, "the line of the second stands still", func() bool { return b.Question(t.Context(), second) != nil })
	b.Shutdown()
	b.store.Close()

	git(t, second, "config", "--unset", "remote.origin.receivepack")
	next := serverIn(t, dir, nil)
	go next.KeepLine(t.Context())
	runner.WaitUntil(t, "the work has landed", func() bool { return next.task(task).Status != store.TaskStatusCommitting })
	wantDone(t, next.task(task))
	for repo, origin := range origins {
		wantBoth(t, origin, repo, "change work.txt")
	}
}

// TestPublish_WithoutTheBranchHere lands work on a branch that only the remote has any more, and
// makes none on this computer.
func TestPublish_WithoutTheBranchHere(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	task := b.addWork("work.txt", "edit")
	git(t, repo, "switch", "-q", "-c", "mine")
	git(t, repo, "branch", "-q", "-D", "main")
	wantDone(t, b.land(task))
	if got := strings.Join(history(t, origin, "main"), ","); got != "start,change work.txt" {
		t.Errorf("the remote has %s", got)
	}
	if got, notes := git(t, repo, "branch", "--format=%(refname:short)"), b.events(task, store.EventTypeSystem); got != "mine" || strings.Contains(notes, "not updated") {
		t.Errorf("the branches here are %q, and the timeline says:\n%s", got, notes)
	}
}

// TestLine_ThePersonEditsDuringTheCheck has a person save a file in a folder without git while
// the work is checked that changes it too. It is not overwritten: the agent brings both together.
func TestLine_ThePersonEditsDuringTheCheck(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	file, mine := filepath.Join(folder, "a.txt"), filepath.Join(t.TempDir(), "mine")
	writeFile(t, file, "start")
	writeFile(t, mine, "of the person")
	b := ships(t, here, among(rule{Match: "a.txt", Replies: []reply{edits("both together", "a.txt", "of both")}}), folder).checked("cp " + mine + " " + file)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "a.txt"), "of the task")
	task = b.land(task)
	if got := readFile(file); got != "of the person" || task.Status != store.TaskStatusWaiting || len(b.taskLaunches()) == 0 {
		t.Fatalf("the file has %q, and the task is %s after %d agents", got, task.Status, len(b.taskLaunches()))
	}
	wantDone(t, b.land(task))
	if got := readFile(file); got != "of both" {
		t.Errorf("the file has %q, want the work of both", got)
	}
}
