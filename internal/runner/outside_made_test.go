// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// atMade has hooks run when a working copy of the workspace is made.
func (b *bench) atMade(list ...hooks.Hook) {
	b.t.Helper()
	b.set(func(w *workspace.Workspace) { w.Hooks = hooks.Hooks{hooks.Made: list} })
}

// starts creates a task and has its agent work.
func (b *bench) starts() *store.Task {
	b.t.Helper()
	return b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
}

// The hooks run once in the copy, in their order, and know where the work begins. The agent
// works after them.
func TestMadeHooks_BeforeTheAgent(t *testing.T) {
	t.Parallel()
	const knows = `test "$WALLFACER_MOMENT" = made && test "$(git rev-parse HEAD)" = "$WALLFACER_BASE" && test "$PWD" != "$WALLFACER_FOLDER" && echo installed > installed`
	repo := runner.NewRepo(t)
	commit(t, repo, ".gitignore", "installed\n")
	command, ran := tracing(t, repo, knows)
	b := ships(t, here, taskRules(reply{Git: [][]string{{"hash-object", "installed"}}, Stdout: says("done").Stdout}, says("done")), repo)
	b.atMade(hooks.Hook{Run: command + " first", Name: "Install"}, hooks.Hook{Run: command + " second"})

	got := b.starts()
	if got.Status != store.TaskStatusWaiting || outcomes(got) != "Install: passed, "+command+" second: passed" {
		t.Fatalf("the task is %s after %s: %s", got.Status, outcomes(got), text(got.Result))
	}
	got = b.tell(got, "go on")
	if ran() != "first,second" || got.Status != store.TaskStatusWaiting {
		t.Errorf("ran %s, and the task is %s", ran(), got.Status)
	}
	if notes := b.events(got, store.EventTypeSystem); strings.Contains(notes, command) {
		t.Errorf("the history has something about hooks that passed and changed nothing: %s", notes)
	}
	if spans := b.events(got, store.EventTypeSpanStart); strings.Count(spans, `"phase":"hook"`) != 2 || !strings.Contains(spans, `"label":"Install"`) {
		t.Errorf("the times of the task are %s", spans)
	}
}

func TestMadeHooks_InAFolderWithoutHistory(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "a.txt"), "start\n")
	b := ships(t, here, taskRules(says("done"), says("done")), folder)
	b.atMade(hooks.Hook{Run: "git status"})
	first := b.starts()
	second := b.tell(first, "go on")
	if outcomes(second) != "git status: passed" || second.Hooks[0].ID != first.Hooks[0].ID {
		t.Errorf("ran %s, and then %s", outcomes(first), outcomes(second))
	}
}

// The agent has changed the lock file, or the files were away with what was installed.
func TestMadeHooks_Again(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, "lock", "1")
	command, ran := tracing(t, repo, "true")
	b := ships(t, here, taskRules(
		reply{Files: map[string]string{"other.txt": "1"}, Stdout: says("done").Stdout},
		reply{Files: map[string]string{"lock": "2"}, Stdout: says("done").Stdout},
		says("done"), says("done"), says("done"),
	), repo)
	b.atMade(hooks.Hook{Run: command + " install", Again: []string{"lock"}}, hooks.Hook{Run: command + " once"})
	task := b.starts()
	for _, c := range []struct{ after, want string }{
		{"another file has changed", "install,once"},
		{"the lock file has changed", "install,once,install"},
		{"nothing has changed", "install,once,install"},
	} {
		if task = b.tell(task, "go on"); ran() != c.want {
			t.Errorf("after %s: ran %s, want %s", c.after, ran(), c.want)
		}
	}
	b.putAway(task, task.WorktreePaths[repo])
	if b.tell(task, "go on"); ran() != "install,once,install,install,once" {
		t.Errorf("after the files were away: ran %s", ran())
	}
}

// Without its packages the agent would only guess, so it does not start.
func TestMadeHooks_FailBeforeTheAgent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ script, says, detail string }{
		"it fails":      {"echo no such package; exit 3", "failed", "no such package"},
		"it cannot run": {"exit 127", "did not finish", "exit status 127"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			command, ran := tracing(t, repo, "test -e '"+filepath.ToSlash(repo)+"/mended' || { "+c.script+"; }")
			b := ships(t, here, taskRules(says("done")), repo)
			b.atMade(hooks.Hook{Run: command + " install"}, hooks.Hook{Run: command + " after"})
			got := b.starts()
			if got.Status != store.TaskStatusFailed || got.FailureCategory != store.FailureCategoryHook || got.Result != nil {
				t.Fatalf("the task is %s because of %q, with %q", got.Status, got.FailureCategory, text(got.Result))
			}
			if ran() != "install" || len(b.taskLaunches()) != 0 {
				t.Errorf("ran %s, and %d agents", ran(), len(b.taskLaunches()))
			}
			why := b.events(got, store.EventTypeError)
			for _, want := range []string{"`" + command + " install` " + c.says + " in " + filepath.Base(repo), c.detail} {
				if !strings.Contains(why, want) {
					t.Errorf("the history does not have %q: %s", want, why)
				}
			}

			writeFile(t, filepath.Join(repo, "mended"), "")
			if err := b.store.ResetTaskForRetry(t.Context(), got.ID, "do the work", false); err != nil {
				t.Fatal(err)
			}
			if err := b.store.ForceUpdateTaskStatus(t.Context(), got.ID, store.TaskStatusInProgress); err != nil {
				t.Fatal(err)
			}
			if got = b.run(got); got.Status != store.TaskStatusWaiting || ran() != "install,install,after" {
				t.Errorf("after it was mended the task is %s, and ran %s", got.Status, ran())
			}
		})
	}
}

// Later the reason can be in the work, so the agent hears of it. It cannot install a program.
func TestMadeHooks_FailLater(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		code   int
		status store.TaskStatus
	}{"it fails": {3, store.TaskStatusWaiting}, "it cannot run": {127, store.TaskStatusFailed}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			commit(t, repo, "lock", "good")
			command := testrepo.Command(t, repo, fmt.Sprintf(`grep -q good lock || { echo the lock is broken; exit %d; }`, c.code))
			b := ships(t, here, taskRules(reply{Files: map[string]string{"lock": "bad"}, Stdout: says("the answer").Stdout}, says("mended")), repo)
			b.atMade(hooks.Hook{Run: command, Name: "Install", Again: []string{"lock"}})
			got := b.tell(b.starts(), "go on")
			if got.Status != c.status {
				t.Fatalf("the task is %s", got.Status)
			}
			launches := b.taskLaunches()
			if c.status == store.TaskStatusFailed {
				if len(launches) != 1 || got.FailureCategory != store.FailureCategoryHook || text(got.Result) != "the answer" {
					t.Errorf("%d agents have started, and the task failed because of %q with %q", len(launches), got.FailureCategory, text(got.Result))
				}
				return
			}
			for _, want := range []string{"go on", "`" + command + "`", "exit status 3", "the lock is broken", "install.log"} {
				if told := b.told(1); !strings.Contains(told, want) {
					t.Errorf("the agent was not told %q: %s", want, told)
				}
			}
			if notes := b.events(got, store.EventTypeSystem); !strings.Contains(notes, "The agent is told") {
				t.Errorf("the history is %s", notes)
			}
		})
	}
}

// An installation that rewrites a lock file has not done the work of the task.
func TestMadeHooks_ChangeNoFileOfTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, "lock", "1")
	b := ships(t, here, taskRules(says("done")), repo)
	b.atMade(hooks.Hook{Run: testrepo.Command(t, repo, "echo 2 > lock; rm README.md; echo made > made.txt"), Again: []string{"lock"}})
	got := b.starts()
	wt := got.WorktreePaths[repo]
	if readFile(filepath.Join(wt, "lock")) != "1" || !exists(filepath.Join(wt, "README.md")) || !exists(filepath.Join(wt, "made.txt")) {
		t.Errorf("the working copy has %q in the lock file, and %s", readFile(filepath.Join(wt, "lock")), git(t, wt, "status", "--porcelain"))
	}
	notes := b.events(got, store.EventTypeSystem)
	if !strings.Contains(notes, "`README.md`, `lock`. The change was undone") || !strings.Contains(notes, "made.txt") {
		t.Errorf("the history is %s", notes)
	}
}

// Stop and Cancel end the command with everything that it has started.
func TestMadeHooks_AreStoppedLikeAnAgent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		stop func(b *bench, task *store.Task) error
		want store.TaskStatus
	}{
		"stop": {func(*bench, *store.Task) error { return nil }, store.TaskStatusWaiting},
		"cancel": {func(b *bench, task *store.Task) error {
			return b.store.CancelTask(b.t.Context(), task.ID)
		}, store.TaskStatusCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, signs := runner.NewRepo(t), t.TempDir()
			b := ships(t, here, taskRules(says("done")), repo)
			b.atMade(hooks.Hook{Run: testrepo.Command(t, repo, waitFor(signs))})
			task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
			b.RunBackground(task.ID)
			runner.WaitUntil(t, "the hook runs", func() bool { return exists(filepath.Join(signs, "reached")) })
			if err := c.stop(b, task); err != nil {
				t.Fatal(err)
			}
			b.StopAgents(task.ID)
			b.settle()
			got := b.task(task)
			if got.Status != c.want || !strings.HasSuffix(outcomes(got), ": stopped") || len(b.taskLaunches()) != 0 {
				t.Errorf("the task is %s after %s, and %d agents have started", got.Status, outcomes(got), len(b.taskLaunches()))
			}
		})
	}
}

// Each hook can build the whole project, so a computer does not run one for each task.
func TestMadeHooks_TwoAtATime(t *testing.T) {
	t.Parallel()
	repo, signs := runner.NewRepo(t), t.TempDir()
	ran := filepath.Join(signs, "ran")
	const tasks = 5
	b := ships(t, here, taskRules(says("done"), says("done"), says("done"), says("done"), says("done")), repo)
	b.atMade(hooks.Hook{Run: testrepo.Command(t, repo, fmt.Sprintf("echo + >> '%[1]s'; while [ ! -e '%[2]s/go' ]; do sleep 0.02; done; echo - >> '%[1]s'",
		filepath.ToSlash(ran), filepath.ToSlash(signs)))})
	var all []*store.Task
	for range tasks {
		all = append(all, b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
		b.RunBackground(all[len(all)-1].ID)
	}
	runner.WaitUntil(t, "two hooks run and the others wait", func() bool {
		for _, task := range all {
			if b.TaskLogReader(task.ID) == nil {
				return false
			}
		}
		return strings.Count(readFile(ran), "+") >= 2
	})
	for range 40 { // as long as the start of a hook takes, or longer
		git(t, repo, "status")
	}
	writeFile(t, filepath.Join(signs, "go"), "")
	b.settle()
	now, most := 0, 0
	for sign := range strings.FieldsSeq(readFile(ran)) {
		if sign == "+" {
			now++
		} else {
			now--
		}
		most = max(most, now)
	}
	if most != 2 || now != 0 || strings.Count(readFile(ran), "+") != tasks {
		t.Errorf("%d ran at the same time: %s", most, strings.Join(strings.Fields(readFile(ran)), ""))
	}
}

// A commit of somebody else has another lock file, so the work lands with what that needs, or
// not at all.
func TestMadeHooks_BeforeThoseOfTheLanding(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, "lock", "1")
	command, ran := tracing(t, repo, `if test $1 = install; then test "$(cat lock)" != broken; echo mine > lock; test "$(git show HEAD:lock)" != broken; fi`)
	b := ships(t, here, taskRules(says("done"), says("done"),
		reply{Files: map[string]string{"lock": "3"}, Git: [][]string{{"commit", "-am", "mend"}}, Stdout: says("mended").Stdout}), repo)
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{
			hooks.Made:    {{Run: command + " install", Again: []string{"lock"}}},
			hooks.Landing: {{Run: command + " check"}},
		}
	})
	task := b.starts()
	commit(t, task.WorktreePaths[repo], "work.txt", "work")
	commit(t, repo, "lock", "2")
	got := b.land(task)
	wantDone(t, got)
	if ran() != "install,install,check" {
		t.Errorf("ran %s", ran())
	}
	if readFile(filepath.Join(repo, "lock")) != "2" {
		t.Errorf("the lock file has landed as %q", readFile(filepath.Join(repo, "lock")))
	}

	task = b.starts()
	commit(t, task.WorktreePaths[repo], "more.txt", "work")
	commit(t, repo, "lock", "broken")
	got = b.land(task)
	wantDone(t, got)
	if told := b.told(2); !strings.Contains(told, "Your work was accepted") || !strings.Contains(told, command+" install") {
		t.Errorf("the agent was told %s", told)
	}
}

// Whoever works in the copy outside of a run finds it ready as well, and sees what is printed.
func TestMakeReady(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "echo packages; echo 2 > lock; test ! -e '"+filepath.ToSlash(repo)+"/broken'")
	b := ships(t, here, nil, repo)
	b.atMade(hooks.Hook{Run: command + " install"})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	all := "$ " + command + " install\npackages"
	ready := func(repeat bool, want string) error {
		t.Helper()
		var printed strings.Builder
		err := b.MakeReady(t.Context(), task.ID, repeat, &printed)
		if strings.TrimSpace(printed.String()) != want {
			t.Errorf("printed %q, want %q", printed.String(), want)
		}
		return err
	}
	if err := ready(false, all); err != nil {
		t.Fatal(err)
	}
	if err := ready(false, ""); err != nil {
		t.Fatal(err)
	}
	if err := ready(true, all); err != nil {
		t.Fatal(err)
	}
	// Somebody can edit the files meanwhile, so nothing is taken back.
	if !exists(filepath.Join(wt, "lock")) || ran() != "install,install" {
		t.Errorf("ran %s, %s", ran(), git(t, wt, "status", "--porcelain"))
	}
	if err := os.WriteFile(filepath.Join(repo, "broken"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ready(true, all); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Errorf("a hook that fails is %v", err)
	}
	if ready(false, all) == nil {
		t.Error("the copy counts as ready after a hook has failed in it")
	}
}

// A preview and a turn that begin at the same time do not install the same packages twice.
func TestMakeReady_OnceForAllWhoWait(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	b := ships(t, here, nil, repo)
	b.atMade(hooks.Hook{Run: command + " install"})
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	var all errgroup.Group
	for range 4 {
		all.Go(func() error { return b.MakeReady(t.Context(), task.ID, false, io.Discard) })
	}
	if err := all.Wait(); err != nil || ran() != "install" {
		t.Errorf("ran %s, %v", ran(), err)
	}
}
