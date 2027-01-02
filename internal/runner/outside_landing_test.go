// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// ships returns a server whose workspace has the folders and a choice about how
// work lands.
func ships(t *testing.T, s shipchoice.Shipping, rules []rule, folders ...string) *bench {
	t.Helper()
	return serverIn(t, shipsFrom(t, s, folders...), rules)
}

// shipsFrom returns a folder in which serverIn finds this workspace.
func shipsFrom(t *testing.T, s shipchoice.Shipping, folders ...string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	mgr := workspacetest.Manager(t, dir)
	s.Release = shipchoice.ReleaseNone
	ws, err := mgr.Create("", folders, "")
	if err == nil {
		_, err = mgr.Update(ws.ID, func(w *workspace.Workspace) error { w.Shipping = s; return nil })
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// serverIn is a server whose workspace, tasks and worktrees are in dir. Another
// one in the same dir goes on where the first has ended.
func serverIn(t *testing.T, dir string, rules []rule, configure ...func(*runner.RunnerConfig)) *bench {
	t.Helper()
	mgr := workspacetest.Manager(t, dir)
	all, err := mgr.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	b := newBench(t, all[0].Folders, rules, append(configure, func(c *runner.RunnerConfig) {
		c.WorkspaceManager, c.WorktreesDir = mgr, filepath.Join(dir, "worktrees")
	})...)
	snap, leave, err := mgr.Open(all[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	b.store = snap.Store
	return b
}

// choose changes how the work of the workspace lands.
func (b *bench) choose(s shipchoice.Shipping) {
	b.t.Helper()
	s.Release = shipchoice.ReleaseNone
	b.set(func(w *workspace.Workspace) { w.Shipping = s })
}

// atLanding has hooks run before the work of the workspace lands.
func (b *bench) atLanding(list ...hooks.Hook) {
	b.t.Helper()
	b.set(func(w *workspace.Workspace) { w.Hooks = hooks.Hooks{hooks.Landing: list} })
}

// checked is atLanding with one command.
func (b *bench) checked(command string) *bench {
	b.t.Helper()
	b.atLanding(hooks.Hook{Run: command})
	return b
}

func (b *bench) set(change func(*workspace.Workspace)) {
	b.t.Helper()
	mgr := b.cfg.WorkspaceManager
	all, err := mgr.ListWorkspaces()
	if err == nil {
		_, err = mgr.Update(all[0].ID, func(w *workspace.Workspace) error { change(w); return nil })
	}
	if err != nil {
		b.t.Fatal(err)
	}
}

var (
	here = shipchoice.Shipping{Land: shipchoice.LandHere}
	push = shipchoice.Shipping{Land: shipchoice.LandPush}
)

// hold keeps work from landing in a repository until release.
func (b *bench) hold(repo string) (release func()) {
	b.t.Helper()
	release, err := b.HoldRepository(b.t.Context(), repo)
	if err != nil {
		b.t.Fatal(err)
	}
	return release
}

// history returns the subjects of a branch, the oldest first.
func history(t *testing.T, repo, branch string) []string {
	t.Helper()
	return strings.Split(git(t, repo, "log", "--reverse", "--format=%s", branch), "\n")
}

func linear(t *testing.T, repo, branch string) {
	t.Helper()
	if n := git(t, repo, "rev-list", "--merges", "--count", branch); n != "0" {
		t.Errorf("%s has %s merges, want one line", branch, n)
	}
}

func wantDone(t *testing.T, got *store.Task) {
	t.Helper()
	if got.Status != store.TaskStatusDone || got.Landing != nil {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
}

// wantStop checks that accepted work waits for its person, who is told why.
func wantStop(t *testing.T, got *store.Task, problem store.LandingProblem, says string) {
	t.Helper()
	if got.Status != store.TaskStatusWaiting || got.Landing == nil || got.Landing.Stop == nil {
		t.Fatalf("status %s with landing %+v, want it to wait for its person", got.Status, got.Landing)
	}
	if stop := got.Landing.Stop; stop.Problem != problem || !strings.Contains(stop.Text+" "+stop.Detail, says) {
		t.Errorf("the reason is %+v, want %s and %q", stop, problem, says)
	}
}

// TestLine_WorkLandsInTheOrderOfItsAcceptance accepts ten tasks at once. Each has
// its place, and they land in this order and in one line.
func TestLine_WorkLandsInTheOrderOfItsAcceptance(t *testing.T) {
	t.Parallel()
	const n = 10
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	tasks, want := make([]*store.Task, n), []string{"start"}
	for i := range n { // the last created is accepted first
		task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
		commit(t, wt, fmt.Sprintf("%d.txt", n-1-i), "work")
		tasks[n-1-i] = task
	}
	release := b.hold(repo)
	for i, task := range tasks {
		b.accept(task)
		want = append(want, fmt.Sprintf("change %d.txt", i))
	}
	runner.WaitUntil(t, "all are in the line", func() bool {
		line := storetest.Line(t.Context(), b.store)
		return len(line) == n && line[n-1].Place == n && line[n-1].Step == ""
	})
	for i, in := range storetest.Line(t.Context(), b.store) {
		if in.Task != tasks[i].ID || in.Place != i+1 || in.Folder != repo || in.Target != "main" || in.Held {
			t.Errorf("place %d is %+v, want task %d", i+1, in, i)
		}
	}
	release()
	b.settle()
	for _, task := range tasks {
		wantDone(t, b.task(task))
	}
	if got := history(t, repo, "main"); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("main has %v, want %v", got, want)
	}
	linear(t, repo, "main")
	if left := storetest.Line(t.Context(), b.store); len(left) != 0 {
		t.Errorf("%v are still in the line", left)
	}
}

// TestLine_OtherRepositoriesDoNotWait lands work in one repository while another
// is held, and has a task on both wait for its turn in each.
func TestLine_OtherRepositoriesDoNotWait(t *testing.T) {
	t.Parallel()
	held, free := runner.NewRepo(t), runner.NewRepo(t)
	b := newBench(t, []string{held, free}, nil)
	both, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, both.WorktreePaths[held], "both.txt", "work")
	commit(t, both.WorktreePaths[free], "both.txt", "work")
	one, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	paths := map[string]string{free: one.WorktreePaths[free]}
	if err := b.store.UpdateTaskWorktrees(t.Context(), one.ID, paths, one.BranchName); err != nil {
		t.Fatal(err)
	}
	commit(t, paths[free], "one.txt", "work")

	release := b.hold(held)
	b.accept(one)
	runner.WaitUntil(t, "the task on the free repository is done", func() bool { return b.task(one).Status == store.TaskStatusDone })
	b.accept(both)
	runner.WaitUntil(t, "the other one waits for its turn", func() bool {
		l := b.task(both).Landing
		return l != nil && l.Step == "" && len(l.In) == 2
	})
	if exists(filepath.Join(free, "both.txt")) {
		t.Error("a part of the work landed before its turn")
	}
	release()
	b.settle()
	wantDone(t, b.task(both))
	if !exists(filepath.Join(held, "both.txt")) || !exists(filepath.Join(free, "both.txt")) {
		t.Error("the work is not in both repositories")
	}
}

// TestLine_AConflictHoldsUpNobody has the first task in the line conflict. Its
// agent works on it in a turn of its own while the next one lands, and then the
// work lands on top of that without another acceptance.
func TestLine_AConflictHoldsUpNobody(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(reply{
		Hold: true, Git: [][]string{{"rebase", "-X", "theirs", "main"}}, Stdout: says("resolved").Stdout,
	}))
	first, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	second, wt2 := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, wt2, "second.txt", "work")
	commit(t, repo, "README.md", "main side\n")
	b.accept(first)
	b.accept(second)
	runner.WaitUntil(t, "the second has landed", func() bool { return b.task(second).Status == store.TaskStatusDone })
	runner.WaitUntil(t, "the agent of the first works", func() bool { return len(b.taskLaunches()) == 1 })
	if got := b.task(first); got.Status != store.TaskStatusInProgress || got.Landing == nil || got.Landing.Returned != 1 {
		t.Errorf("the first is %s with landing %+v, want it with its agent", got.Status, got.Landing)
	}
	b.release()
	b.settle()
	wantDone(t, b.task(first))
	if got := readFile(filepath.Join(repo, "README.md")); got != "task side\n" {
		t.Errorf("README.md = %q, want the resolved text", got)
	}
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change README.md,change second.txt,change README.md" {
		t.Errorf("main has %s", got)
	}
	linear(t, repo, "main")
}

// TestLine_AConflictThatStaysGoesToThePerson has an agent that resolves nothing.
func TestLine_AConflictThatStaysGoesToThePerson(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: conflictPrompt, Replies: []reply{says("done"), says("done"), says("done"), says("done")}},
	})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	got := b.land(task)
	wantStop(t, got, store.ProblemConflict, "conflicts with main of")
	// The person sees which files, and not what the agent was told to do.
	if got.Landing.Stop.Detail != "README.md" {
		t.Errorf("the person is told %q, want the file", got.Landing.Stop.Detail)
	}
	if n := len(b.taskLaunches()); n != 3 {
		t.Errorf("the agent had %d turns, want 3", n)
	}
	if got := git(t, wt, "show", "HEAD:README.md"); got != "task side" || git(t, wt, "status", "--porcelain") != "" {
		t.Errorf("the worktree has %q, want the work as it was", got)
	}
}

// leavingMarkers is a turn of an agent that commits a conflict as git has written it.
func leavingMarkers() reply {
	rep := says("resolved")
	rep.Git = [][]string{alias("git rebase -q main; git add -A && GIT_EDITOR=true git rebase --continue")}
	return rep
}

// TestLine_MarkersOfAConflict lets no work land in which a conflict is as git has written it, whoever
// accepts it. Its agent goes on until they are gone.
func TestLine_MarkersOfAConflict(t *testing.T) {
	t.Parallel()
	const marked = "the markers of git"
	both := says("now both")
	both.Git = [][]string{alias("echo both > README.md"), {"commit", "-qam", "both"}}
	begin := func(t *testing.T, rules ...rule) (b *bench, task *store.Task, repo string) {
		t.Helper()
		repo = runner.NewRepo(t)
		b = newBench(t, []string{repo}, append([]rule{{Match: oversightPrompt, Replies: []reply{oversightReply}}}, rules...))
		task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
		commit(t, wt, "README.md", "task side\n")
		commit(t, repo, "README.md", "main side\n")
		return b, task, repo
	}

	t.Run("the agent takes them away", func(t *testing.T) {
		t.Parallel()
		b, task, repo := begin(t, rule{Match: conflictPrompt, Replies: []reply{leavingMarkers()}}, rule{Match: marked, Replies: []reply{both}})
		wantDone(t, b.land(task))
		if got := readFile(filepath.Join(repo, "README.md")); got != "both\n" {
			t.Errorf("README.md is %q, want what the agent made of both", got)
		}
		if told := b.launchedWith(marked); len(told) != 1 || !strings.Contains(told[0], "- README.md") {
			t.Errorf("the agent was told %q, want the file once", told)
		}
	})

	t.Run("they stay", func(t *testing.T) {
		t.Parallel()
		b, task, repo := begin(t, rule{Match: conflictPrompt, Replies: []reply{leavingMarkers()}},
			rule{Match: marked, Replies: []reply{says("done"), says("done"), says("done"), says("done"), says("done"), both}})
		before := testrepo.Tip(t, repo, "main")
		got := b.land(task)
		wantStop(t, got, store.ProblemConflict, "There are still conflict markers in `README.md`. The agent tried 3 times.")
		got = b.land(got) // the person presses the button without a look
		wantStop(t, got, store.ProblemConflict, "There are still conflict markers in `README.md`. The agent tried 3 times.")
		if testrepo.Tip(t, repo, "main") != before {
			t.Fatalf("main has %q", readFile(filepath.Join(repo, "README.md")))
		}
		wantDone(t, b.land(got))
		if got := readFile(filepath.Join(repo, "README.md")); got != "both\n" {
			t.Errorf("README.md is %q, want what the agent made of both", got)
		}
	})
}

// TestLine_TakingATaskOut checks that a task leaves the line at once and keeps its
// work, that the next one moves up, and that one which has landed stays done.
func TestLine_TakingATaskOut(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	first, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	second, wt2 := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "first.txt", "work")
	commit(t, wt2, "second.txt", "work")
	release := b.hold(repo)
	b.accept(first)
	b.accept(second)
	if err := b.TakeOut(t.Context(), first.ID); err != nil {
		t.Fatal(err)
	}
	if got := b.task(first); got.Status != store.TaskStatusWaiting || got.Landing != nil || !exists(filepath.Join(wt, "first.txt")) {
		t.Errorf("status %s with landing %+v, want it waiting with its work", got.Status, got.Landing)
	}
	runner.WaitUntil(t, "the second has moved up", func() bool {
		line := storetest.Line(t.Context(), b.store)
		return len(line) == 1 && line[0].Task == second.ID && line[0].Place == 1
	})
	release()
	b.settle()
	wantDone(t, b.task(second))
	if exists(filepath.Join(repo, "first.txt")) {
		t.Error("the task that was taken out has landed")
	}
	for _, task := range []*store.Task{first, second} {
		if err := b.TakeOut(t.Context(), task.ID); !errors.Is(err, store.ErrNotLanding) {
			t.Errorf("take out a task that is not in the line: %v", err)
		}
	}
}

// TestLine_HoldingARepository checks that whoever holds a repository waits for the
// landing that goes on there, and gets it before the next one.
func TestLine_HoldingARepository(t *testing.T) {
	t.Parallel()
	repo, dir := runner.NewRepo(t), t.TempDir()
	b := ships(t, here, nil, repo).checked(testrepo.Command(t, repo, waitFor(dir)))
	first, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	second, wt2 := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "first.txt", "work")
	commit(t, wt2, "second.txt", "work")
	b.accept(first)
	runner.WaitUntil(t, "the first is checked", func() bool { return exists(filepath.Join(dir, "reached")) })
	b.accept(second)

	stop, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := b.HoldRepository(stop, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("a repository was held while work lands there: %v", err)
	}
	held := make(chan func())
	go func() {
		release, err := b.HoldRepository(t.Context(), repo)
		if err != nil {
			t.Error(err)
		}
		held <- release
	}()
	writeFile(t, filepath.Join(dir, "go"), "")
	release := <-held
	if !exists(filepath.Join(repo, "first.txt")) || exists(filepath.Join(repo, "second.txt")) {
		t.Errorf("first there: %v, second there: %v, want the first only", exists(filepath.Join(repo, "first.txt")), exists(filepath.Join(repo, "second.txt")))
	}
	release()
	b.settle()
	wantDone(t, b.task(second))
}

// waitFor is a command line that says that it runs, and ends when it may.
func waitFor(dir string) string {
	return fmt.Sprintf("echo $$ > '%[1]s/reached'; while [ ! -e '%[1]s/go' ]; do sleep 0.02; done", filepath.ToSlash(dir))
}

// TestLine_ThePersonsFolder lands work on this computer while the person has
// changes that are not committed. They are as they were, byte by byte. When the
// work touches the same files, it waits for the person and lands when they accept
// it again.
func TestLine_ThePersonsFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file, clear string // that the person changed, and the command that clears it
	}{
		"another file": {file: "mine.txt"},
		"the same one": {file: "README.md", clear: "stash"},
		"a new one":    {file: "work.txt", clear: "stash -u"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, nil)
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			commit(t, wt, "README.md", "task side\n")
			commit(t, wt, "work.txt", "task side\n")
			writeFile(t, filepath.Join(repo, c.file), "my side \r\n\x00")
			writeFile(t, filepath.Join(repo, "staged.txt"), "staged")
			git(t, repo, "add", "staged.txt")
			got := b.land(task)
			if content := readFile(filepath.Join(repo, c.file)); content != "my side \r\n\x00" {
				t.Errorf("%s = %q, want the person's text", c.file, content)
			}
			if s := git(t, repo, "status", "--porcelain", "staged.txt"); s != "A  staged.txt" || git(t, repo, "stash", "list") != "" {
				t.Errorf("staged.txt is %q, want it staged and nothing in the stash", s)
			}
			if c.clear != "" {
				wantStop(t, got, store.ProblemInTheWay, c.file)
				if n := git(t, repo, "rev-list", "--count", "main"); n != "1" {
					t.Errorf("main has %s commits, want it where it was", n)
				}
				git(t, repo, strings.Fields(c.clear)...)
				got = b.land(got)
			}
			wantDone(t, got)
			if got := git(t, repo, "show", "main:README.md"); got != "task side" {
				t.Errorf("README.md on main = %q, want the task's", got)
			}
		})
	}
}

// TestLine_ThePersonsChangesAreCommitted has the changes committed that kept the work from
// main, and no others. What the person changes after that waits for them again.
func TestLine_ThePersonsChangesAreCommitted(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "docs/new.txt", "task side\n")
	commit(t, wt, "work.txt", "task side\n")
	writeFile(t, filepath.Join(repo, "work.txt"), "task side\n") // as both have it, nothing conflicts
	writeFile(t, filepath.Join(repo, "docs", "new.txt"), "task side\n")
	writeFile(t, filepath.Join(repo, "mine.txt"), "mine")
	git(t, repo, "config", "user.name", "Ada")

	got := b.land(task)
	wantStop(t, got, store.ProblemInTheWay, "`docs/new.txt`, `work.txt`. Commit or stash them, then select Retry merge.")
	files := got.Landing.Stop.Uncommitted
	if len(files) != 1 || !slices.Equal(files[0].Files, []string{"docs/new.txt", "work.txt"}) {
		t.Fatalf("the files are %+v", files)
	}
	got = b.acceptAs(got, store.Acceptance{By: store.TriggerUser, Commit: files})
	wantDone(t, got)
	if said := git(t, repo, "log", "-1", "--format=%an: %s", "--name-only", "main"); said != "Ada: Update new.txt, work.txt\n\ndocs/new.txt\nwork.txt" {
		t.Errorf("the last commit is %q", said)
	}
	if status := git(t, repo, "status", "--porcelain"); status != "?? mine.txt" {
		t.Errorf("git status is %q, want the other file as it was", status)
	}
}

// TestLine_WhatCannotBeCommittedIsNotOffered stops for a file that git ignores: it has to go
// out of the way, and must not get into a commit.
func TestLine_WhatCannotBeCommittedIsNotOffered(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, wt, "secret.env", "task side\n")
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "secret.env\n")
	writeFile(t, filepath.Join(repo, "secret.env"), "mine")
	writeFile(t, filepath.Join(repo, "README.md"), "mine")
	got := b.land(task)
	wantStop(t, got, store.ProblemInTheWay, "`README.md`, `secret.env`. Move them out of the folder, then select Retry merge.")
	if files := got.Landing.Stop.Uncommitted; files != nil {
		t.Errorf("the files %+v are offered", files)
	}
}

// TestLine_ACommitForThePersonThatGitRejects keeps the files on offer.
func TestLine_ACommitForThePersonThatGitRejects(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	writeFile(t, filepath.Join(repo, "README.md"), "mine")
	got := b.land(task)
	refuseCommits(t, repo)
	files := got.Landing.Stop.Uncommitted
	got = b.acceptAs(got, store.Acceptance{By: store.TriggerUser, Commit: files})
	wantStop(t, got, store.ProblemCommit, "Git rejected the commit of your changes")
	if again := got.Landing.Stop.Uncommitted; !reflect.DeepEqual(again, files) || readFile(filepath.Join(repo, "README.md")) != "mine" {
		t.Errorf("the files are %+v, want %+v", again, files)
	}
}

// TestLine_ThePersonIsOnAnotherBranch checks that the work lands on the branch that
// it began from, while the person stays where they are.
func TestLine_ThePersonIsOnAnotherBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	release := b.hold(repo)
	b.accept(task)
	git(t, repo, "switch", "-q", "-c", "other")
	commit(t, repo, "other.txt", "mine")
	writeFile(t, filepath.Join(repo, "draft.txt"), "not committed")
	release()
	b.settle()
	wantDone(t, b.task(task))
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change work.txt" {
		t.Errorf("main has %s", got)
	}
	if on := git(t, repo, "branch", "--show-current"); on != "other" || exists(filepath.Join(repo, "work.txt")) || readFile(filepath.Join(repo, "draft.txt")) != "not committed" {
		t.Errorf("the folder is on %s, has the work: %v", on, exists(filepath.Join(repo, "work.txt")))
	}
}

// TestLine_WhatAPersonDecides checks the problems of a landing that no agent can
// solve: the task waits with the reason and all of its work, and main stays.
func TestLine_WhatAPersonDecides(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		rules   []rule
		prepare func(t *testing.T, repo, wt string)
		problem store.LandingProblem
		says    string
	}{
		{"git cannot read the index", always(says("add work")), func(t *testing.T, _, wt string) { breakIndex(t, wt) }, store.ProblemOther, "index file"},
		{"no message", always(reply{Stderr: "no agent today", Exit: 1}), func(*testing.T, string, string) {}, store.ProblemMessage, "no agent today"},
		{"no commit", always(says("add work")), func(t *testing.T, _, wt string) { refuseCommits(t, wt) }, store.ProblemCommit, "no-such-program"},
		{"the branch is gone", always(says("add work")), func(t *testing.T, repo, _ string) {
			git(t, repo, "switch", "-q", "-c", "other")
			git(t, repo, "branch", "-D", "main")
		}, store.ProblemLost, "main"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, tc.rules)
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			writeFile(t, filepath.Join(wt, "work.txt"), "edit")
			tc.prepare(t, repo, wt)
			head := testrepo.Tip(t, repo, "HEAD")
			wantStop(t, b.land(task), tc.problem, tc.says)
			if readFile(filepath.Join(wt, "work.txt")) != "edit" || testrepo.Tip(t, repo, "HEAD") != head {
				t.Errorf("work.txt = %q, or the branch has moved", readFile(filepath.Join(wt, "work.txt")))
			}
		})
	}
}

// TestLine_AMessageOfThePerson lands work whose commit message no agent could
// write.
func TestLine_AMessageOfThePerson(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, always(reply{Stderr: "no agent today", Exit: 1}))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "work.txt"), "edit")
	wantStop(t, b.land(task), store.ProblemMessage, "")
	if err := b.store.Accept(t.Context(), task.ID, store.Acceptance{By: store.TriggerUser, Message: "work: in my words"}); err != nil {
		t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	wantDone(t, b.task(task))
	if got := history(t, repo, "main"); got[len(got)-1] != "work: in my words" || len(b.launches()) != 1 {
		t.Errorf("main has %v after %d launches", got, len(b.launches()))
	}
}

// TestLine_LostWork checks a task whose worktree and branch are both gone. When
// the branch has what is on record, it had landed before.
func TestLine_LostWork(t *testing.T) {
	t.Parallel()
	for _, landed := range []bool{true, false} {
		repo := runner.NewRepo(t)
		b := newBench(t, []string{repo}, nil)
		task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
		commit(t, wt, "work.txt", "edit")
		if landed {
			git(t, repo, "pull", "-q", "--ff-only", wt, "HEAD")
			if err := b.store.UpdateTaskCommitHashes(t.Context(), task.ID, map[string]string{repo: testrepo.Tip(t, repo, "HEAD")}); err != nil {
				t.Fatal(err)
			}
		}
		b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
		if got := b.land(task); landed {
			wantDone(t, got)
		} else {
			wantStop(t, got, store.ProblemLost, "gone")
		}
	}
}

// TestLine_TheCheck checks a hook of the workspace: it runs on the work on top
// of what came in, what it leaves behind is no part of the work, and nothing lands
// that does not pass. The agent is told what the command said.
func TestLine_TheCheck(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	check := testrepo.Command(t, repo, "echo x > made.txt; echo changed > README.md; test -e other.txt && test -e fixed.txt || { echo 'fixed.txt is missing'; exit 1; }")
	b := ships(t, here,
		taskRules(commits("fixed.txt", "yes")), repo).checked(check)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "edit")
	commit(t, repo, "other.txt", "meanwhile")
	wantDone(t, b.land(task))
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change other.txt,change work.txt,change fixed.txt" {
		t.Errorf("main has %s", got)
	}
	if git(t, repo, "status", "--porcelain") != "" || exists(filepath.Join(repo, "made.txt")) || readFile(filepath.Join(repo, "README.md")) != "start\n" {
		t.Error("what the command left behind has landed")
	}
	if told := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(told, "fixed.txt is missing") {
		t.Errorf("the agent was told %q, want what the command said", told)
	}
}

// TestLine_TheWayIsThatOfTheBeginning has a repository that gets a remote while its work lands. The
// work gets to where it was going: nobody has compared it with what is on that remote.
func TestLine_TheWayIsThatOfTheBeginning(t *testing.T) {
	t.Parallel()
	repo, origin := runner.NewRepo(t), t.TempDir()
	git(t, origin, "init", "-q", "--bare", "-b", "main")
	check := testrepo.Command(t, repo, "git -C '"+filepath.ToSlash(repo)+"' remote add origin '"+filepath.ToSlash(origin)+"'")
	b := ships(t, shipchoice.Shipping{Land: shipchoice.LandPush}, nil, repo).checked(check)
	wantDone(t, b.land(b.addWork("work.txt", "edit")))
	if git(t, repo, "remote") != "origin" || git(t, origin, "for-each-ref") != "" {
		t.Error("the work was pushed to a remote that came later")
	}
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change work.txt" {
		t.Errorf("main has %s", got)
	}
}

// TestLine_ACheckThatNeverPasses has an agent that does not find out why. The
// person sees what the command said, and not what the agent was told to do.
func TestLine_ACheckThatNeverPasses(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, taskRules(commits("a.txt", "yes"), commits("b.txt", "yes"), commits("c.txt", "yes")), repo).
		checked(testrepo.Command(t, repo, "echo 'fixed.txt is missing'; exit 1"))
	got := b.land(b.addWork("work.txt", "edit"))
	wantStop(t, got, store.ProblemCheck, "The agent tried 3 times.")
	if said := strings.TrimSpace(got.Landing.Stop.Detail); said != "fixed.txt is missing" {
		t.Errorf("the person is told %q, want what the command said", said)
	}
}

// TestLine_ACheckThatFailsForAnotherReason has an agent that finds that its work is not the reason, and
// changes nothing. Neither it nor the next press of the person has it look for the reason again.
func TestLine_ACheckThatFailsForAnotherReason(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, taskRules(says("The server does not answer."), commits("fixed.txt", "yes")), repo).
		checked(testrepo.Command(t, repo, "test -e fixed.txt || { echo 'connection refused'; exit 1; }"))
	task := b.addWork("work.txt", "edit")
	for range 2 {
		got := b.land(task)
		wantStop(t, got, store.ProblemCheck, "Nothing has changed since it failed before.")
		if said := strings.TrimSpace(got.Landing.Stop.Detail); said != "connection refused" {
			t.Errorf("the person is told %q, want what the command said", said)
		}
		if n := len(b.taskLaunches()); n != 1 {
			t.Fatalf("the agent had %d turns, want one", n)
		}
	}
	// What somebody changes afterwards is looked at anew.
	b.tell(task, "Put it right.")
	runner.WaitUntil(t, "the agent has ended", func() bool { return b.task(task).Status == store.TaskStatusWaiting })
	wantDone(t, b.land(task))
}

// TestLine_ACheckThatCannotRun is nothing that an agent could mend.
func TestLine_ACheckThatCannotRun(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, nil, repo).checked(testrepo.Command(t, repo, "no-such-program-here"))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "edit")
	wantStop(t, b.land(task), store.ProblemCheck, "could not run")
}

// TestLine_AFolderWithoutHistory checks a folder that is no repository, in which
// the person changed a file that the task has changed as well. The agent brings
// both together, and the person sees the result before it is written.
func TestLine_AFolderWithoutHistory(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "a.txt"), "start\n")
	b := newBench(t, []string{folder}, append([]rule{{Match: commitPrompt, Replies: []reply{says("work"), says("both")}}},
		taskRules(reply{Files: map[string]string{"a.txt": "mine and theirs\n"}, Stdout: says("both together").Stdout})...))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "a.txt"), "of the task\n")
	writeFile(t, filepath.Join(wt, "new.txt"), "new\n")
	writeFile(t, filepath.Join(folder, "a.txt"), "of the person\n")
	got := b.land(task)
	if got.Status != store.TaskStatusWaiting || got.Landing != nil || readFile(filepath.Join(folder, "a.txt")) != "of the person\n" || exists(filepath.Join(folder, "new.txt")) {
		t.Fatalf("status %s with landing %+v, a.txt = %q, want the folder as it was", got.Status, got.Landing, readFile(filepath.Join(folder, "a.txt")))
	}
	wantDone(t, b.land(got))
	if a, n := readFile(filepath.Join(folder, "a.txt")), readFile(filepath.Join(folder, "new.txt")); a != "mine and theirs\n" || n != "new\n" {
		t.Errorf("a.txt = %q, new.txt = %q, want the work of both", a, n)
	}
}

// key returns the key of the workspace.
func (b *bench) key() string {
	b.t.Helper()
	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		b.t.Fatal(err)
	}
	return all[0].DataKey
}
