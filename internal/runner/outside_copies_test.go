// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// refsOf returns every ref of a repository, with the commit it is at.
func refsOf(t *testing.T, repo string) string {
	t.Helper()
	return git(t, repo, "for-each-ref", "--format=%(refname) %(objectname)")
}

// TestEdge_ATaskLeavesNoRefBehind checks what is in the repository of the person while a task
// works there, and when it is over: no branch at any time, and nothing at the end.
func TestEdge_ATaskLeavesNoRefBehind(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(b *bench, task *store.Task){
		"landed": func(b *bench, task *store.Task) { wantDone(b.t, b.land(task)) },
		"cancelled": func(b *bench, task *store.Task) {
			b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			git(t, repo, "tag", "v1")
			b := newBench(t, []string{repo}, nil)
			before := refsOf(t, repo)
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			commit(t, wt, "work.txt", "work")
			git(t, wt, "branch", "of-the-agent")
			git(t, wt, "tag", "of-the-agent")
			git(t, wt, "stash", "list")
			if got := git(t, repo, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/tags"); got != "refs/heads/main\nrefs/tags/v1" {
				t.Errorf("while the task works, the repository has %s", got)
			}
			end(b, task)
			b.settle()
			if name == "landed" {
				before = strings.Replace(before, "refs/heads/main "+strings.Fields(before)[1], "refs/heads/main "+testrepo.Tip(t, repo, "main"), 1)
			}
			if got := refsOf(t, repo); got != before {
				t.Errorf("the repository has\n%s\nwant\n%s", got, before)
			}
			if exists(filepath.Dir(wt)) {
				t.Errorf("%s is still there", filepath.Dir(wt))
			}
		})
	}
}

// TestEdge_ALockOfAKilledAgentStopsNothing checks work whose agent was stopped in the middle
// of a command of git, which leaves its locks.
func TestEdge_ALockOfAKilledAgentStopsNothing(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	own := git(t, wt, "rev-parse", "--absolute-git-dir")
	for _, name := range []string{"index.lock", "HEAD.lock", filepath.Join("refs", "heads", filepath.FromSlash(task.BranchName)+".lock")} {
		writeFile(t, filepath.Join(own, name), "")
	}
	wantDone(t, b.land(task))
	if got := readFile(filepath.Join(repo, "work.txt")); got != "work" {
		t.Errorf("work.txt = %q", got)
	}
}

// TestEdge_ThePersonRewritesTheirBranch checks a task whose beginning is no longer in the
// history of the person's branch, nor in their repository unless the task needs it.
func TestEdge_ThePersonRewritesTheirBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, "wrong.txt", "wrong")
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")
	commit(t, repo, "right.txt", "right")
	git(t, repo, "reflog", "expire", "--expire=now", "--all")
	git(t, repo, "gc", "-q", "--prune=now")

	git(t, wt, "fsck")
	wantDone(t, b.land(task))
	// What the person took out does not come back with the work.
	if got := history(t, repo, "main"); len(got) != 3 || got[1] != "change right.txt" || got[2] != "change work.txt" {
		t.Errorf("main has %q", got)
	}
	if exists(filepath.Join(repo, "wrong.txt")) {
		t.Error("the commit that the person has removed is there again")
	}
}

// asBefore has a task a worktree of the repository, as a Wallfacer up to 0.8 made it.
func (b *bench) asBefore(repo string, status store.TaskStatus) (*store.Task, string) {
	b.t.Helper()
	task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	wt, branch := filepath.Join(b.cfg.WorktreesDir, task.ID.String(), filepath.Base(repo)), "task/"+task.ID.String()[:8]
	git(b.t, repo, "worktree", "add", "-q", "-b", branch, wt)
	if err := b.store.UpdateTaskWorktrees(context.Background(), task.ID, map[string]string{repo: wt}, branch); err != nil {
		b.t.Fatal(err)
	}
	if err := b.store.ForceUpdateTaskStatus(context.Background(), task.ID, status); err != nil {
		b.t.Fatal(err)
	}
	return b.task(task), wt
}

// TestEdge_AStartTurnsWorktreesIntoCopies checks the tasks of an earlier version at the first
// start of this one: their work, committed or not, goes on, and the repository of the person
// has neither worktrees nor branches of them.
func TestEdge_AStartTurnsWorktreesIntoCopies(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(says("done")))
	waits, wt := b.asBefore(repo, store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	writeFile(t, filepath.Join(wt, "draft.txt"), "not committed")
	away, gone := b.asBefore(repo, store.TaskStatusWaiting)
	commit(t, gone, "away.txt", "away")
	remove(t, gone)
	git(t, repo, "branch", "task/0123abcd")             // of a task that is no more
	git(t, repo, "branch", "review-critic-0123abcd")    // of a review that was cut off
	git(t, repo, "branch", "task/mine")                 // of the person
	git(t, repo, "checkout", "-q", "-b", "task/4567ef") // of the person, too
	git(t, repo, "checkout", "-q", "-b", "task/4567ef01")
	commit(t, repo, "only-here.txt", "only here")
	git(t, repo, "checkout", "-q", "main")
	kept := []string{"task/4567ef", "task/4567ef01", "task/mine"}

	b.RecoverOrphanedTasks(t.Context(), b.store)
	if got := git(t, repo, "for-each-ref", "--format=%(refname:short)", "refs/heads"); got != "main\n"+strings.Join(kept, "\n") {
		t.Errorf("the branches are\n%s", got)
	}
	if got := git(t, repo, "worktree", "list"); strings.Contains(got, "\n") {
		t.Errorf("the worktrees are\n%s", got)
	}
	for _, task := range []*store.Task{waits, away} {
		wantDone(t, b.land(task))
	}
	for name, want := range map[string]string{"work.txt": "work", "draft.txt": "not committed", "away.txt": "away"} {
		if got := readFile(filepath.Join(repo, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// TestEdge_TwoFoldersOfOneRepository checks a workspace with two folders of the same
// repository. One copy has both, and what the task did there lands once.
func TestEdge_TwoFoldersOfOneRepository(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, "web/a.txt", "a")
	commit(t, repo, "api/b.txt", "b")
	web, api := filepath.Join(repo, "web"), filepath.Join(repo, "api")
	b := newBench(t, []string{web, api}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	if len(task.WorktreePaths) != 1 || wt == "" {
		t.Fatalf("the copies are %v, want one", task.WorktreePaths)
	}
	if got := computer.New().Work(task).CopyWith(api); got != wt {
		t.Errorf("the copy of the second folder is %q, want %q", got, wt)
	}
	if got := computer.New().Work(task).CopyWith(t.TempDir()); got != "" {
		t.Errorf("the copy of another folder is %q", got)
	}
	commit(t, wt, "web/a.txt", "web")
	commit(t, wt, "api/b.txt", "api")
	wantDone(t, b.land(task))
	if a, b := readFile(filepath.Join(web, "a.txt")), readFile(filepath.Join(api, "b.txt")); a != "web" || b != "api" {
		t.Errorf("the files are %q and %q", a, b)
	}
}

// TestEdge_ARepositoryInsideTheCopy checks work in which the agent has made a repository.
// Git would commit only that it is there, and its files would be lost with the copy. So the
// agent hears of it, and the work lands when it is in order.
func TestEdge_ARepositoryInsideTheCopy(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	removes := says("It was only a try.")
	removes.Git = [][]string{{"clean", "-ffdq", "tool"}}
	b := newBench(t, []string{repo}, taskRules(removes))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	writeFile(t, filepath.Join(wt, "tool", "main.go"), "package main")
	git(t, filepath.Join(wt, "tool"), "init", "-q")

	wantDone(t, b.land(task))
	launches := b.taskLaunches()
	if len(launches) != 1 {
		t.Fatalf("the agent worked %d times, want once", len(launches))
	}
	if told := strings.Join(launches[0].Args, " ") + launches[0].Input; !strings.Contains(told, "that you have made: tool/") {
		t.Errorf("the agent is told %q", told)
	}
	if got := readFile(filepath.Join(repo, "work.txt")); got != "work" || exists(filepath.Join(repo, "tool")) {
		t.Errorf("work.txt = %q, and the repository inside landed: %v", got, exists(filepath.Join(repo, "tool")))
	}
}

// TestEdge_AStartDeletesWhatWasRemoved checks the files of a copy that a server had put aside
// when it stopped.
func TestEdge_AStartDeletesWhatWasRemoved(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	_, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	aside, released := filepath.Join(b.cfg.WorktreesDir, ".removed-1"), filepath.Join(b.cfg.WorktreesDir, "after-1")
	for _, dir := range []string{aside, released} {
		writeFile(t, filepath.Join(dir, "app", "file.txt"), "old")
	}
	defer start(t, b.StartWorktreeGC)()
	runner.WaitUntil(t, "what was removed is deleted", func() bool { return !exists(aside) && !exists(released) })
	if (workcopy.Copy{Folder: b.cfg.Workspaces[0], Dir: wt}).State() != workcopy.Here {
		t.Error("the copy of a task that waits is gone")
	}
}

// TestEdge_ACommitHasTheNameOfThePerson checks that what an agent sets in its copy is not in
// the history of the person.
func TestEdge_ACommitHasTheNameOfThePerson(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	git(t, repo, "config", "user.name", "Ada")
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("sum: add")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	git(t, wt, "config", "user.name", "Agent")
	writeFile(t, filepath.Join(wt, "work.txt"), "work")
	wantDone(t, b.land(task))
	if got := git(t, repo, "log", "-1", "--format=%an, %cn", "main"); got != "Ada, Ada" {
		t.Errorf("the commit is of %s", got)
	}
	if got := git(t, repo, "config", "user.name"); got != "Ada" {
		t.Errorf("the name in the repository is %s", got)
	}
}

// TestEdge_TheCopyOfAFolder finds the copy that has the files of a folder: its own, or that of
// another folder of the same repository, which has all of it.
func TestEdge_TheCopyOfAFolder(t *testing.T) {
	t.Parallel()
	repo, other := runner.NewRepo(t), runner.NewRepo(t)
	inside := filepath.Join(repo, "docs")
	writeFile(t, filepath.Join(inside, "a.md"), "a")
	copies := map[string]string{repo: "copy of all"}
	for folder, want := range map[string]string{repo: "copy of all", inside: "copy of all", other: "", t.TempDir(): ""} {
		if got := computer.New().Work(&store.Task{WorktreePaths: copies}).CopyWith(folder); got != want {
			t.Errorf("the copy of %s is %q, want %q", folder, got, want)
		}
	}
}

// TestEdge_MoreWorkAfterTheFirstWasTakenOut has a person take the merged work of a task out of
// their branch, go on with another one, and then ask the task for more. It begins at the branch
// that it was for as that is now, and does not bring back what was taken out.
func TestEdge_MoreWorkAfterTheFirstWasTakenOut(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, among(rule{Match: "", Replies: []reply{edits("done", "first.txt", "first"), edits("done", "second.txt", "second")}}))
	task := b.land(b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})))
	wantDone(t, task)
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")
	commit(t, repo, "mine.txt", "mine")
	git(t, repo, "switch", "-q", "-c", "other")
	commit(t, repo, "other.txt", "other")
	wantDone(t, b.land(b.tell(task, "and the second")))
	if files := git(t, repo, "ls-tree", "--name-only", "main"); files != "README.md\nmine.txt\nsecond.txt" {
		t.Errorf("main has %q", files)
	}
}
