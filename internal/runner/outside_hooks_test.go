// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// tracing returns a command for a repository that notes each of its runs, by its argument,
// in the file ran, and then does what script does.
func tracing(t *testing.T, repo, script string) (command string, ran func() string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "ran")
	return testrepo.Command(t, repo, "echo $1 >> '"+filepath.ToSlash(file)+"'; "+script),
		func() string {
			if !exists(file) {
				return ""
			}
			return strings.Join(strings.Fields(readFile(file)), ",")
		}
}

// outcomes are the runs of a task, each as its name and how it has ended.
func outcomes(task *store.Task) string {
	var list []string
	for _, run := range task.Hooks {
		list = append(list, run.Name+": "+string(run.Outcome))
	}
	return strings.Join(list, ", ")
}

// The first hook that fails keeps those after it from running, and once the agent has changed
// the work all of them run on it.
func TestLandingHooks_RunInTheirOrder(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "test $1 != unit || test -e fixed.txt")
	b := ships(t, here, taskRules(reply{Files: map[string]string{"fixed.txt": "yes"}, Git: [][]string{{"add", "fixed.txt"}, {"commit", "-m", "fix it"}}, Stdout: says("fixed").Stdout}), repo)
	b.atLanding(hooks.Hook{Run: command + " lint"}, hooks.Hook{Run: command + " unit", Name: "Unit tests"}, hooks.Hook{Run: command + " all"})

	got := b.land(b.addWork("work.txt", "edit"))
	wantDone(t, got)
	if ran() != "lint,unit,lint,unit,all" {
		t.Errorf("ran %s", ran())
	}
	if want := command + " lint: passed, Unit tests: passed, " + command + " all: passed"; outcomes(got) != want {
		t.Errorf("the runs are %s, want %s", outcomes(got), want)
	}
}

// The agent hears which command failed, how and where, the end of what it printed, and where
// it finds all of that.
func TestLandingHooks_WhatTheAgentHears(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command := testrepo.Command(t, repo, `echo the first line; i=0; while [ $i -lt 2000 ]; do echo in between; i=$((i+1)); done; echo fixed.txt is missing; exit 3`)
	b := ships(t, here, taskRules(says("no idea"), says("no idea"), says("no idea")), repo)
	b.atLanding(hooks.Hook{Run: command, Name: "Unit tests", Within: "app"})
	got := b.land(b.addWork(filepath.Join("app", "work.txt"), "edit"))
	wantStop(t, got, store.ProblemCheck, "3 times")

	told := strings.Join(b.taskLaunches()[0].Args, " ")
	for _, want := range []string{"`" + command + "` fails", "exit status 3", "in the folder `app`", "fixed.txt is missing"} {
		if !strings.Contains(told, want) {
			t.Errorf("the agent was not told %q", want)
		}
	}
	if strings.Contains(told, "the first line") || strings.Contains(got.Landing.Stop.Detail, "the first line") {
		t.Error("the message has all of a long output")
	}
	at := regexp.MustCompile(`All of its output is in (\S+)\.`).FindStringSubmatch(told)
	if at == nil || filepath.Base(at[1]) != "unit-tests.log" {
		t.Fatalf("the agent does not know where the output is: %v", at)
	}
	stored, err := b.store.HookOutput(t.Context(), got.ID, got.Hooks[0].ID, 0)
	if all := readFile(at[1]); err != nil || all != string(stored) || !strings.HasPrefix(all, "the first line") || !strings.HasSuffix(all, "fixed.txt is missing") {
		t.Errorf("the agent finds %d bytes, and %d are stored (%v)", len(all), len(stored), err)
	}
}

func TestLandingHooks_KnowTheWork(t *testing.T) {
	t.Parallel()
	const knows = `git show HEAD:work.txt >/dev/null && test "$WALLFACER_MOMENT" = landing && test "$(git diff --name-only $WALLFACER_BASE $WALLFACER_COMMIT)" = work.txt || { env | grep WALLFACER; exit 1; }`
	repo, plain := runner.NewRepo(t), t.TempDir()
	writeFile(t, filepath.Join(plain, "a.txt"), "start\n")
	for name, folder := range map[string]string{"a repository": repo, "a folder without history": plain} {
		t.Run(name, func(t *testing.T) {
			b := ships(t, here, taskRules(), folder)
			task, copied := b.addWorktreeTask(store.TaskStatusWaiting)
			b.checked(testrepo.Command(t, copied, knows))
			commit(t, copied, "work.txt", "edit")
			if folder == repo {
				commit(t, repo, "other.txt", "meanwhile")
			}
			wantDone(t, b.land(task))
		})
	}
}

// What has passed says the same as long as the files are the same.
func TestLandingHooks_NotAgainOnTheSameFiles(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	b := ships(t, here, nil, repo).checked(command + " all")
	task := b.addWork("README.md", "work")
	writeFile(t, filepath.Join(repo, "README.md"), "mine")
	wantStop(t, b.land(task), store.ProblemInTheWay, "README.md")
	wantStop(t, b.land(task), store.ProblemInTheWay, "README.md")
	if ran() != "all" {
		t.Errorf("on the same files: ran %s", ran())
	}

	git(t, repo, "checkout", "README.md")
	commit(t, repo, "other.txt", "meanwhile")
	wantDone(t, b.land(task))
	if ran() != "all,all" {
		t.Errorf("after a change of others: ran %s", ran())
	}
}

// Of two repositories one has a list of its own. The workspace of the task decides, and not
// one that somebody else looks at.
func TestLandingHooks_OfTheWorkspaceOfTheTask(t *testing.T) {
	t.Parallel()
	api, web := runner.NewRepo(t), runner.NewRepo(t)
	ofAPI, ranAPI := tracing(t, api, "test $1 != wrong")
	ofWeb, ranWeb := tracing(t, web, "test $1 != wrong")
	b := ships(t, here, nil, api, web)
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{hooks.Landing: {{Run: ofAPI + " all"}}}
		w.HooksOf = map[string]hooks.Hooks{web: {hooks.Landing: {{Run: ofWeb + " own"}}}}
	})
	mgr := b.cfg.WorkspaceManager
	other, err := mgr.Create("", []string{api}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Update(other.ID, func(w *workspace.Workspace) error {
		w.Hooks = hooks.Hooks{hooks.Landing: {{Run: ofAPI + " wrong"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, leave, err := mgr.Open(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer leave()

	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	for _, copied := range b.task(task).WorktreePaths {
		commit(t, copied, "work.txt", "edit")
	}
	wantDone(t, b.land(task))
	if ranAPI() != "all" || ranWeb() != "own" {
		t.Errorf("ran %q for the api and %q for the web", ranAPI(), ranWeb())
	}
}

// A folder that is not in the work is nothing that the agent could have broken.
func TestLandingHooks_InAFolderThatIsNotThere(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, nil, repo)
	b.atLanding(hooks.Hook{Run: "git status", Within: "app"})
	got := b.land(b.addWork("work.txt", "edit"))
	wantStop(t, got, store.ProblemCheck, "`git status` could not run")
	if outcomes(got) != "git status: impossible" || !strings.Contains(got.Landing.Stop.Detail, "app") {
		t.Errorf("%s, %q", outcomes(got), got.Landing.Stop.Detail)
	}
}

// An agent looks at accepted work before it has its turn. Others land meanwhile, and what the
// agent has against the work goes to the agent of the task.
func TestLandingHooks_AnAgentLooksFirst(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	looks := says("The name is wrong.\nFAIL")
	looks.Hold, looks.Files = true, map[string]string{"mine.txt": "of the reader"}
	b := ships(t, here, among(rule{Match: hookPrompt, Replies: []reply{looks, says("PASS")}}, rule{Replies: []reply{edits("renamed", "renamed.txt", "yes")}}), repo)
	first := b.addWork("work.txt", "edit")
	b.atLanding(hooks.Hook{Ask: "Look at the names.", Name: "Names"}, hooks.Hook{Run: "git status", Name: "Status"})
	b.accept(first)
	runner.WaitUntil(t, "the agent looks", func() bool { return len(b.taskLaunches()) == 1 })
	b.atLanding()
	second := b.addWork("second.txt", "edit")
	b.accept(second)
	runner.WaitUntil(t, "the second has landed", func() bool { return b.task(second).Status == store.TaskStatusDone })
	if got := b.task(first); outcomes(got) != "Names: " {
		t.Errorf("the second has landed after %s, want it to pass the first while its agent looks", outcomes(got))
	}
	b.atLanding(hooks.Hook{Ask: "Look at the names.", Name: "Names"}, hooks.Hook{Run: "git status", Name: "Status"})
	b.release()
	b.settle()

	got := b.task(first)
	wantDone(t, got)
	if outcomes(got) != "Names: passed, Status: passed" {
		t.Errorf("the runs are %s", outcomes(got))
	}
	if told := b.told(1); !strings.Contains(told, `"Names" has judged the work`) || !strings.Contains(told, "The name is wrong.") {
		t.Errorf("the agent is told %q", told)
	}
	if !exists(filepath.Join(repo, "work.txt")) || !exists(filepath.Join(repo, "renamed.txt")) || exists(filepath.Join(repo, "mine.txt")) {
		t.Error("the repository has not the work alone")
	}
}

// Work that an agent has passed when it was done is not looked at again before it lands. A second
// look would get no answer here, and the work would not land.
func TestLandingHooks_AnAgentLooksOnce(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	names := hooks.Hook{Ask: "Look at the names.", Name: "Names"}
	b := ships(t, here, among(rule{Match: hookPrompt, Replies: []reply{says("PASS")}}, rule{Replies: []reply{edits("done", "work.txt", "new")}}), repo)
	b.set(func(w *workspace.Workspace) { w.Hooks = hooks.Hooks{hooks.Done: {names}, hooks.Landing: {names}} })
	task := b.run(b.begin())
	wantWaits(t, task, "Names: passed")

	b.accept(task)
	b.settle()
	got := b.task(task)
	wantDone(t, got)
	if outcomes(got) != "Names: passed" {
		t.Errorf("the runs are %s", outcomes(got))
	}
}
