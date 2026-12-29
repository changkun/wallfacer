// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// hookPrompt is in what an agent is told that follows the instruction of a hook.
const hookPrompt = "This is about the work on a task"

// whenDone returns a server whose workspace runs hooks when an agent is done. The agents of the
// hooks get the replies of theirs, and the agent of the task the others.
func whenDone(t *testing.T, list []hooks.Hook, theirs, replies []reply, folders ...string) *bench {
	t.Helper()
	b := ships(t, here, append([]rule{{Match: hookPrompt, Replies: theirs}}, taskRules(replies...)...), folders...)
	b.atDone(list...)
	return b
}

func (b *bench) atDone(list ...hooks.Hook) {
	b.t.Helper()
	b.set(func(w *workspace.Workspace) { w.Hooks = hooks.Hooks{hooks.Done: list} })
}

// edits is a run of the agent that writes a file and ends with text.
func edits(text, name, content string) reply {
	rep := says(text)
	rep.Files = map[string]string{name: content}
	return rep
}

func (b *bench) begin() *store.Task {
	b.t.Helper()
	return b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
}

// wantWaits checks that a task waits for its person, with these runs of hooks.
func wantWaits(t *testing.T, got *store.Task, runs string) {
	t.Helper()
	if got.Status != store.TaskStatusWaiting || got.FailureCategory != "" {
		t.Errorf("status %s, failure %q, want it to wait for its person", got.Status, got.FailureCategory)
	}
	if outcomes(got) != runs {
		t.Errorf("the runs are %q, want %q", outcomes(got), runs)
	}
}

func (b *bench) outputOf(task *store.Task, run, answer int) string {
	b.t.Helper()
	out, err := b.store.HookOutput(b.t.Context(), task.ID, task.Hooks[run].ID, answer)
	if err != nil {
		b.t.Fatal(err)
	}
	return string(out)
}

// All hooks run, on the files as they are, and the agent hears of all that have failed in one
// message.
func TestDone_TheAgentPutsRightWhatFails(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, `test "$WALLFACER_MOMENT" = done && test -z "$WALLFACER_COMMIT" && test "$(git diff --name-only $WALLFACER_BASE)" = README.md || { env | grep WALLFACER; exit 9; }; `+
		`test $1 = size || test -e $1.txt || { echo $1.txt is missing; exit 3; }`)
	b := whenDone(t, []hooks.Hook{{Run: command + " lint"}, {Run: command + " unit", Name: "Unit tests"}, {Run: command + " size"}}, nil, []reply{
		edits("a first try", "README.md", "changed\n"), edits("half of it", "lint.txt", "yes"), edits("all of it", "unit.txt", "yes"), says("nothing new"),
	}, repo)
	task := b.run(b.begin())

	wantWaits(t, task, command+" lint: passed, Unit tests: passed, "+command+" size: passed")
	if ran() != "lint,unit,size,lint,unit,size,lint,unit,size" {
		t.Errorf("ran %s", ran())
	}
	if text(task.Result) != "all of it" || task.HookRounds != 0 || len(task.Inbox) != 0 {
		t.Errorf("result %q after %d rounds, with %+v", text(task.Result), task.HookRounds, task.Inbox)
	}
	first, second := b.told(1), b.told(2)
	for _, want := range []string{"it does not pass", "`" + command + " lint` fails (exit status 3)", "lint.txt is missing", "`" + command + " unit` fails (exit status 3)", "unit.txt is missing"} {
		if !strings.Contains(first, want) {
			t.Errorf("the agent is told %q, want %q in it", first, want)
		}
	}
	if strings.Contains(first, "size") || strings.Contains(second, "lint") || !strings.Contains(second, "unit.txt is missing") {
		t.Errorf("the agent hears of what passes: %q, then %q", first, second)
	}
	at := regexp.MustCompile(`All of its output is in (\S+)\.`).FindStringSubmatch(second)
	if at == nil || readFile(at[1]) != "unit.txt is missing" {
		t.Errorf("the output is not where the agent looks: %v", at)
	}
	if got := len(strings.Split(b.events(task, store.EventTypeMessage), "\n")) - 1; got != 2 {
		t.Errorf("%d messages, want one for each round", got)
	}
	if git(t, task.WorktreePaths[repo], "log", "--format=%s") != "start" {
		t.Error("something was committed")
	}

	// What has passed is not run again on the same files.
	b.tell(task, "why?")
	if n := strings.Count(ran(), ","); n != 8 {
		t.Errorf("ran %s after a turn that changed nothing", ran())
	}
}

// Work that keeps failing goes to its person, whose word begins the count again.
func TestDone_AfterThreeRoundsThePersonIsAsked(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "echo not yet; exit 1")
	var tries []reply
	for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
		tries = append(tries, edits("tried", "work.txt", "try "+n))
	}
	b := whenDone(t, []hooks.Hook{{Run: command + " unit"}}, nil, tries, repo)
	task := b.run(b.begin())
	want := func(turns int) {
		t.Helper()
		if n := len(b.taskLaunches()); n != turns || strings.Count(ran(), "unit") != turns {
			t.Errorf("%d turns, and the hook ran as %s, want %d of both", n, ran(), turns)
		}
		waiting := task.WaitingMessages()
		if len(waiting) != 1 || waiting[0].About != store.AboutCheck || !strings.Contains(waiting[0].Text, "not yet") {
			t.Errorf("the agent would hear %+v", waiting)
		}
	}
	wantWaits(t, task, command+" unit: failed")
	want(3)
	task = b.tell(task, "use the other library")
	if told := b.told(3); !strings.Contains(told, "use the other library") || !strings.Contains(told, "not yet") {
		t.Errorf("the agent is told %q", told)
	}
	wantWaits(t, task, command+" unit: failed")
	want(6)
}

// An agent that changes nothing after it was told of a failure has found another reason than its work.
// It is not asked a second time.
func TestDone_WhatIsNotBecauseOfTheWorkIsForThePerson(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "test -e $1.txt || { echo connection refused; exit 1; }")
	b := whenDone(t, []hooks.Hook{{Run: command + " unit"}}, nil, []reply{
		edits("done", "work.txt", "work"), says("The server does not answer."), edits("another way", "unit.txt", "yes"),
	}, repo)
	task := b.run(b.begin())
	wantWaits(t, task, command+" unit: failed")
	// It ran once more, because the agent can have put right what is not among the files.
	if n := len(b.taskLaunches()); n != 2 || ran() != "unit,unit" {
		t.Errorf("%d turns, and the hooks ran as %s", n, ran())
	}
	if told := b.told(1); !strings.Contains(told, "change nothing, and say what it is") {
		t.Errorf("the agent is told %q, want that it may leave its work as it is", told)
	}
	wantWaits(t, b.tell(task, "Do without the server."), command+" unit: passed")
}

// A command that is not there says nothing about the work. The person hears of it and not the
// agent, and it runs again when they want that.
func TestDone_WhatCannotRunIsForThePerson(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	file := filepath.Join(t.TempDir(), "installed")
	command, ran := tracing(t, repo, "test -e '"+filepath.ToSlash(file)+"' || exit 127")
	b := whenDone(t, []hooks.Hook{{Run: command + " unit"}}, nil, []reply{edits("done", "work.txt", "new"), says("nothing new")}, repo)
	task := b.run(b.begin())
	wantWaits(t, task, command+" unit: impossible")
	if len(b.taskLaunches()) != 1 || len(task.Inbox) != 0 {
		t.Errorf("%d turns, the agent would hear %+v", len(b.taskLaunches()), task.Inbox)
	}

	writeFile(t, file, "")
	task = b.tell(task, "why?")
	wantWaits(t, task, command+" unit: impossible")
	b.again(task)
	b.HooksBackground(task.ID, task.Hooks[0].Of)
	b.settle()
	wantWaits(t, b.task(task), command+" unit: passed")
	if ran() != "unit,unit" || len(b.taskLaunches()) != 2 {
		t.Errorf("ran %s with %d turns, want it to run again without an agent", ran(), len(b.taskLaunches()))
	}
	b.again(task)
	b.HooksBackground(task.ID, "")
	b.settle()
	if wantWaits(t, b.task(task), command+" unit: passed"); ran() != "unit,unit" {
		t.Errorf("ran %s although nothing is new", ran())
	}
}

// What a hook changes stays and is part of the work, and the history says who has changed it.
func TestDone_AFormatterChangesTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, `case $1 in format) echo tidy > work.txt; echo more > more.txt;; *) test "$(cat work.txt)" = tidy;; esac`)
	b := whenDone(t, []hooks.Hook{{Run: command + " format", Name: "Format"}, {Run: command + " unit", Name: "Unit tests"}}, nil,
		[]reply{edits("done", "work.txt", "untidy"), says("nothing new")}, repo)
	task := b.run(b.begin())
	wantWaits(t, task, "Format: passed, Unit tests: passed")
	if got := readFile(filepath.Join(task.WorktreePaths[repo], "work.txt")); got != "tidy\n" {
		t.Errorf("the file has %q", got)
	}
	if said := b.events(task, store.EventTypeSystem); !strings.Contains(said, "`Format` changed `more.txt`, `work.txt`.") {
		t.Errorf("the history does not name the files: %s", said)
	}
	if b.tell(task, "why?"); ran() != "format,unit" {
		t.Errorf("ran %s, want nothing new on the files that the formatter has left", ran())
	}
}

// The copy is made ready again when the agent has changed what it was made ready from.
func TestDone_InACopyThatIsReady(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "test $1 = unit || test ! -e wrong.txt")
	wrong := edits("done", "wrong.txt", "")
	wrong.Files["packages.lock"] = "2"
	right := edits("mended", "packages.lock", "3")
	right.Git = [][]string{{"clean", "-fq", "wrong.txt"}}
	b := whenDone(t, nil, nil, []reply{edits("done", "work.txt", "new"), wrong, right}, repo)
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{hooks.Made: {{Run: command + " install", Again: []string{"packages.lock"}}}, hooks.Done: {{Run: command + " unit"}}}
	})
	task := b.run(b.begin())
	if wantWaits(t, task, command+" install: passed, "+command+" unit: passed"); ran() != "install,unit" {
		t.Errorf("ran %s", ran())
	}
	task = b.tell(task, "use the new package")
	if wantWaits(t, task, command+" install: passed, "+command+" unit: passed"); ran() != "install,unit,install,install,unit" {
		t.Errorf("ran %s, want no test in a copy that is not ready", ran())
	}
	if told := b.told(2); !strings.Contains(told, "gets the working copy of") || !strings.Contains(told, "it does not pass") {
		t.Errorf("the agent is told %q", told)
	}
}

// Hooks run where the task has changed something, each with the list of its folder.
func TestDone_InTheFoldersThatHaveChanged(t *testing.T) {
	t.Parallel()
	api, web, plain := runner.NewRepo(t), runner.NewRepo(t), t.TempDir()
	writeFile(t, filepath.Join(plain, "a.txt"), "start\n")
	ofAPI, ranAPI := tracing(t, api, "test $1 = all")
	ofWeb, ranWeb := tracing(t, web, "test $1 = own")
	replies := []reply{
		edits("done", filepath.Join("..", filepath.Base(web), "work.txt"), "new"),
		{Stdout: says("more").Stdout, Files: map[string]string{"work.txt": "new", filepath.Join("..", filepath.Base(plain), "a.txt"): "new"}},
	}
	b := whenDone(t, nil, nil, replies, api, web, plain)
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{hooks.Done: {{Run: ofAPI + " all", Name: "all"}}}
		w.HooksOf = map[string]hooks.Hooks{web: {hooks.Done: {{Run: ofWeb + " own", Name: "own"}}}, plain: {hooks.Done: {{Run: "git status", Name: "plain"}}}}
	})
	task := b.run(b.begin())
	if wantWaits(t, task, "own: passed"); exists(filepath.Join(task.WorktreePaths[api], "work.txt")) || ranWeb() != "own" || task.Hooks[0].Folder != web {
		t.Errorf("ran %q for the api and %q for the web: %+v", ranAPI(), ranWeb(), task.Hooks)
	}
	task = b.tell(task, "and the api")
	runs := strings.Split(outcomes(task), ", ")
	slices.Sort(runs)
	if !slices.Equal(runs, []string{"all: passed", "own: passed", "plain: passed"}) || ranAPI() != "all" || ranWeb() != "own" {
		t.Errorf("the runs are %v, ran %q for the api and %q for the web", runs, ranAPI(), ranWeb())
	}
	// A hook that is not set any more says nothing about the work.
	b.atDone()
	b.again(task)
	b.HooksBackground(task.ID, "")
	b.settle()
	if got := outcomes(b.task(task)); strings.Contains(got, "all") {
		t.Errorf("the runs are %s", got)
	}
}

// An agent follows an instruction once for all of the work, and only reads. It says whether the
// work passes, and the agent of the task hears why it does not.
func TestDone_AnAgentReads(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, _ := tracing(t, repo, "test ! -e left.txt")
	refuses := says("The word is spelled wrong.\n\nFAIL")
	refuses.Files = map[string]string{"left.txt": "mine", "work.txt": "changed by the reader", "README.md": "mine"}
	refuses.Git = [][]string{{"add", "left.txt"}, {"commit", "-m", "mine"}}
	shown := func(word string) string {
		return `{"requirements": [{"given": 1, "by": "output", "run": "cat work.txt", "after": "` + word + `"}]}`
	}
	b := whenDone(t, []hooks.Hook{{Ask: "Look for spelling mistakes.", Name: "Spelling"}, {Run: command + " unit", Name: "Unit tests"}},
		[]reply{refuses, says("All is well.\n\n**PASS**")}, []reply{showing("wrote it", shown("thee"), map[string]string{"work.txt": "thee"}), showing("spelled it", shown("the"), map[string]string{"work.txt": "the"})}, repo)
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "write the word", Criteria: "It is English"})
	task = b.run(task)

	wantWaits(t, task, "Unit tests: passed, Spelling: passed")
	ran := b.taskLaunches()
	if len(ran) != 4 {
		t.Fatalf("%d turns", len(ran))
	}
	asked, told := b.told(1), b.told(2)
	for _, want := range []string{"Look for spelling mistakes.", "write the word", "It is English", "wrote it", filepath.Join(b.taskDir(task), "evidence", "evidence.json"), "diff --stat", "Do not change files", "PASS or FAIL"} {
		if !strings.Contains(asked, want) {
			t.Errorf("the reader is told %q, want %q in it", asked, want)
		}
	}
	if !strings.Contains(told, `"Spelling" has judged the work`) || !strings.Contains(told, "The word is spelled wrong.") || !strings.Contains(told, "s1") {
		t.Errorf("the agent of the task is told %q in its own conversation", told)
	}
	wt := task.WorktreePaths[repo]
	if exists(filepath.Join(wt, "left.txt")) || readFile(filepath.Join(wt, "work.txt")) != "the" || git(t, wt, "log", "--format=%s") != "start" || git(t, wt, "diff", "HEAD", "--", "README.md") != "" {
		t.Errorf("what the reader has changed is still there: %s", git(t, wt, "status", "--short"))
	}
	run := task.Hooks[1]
	if run.Kind != hooks.Instruction || run.Folder != "" || len(run.Answers) != 1 || run.Answers[0].Turn != 4 || run.Answers[0].Outcome != hooks.Passed || b.outputOf(task, 1, 0) != "All is well.\n\n**PASS**" {
		t.Errorf("the run is %+v", run)
	}
	if text(task.Result) != "spelled it" || task.Turns != 4 || task.UsageBreakdown[store.SandboxActivityHook].CostUSD != 1 {
		t.Errorf("result %q after %d turns for %v, want that of its own agent, and what the reader costs", text(task.Result), task.Turns, task.UsageBreakdown)
	}
	if step := task.Steps[3]; step.Name != "Spelling" || step.Turn != 4 || step.Outcome != store.StepDone {
		t.Errorf("the turn of the reader is %+v", step)
	}
}

// An agent that may change files works first, so that the commands see what it has changed.
func TestDone_AnAgentChangesTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, `test "$(cat work.txt)" = short`)
	b := whenDone(t, []hooks.Hook{{Run: command + " unit", Name: "Unit tests"}, {Ask: "Look again.", Name: "Look"}, {Ask: "Make it shorter.", Name: "Simplify", Changes: true}},
		[]reply{edits("It is short now.\nPASS", "work.txt", "short"), says("PASS")}, []reply{edits("wrote it", "work.txt", "long"), says("checked it again"), says("nothing new")}, repo)
	task := b.run(b.begin())
	wantWaits(t, task, "Simplify: passed, Unit tests: passed, Look: passed")
	if asked := b.told(1); !strings.Contains(asked, "You may change files") {
		t.Errorf("the agent is told %q", asked)
	}
	if got := readFile(filepath.Join(task.WorktreePaths[repo], "work.txt")); got != "short" {
		t.Errorf("the file has %q", got)
	}
	if said := b.events(task, store.EventTypeSystem); !strings.Contains(said, "`Simplify` changed `work.txt`.") {
		t.Errorf("the history does not name the files: %s", said)
	}
	if b.tell(task, "why?"); ran() != "unit" || len(b.taskLaunches()) != 5 {
		t.Errorf("ran %s, and %d turns", ran(), len(b.taskLaunches()))
	}
}

// What the agent of the task has checked before another one changed its work, it checks again. A
// command such as a formatter does not change what the work does.
func TestDone_WhatWasCheckedIsCheckedAgain(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	shown := func(word string) string {
		return `{"requirements": [{"given": 1, "by": "output", "run": "cat work.txt", "after": "` + word + `"}]}`
	}
	command, ran := tracing(t, repo, `cp work.txt tidy.txt; test "$(cat work.txt)" = shorter`)
	b := whenDone(t, []hooks.Hook{{Run: command + " format", Name: "Format"}, {Ask: "Make it shorter.", Name: "Simplify", Changes: true}},
		[]reply{edits("It is short now.\nPASS", "work.txt", "short")},
		[]reply{showing("wrote it", shown("long"), map[string]string{"work.txt": "long"}), showing("checked it", shown("shorter"), map[string]string{"work.txt": "shorter"})}, repo)
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "write it", Criteria: "It is there"}))

	wantWaits(t, task, "Simplify: passed, Format: passed")
	if asked := b.told(2); !strings.Contains(asked, asksForEvidence) || !strings.Contains(asked, "1. It is there: The files have changed since it was checked.") {
		t.Errorf("the agent of the task is told %q", asked)
	}
	if got := b.evidenceOf(task); len(b.taskLaunches()) != 3 || task.Evidence.LacksSomething() || strings.Contains(got, "(old)") || ran() != "format" {
		t.Errorf("after %d turns and %q the evidence is %s", len(b.taskLaunches()), ran(), got)
	}
}

// Only the word PASS lets work pass, and an agent that could not work has not judged it.
func TestDone_WhatAnAgentAnswers(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer reply
		want   hooks.Outcome
		says   string
	}{
		"without a verdict": {says("I would not know."), hooks.Failed, "I would not know."},
		"with an error":     {ends("no such model", "", true), hooks.Impossible, "no such model"},
		"with nothing":      {reply{Stderr: "broken", Exit: 1}, hooks.Impossible, "broken"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := whenDone(t, []hooks.Hook{{Ask: "Look at it.", Name: "Look"}}, slices.Repeat([]reply{c.answer}, 3), slices.Repeat([]reply{edits("done", "work.txt", "new")}, 3), runner.NewRepo(t))
			task := b.run(b.begin())
			wantWaits(t, task, "Look: "+string(c.want))
			if said := b.outputOf(task, 0, 0); !strings.Contains(said, c.says) {
				t.Errorf("the output is %q, want %q", said, c.says)
			}
			if told := len(task.WaitingMessages()) == 1; told != (c.want == hooks.Failed) {
				t.Errorf("the agent would hear %+v", task.Inbox)
			}
		})
	}
}

// Work that is not finished is not looked at: the agent has a question, or the person has
// written meanwhile.
func TestDone_OnlyWorkThatIsFinished(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	question := showing("Which one?", `{"question": "Which one?"}`, map[string]string{"work.txt": "half"})
	slow := edits("done", "work.txt", "new")
	slow.Hold = true
	b := whenDone(t, []hooks.Hook{{Run: command + " unit"}}, nil, []reply{question, slow, edits("better", "work.txt", "newer")}, repo)
	task := b.run(b.begin())
	if wantWaits(t, task, ""); ran() != "" {
		t.Errorf("ran %s on work with a question", ran())
	}
	b.say(task, "the first")
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 2 })
	b.say(task, "but shorter")
	b.release()
	b.settle()
	if wantWaits(t, b.task(task), command+" unit: passed"); ran() != "unit" || len(b.taskLaunches()) != 3 {
		t.Errorf("ran %s in %d turns, want it once at the end", ran(), len(b.taskLaunches()))
	}
}

// holding returns a hook that runs until the file at release is there. Each run leaves a file of
// its own in begun.
func holding(t *testing.T, repo string) (hook hooks.Hook, begun func() int, release func()) {
	t.Helper()
	dir := t.TempDir()
	at := filepath.ToSlash(dir)
	command := testrepo.Command(t, repo, "echo begun; touch '"+at+"/begun-'$WALLFACER_TASK-$$; i=0; while ! test -e '"+at+"/release' && test $i -lt 1200; do sleep 0.05; i=$((i+1)); done; echo ended")
	return hooks.Hook{Run: command, Name: "Slow"}, func() int {
			files, err := filepath.Glob(filepath.Join(dir, "begun-*"))
			if err != nil {
				t.Fatal(err)
			}
			return len(files)
		}, func() {
			t.Helper()
			writeFile(t, filepath.Join(dir, "release"), "")
		}
}

// Whoever stops the agent of a task stops its hooks as well.
func TestDone_AHookIsStopped(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	slow, begun, release := holding(t, repo)
	defer release()
	b := whenDone(t, []hooks.Hook{slow}, nil, []reply{edits("done", "work.txt", "new"), edits("done", "work.txt", "new")}, repo)

	task := b.begin()
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the hook runs", func() bool { return begun() == 1 })
	if got := b.task(task); got.Status != store.TaskStatusInProgress || outcomes(got) != "Slow: " {
		t.Errorf("while the hook runs the task is %s with %s", got.Status, outcomes(got))
	}
	if err := b.store.StopTurn(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(task.ID)
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || !got.IsStopped() || outcomes(got) != "Slow: stopped" {
		t.Errorf("the task is %s with %s", got.Status, outcomes(got))
	}

	other := b.begin()
	b.RunBackground(other.ID)
	runner.WaitUntil(t, "the other hook runs", func() bool { return begun() == 2 })
	if err := b.store.CancelTask(t.Context(), other.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(other.ID)
	b.settle()
	if got := b.task(other); got.Status != store.TaskStatusCancelled || len(b.taskLaunches()) != 2 {
		t.Errorf("the cancelled task is %s after %d turns", got.Status, len(b.taskLaunches()))
	}
}

// A person can stop the agent just when it has finished.
func TestDone_NoHookBeginsAfterAStop(t *testing.T) {
	t.Parallel()
	b := whenDone(t, []hooks.Hook{{Run: "git status"}}, nil, []reply{held(edits("done", "work.txt", "new"))}, runner.NewRepo(t))
	task := b.begin()
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 1 })
	if err := b.store.StopTurn(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.release()
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || !got.IsStopped() || len(got.Hooks) != 0 {
		t.Errorf("the task is %s with %s", got.Status, outcomes(got))
	}
}

// What a hook prints can be read while it runs.
func TestDone_TheOutputOfAHookThatRuns(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	slow, _, release := holding(t, repo)
	b := whenDone(t, []hooks.Hook{slow}, nil, []reply{edits("done", "work.txt", "new")}, repo)
	task := b.begin()
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the hook runs", func() bool { return len(b.task(task).Hooks) == 1 && b.HookReader(b.task(task).Hooks[0].ID) != nil })
	run := b.task(task).Hooks[0].ID
	reader := b.HookReader(run)
	first, err := reader.ReadChunk(t.Context())
	if err != nil || !strings.HasPrefix(string(first), "begun") {
		t.Fatalf("read %q, %v", first, err)
	}
	release()
	b.settle()
	rest, _ := reader.ReadChunk(t.Context())
	if !strings.Contains(string(first)+string(rest), "ended") || b.HookReader(run) != nil {
		t.Errorf("read %q after it, and it still runs: %t", rest, b.HookReader(run) != nil)
	}
	if got := b.outputOf(b.task(task), 0, 0); got != "begun\nended" {
		t.Errorf("stored %q", got)
	}
}

// Of the commands of several tasks only so many run at the same time as the settings allow.
func TestDone_SoManyAtTheSameTime(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	at := filepath.ToSlash(t.TempDir())
	// Each waits a while for a second one beside it.
	command := testrepo.Command(t, repo, "cd '"+at+"' && touch runs-$$ && i=0; while test $i -lt 10; do test -e \"$(ls -d runs-* | sed -n 2p)\" && touch crowded; sleep 0.05; i=$((i+1)); done; rm runs-$$")
	b := whenDone(t, []hooks.Hook{{Run: command, Name: "Slow"}}, nil, []reply{edits("done", "a.txt", "new"), edits("done", "b.txt", "new")}, repo)
	b.set(func(w *workspace.Workspace) { w.MaxChecks = new(1) })
	tasks := []*store.Task{b.begin(), b.begin()}
	for _, task := range tasks {
		b.RunBackground(task.ID)
	}
	b.settle()
	for _, task := range tasks {
		wantWaits(t, b.task(task), "Slow: passed")
	}
	if exists(filepath.Join(at, "crowded")) {
		t.Error("two hooks ran at the same time")
	}
}

// The hooks that ran when the server stopped run again at the next start, without another turn
// of the agent.
func TestDone_AfterARestart(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	slow, begun, release := holding(t, repo)
	dir := shipsFrom(t, here, repo)
	b := serverIn(t, dir, taskRules(edits("done", "work.txt", "new")))
	b.atDone(slow)
	task := b.begin()
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the hook runs", func() bool { return begun() == 1 })
	b.Shutdown()
	if got := b.task(task); got.Status != store.TaskStatusInProgress {
		t.Errorf("the task is %s when the server has stopped", got.Status)
	}
	b.store.Close()

	next := serverIn(t, dir, taskRules())
	next.RecoverOrphanedTasks(t.Context(), next.store)
	if got := next.task(task); got.Status != store.TaskStatusInProgress {
		t.Fatalf("the task is %s before its hooks have run again", got.Status)
	}
	go next.KeepHooks(t.Context())
	runner.WaitUntil(t, "the hook runs again", func() bool { return begun() == 2 })
	release()
	runner.WaitUntil(t, "the task waits", func() bool { return next.task(task).Status == store.TaskStatusWaiting })
	next.settle()
	got := next.task(task)
	if wantWaits(t, got, "Slow: passed"); text(got.Result) != "done" || len(next.taskLaunches()) != 0 {
		t.Errorf("result %q, and %d more turns", text(got.Result), len(next.taskLaunches()))
	}
	if said := next.events(task, store.EventTypeSystem); strings.Contains(said, "restarted while the agent was working") {
		t.Errorf("the history says %s", said)
	}
}

// Work that a person has accepted already lands after its hooks, unless they fail for good.
func TestDone_ThenTheAcceptedWorkLands(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, _ := tracing(t, repo, "test $1 = landing && test -e fixed.txt || test $1 = done && test ! -e bad.txt")
	fix := func(files map[string]string) reply {
		rep := says("fixed")
		rep.Files = files
		return rep
	}
	b := ships(t, here, among(rule{Replies: []reply{fix(map[string]string{"fixed.txt": "yes"})}}), repo)
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{hooks.Done: {{Run: command + " done", Name: "done"}}, hooks.Landing: {{Run: command + " landing", Name: "landing"}}}
	})
	got := b.land(b.addWork("work.txt", "edit"))
	wantDone(t, got)
	if outcomes(got) != "landing: passed, done: passed" {
		t.Errorf("the runs are %s", outcomes(got))
	}

	b.follow(among(rule{Replies: slices.Repeat([]reply{fix(map[string]string{"fixed.txt": "again", "bad.txt": "yes"})}, 3)}))
	git(t, repo, "rm", "-q", "fixed.txt")
	git(t, repo, "commit", "-qm", "without it")
	got = b.land(b.addWork("more.txt", "edit"))
	if wantWaits(t, got, "landing: failed, done: failed"); got.Landing != nil || exists(filepath.Join(repo, "more.txt")) {
		t.Errorf("work that hooks refuse is accepted: %+v", got.Landing)
	}

	b.follow(among(rule{Replies: []reply{fix(map[string]string{"fixed.txt": "a third time"})}}))
	b.set(func(w *workspace.Workspace) {
		w.Hooks[hooks.Done] = append(w.Hooks[hooks.Done], hooks.Hook{Run: "exit 127", Name: "missing"})
	})
	got = b.land(b.addWork("last.txt", "edit"))
	if wantWaits(t, got, "landing: failed, done: passed, missing: impossible"); got.Landing != nil || exists(filepath.Join(repo, "last.txt")) {
		t.Errorf("work that a hook could not judge is accepted: %+v", got.Landing)
	}
}
