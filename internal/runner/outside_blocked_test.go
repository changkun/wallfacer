// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// inAMerge leaves the person in the middle of a merge in their folder. The work of others in it
// touches README.md.
func inAMerge(t *testing.T, repo string) (abort func()) {
	t.Helper()
	git(t, repo, "switch", "-q", "-c", "side")
	commit(t, repo, "README.md", "side\n")
	git(t, repo, "switch", "-q", "main")
	commit(t, repo, "README.md", "main\n")
	if out, err := exec.Command("git", "-C", repo, "merge", "side").CombinedOutput(); err == nil {
		t.Fatalf("the merge has no conflict:\n%s", out)
	}
	return func() { git(t, repo, "merge", "--abort") }
}

// TestLine_ThePersonIsInAMerge does not move a branch under a merge of its person, and lands the
// work when they are done.
func TestLine_ThePersonIsInAMerge(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	abort := inAMerge(t, repo)
	was := testrepo.Tip(t, repo, "main")
	task := b.addWork("work.txt", "edit")

	got := b.land(task)
	wantStop(t, got, store.ProblemInTheWay, "because of an unfinished rebase, merge or bisect. Finish or abort it, then select Merge again.")
	if status := git(t, repo, "status", "--porcelain"); testrepo.Tip(t, repo, "main") != was || status != "UU README.md" {
		t.Errorf("main has moved, or the merge is gone: %q", status)
	}
	abort()
	wantDone(t, b.land(got))
}

// TestLine_GitCannotUpdateTheFolder shows what git says when it is neither the files of the
// person nor a merge that keeps the folder as it is.
func TestLine_GitCannotUpdateTheFolder(t *testing.T) {
	t.Parallel()
	repo := namedRepo(t, "shop")
	b := newBench(t, []string{repo}, nil)
	task := b.addWork("work.txt", "edit")
	lock := filepath.Join(repo, ".git", "index.lock")
	writeFile(t, lock, "") // as a git that has crashed leaves it

	got := b.land(task)
	wantStop(t, got, store.ProblemInTheWay, "Git cannot update main in shop.")
	if detail := got.Landing.Stop.Detail; !strings.Contains(detail, "index.lock") {
		t.Errorf("the detail is %q, want what git says", detail)
	}
	remove(t, lock)
	wantDone(t, b.land(got))
}

// TestPublish_TheFolderStaysBehind lands work on the remote although the person's folder cannot
// follow, and says why it does not.
func TestPublish_TheFolderStaysBehind(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		block func(t *testing.T, repo string)
		says  string
	}{
		"a merge": {func(t *testing.T, repo string) { inAMerge(t, repo) }, "main in shop was not updated because of an unfinished rebase, merge or bisect."},
		"a lock": {func(t *testing.T, repo string) { writeFile(t, filepath.Join(repo, ".git", "index.lock"), "") },
			"main in shop was not updated because of the state of the folder."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := namedRepo(t, "shop")
			origin := testrepo.Publish(t, repo)
			b := ships(t, push, nil, repo)
			task := b.addWork("work.txt", "edit")
			tc.block(t, repo)
			was := testrepo.Tip(t, repo, "main")

			wantDone(t, b.land(task))
			if there := history(t, origin, "main"); there[len(there)-1] != "change work.txt" {
				t.Errorf("the remote has %q, want the work", there)
			}
			if notes := b.events(task, store.EventTypeSystem); testrepo.Tip(t, repo, "main") != was || !strings.Contains(notes, tc.says) {
				t.Errorf("the branch has moved, or the timeline does not say %q:\n%s", tc.says, notes)
			}
		})
	}
}

// TestLook_ABranchThatWasBegunAnew shows a person all of the work where the branch shares nothing
// with it any more.
func TestLook_ABranchThatWasBegunAnew(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := looksAt(t, here, repo)
	task := b.addWork("db/a.sql", "create table a;")
	git(t, repo, "switch", "-q", "--orphan", "anew")
	commit(t, repo, "other.txt", "of another history")
	git(t, repo, "branch", "-M", "main")
	if files := b.toLookAt(task); len(files) != 1 || files[0].Path != "db/a.sql" {
		t.Errorf("to be looked at is %+v, want the work of the task", files)
	}
}

// TestLook_WhatHasLandedIsNotShownAgain leaves out the folder that has its part of the work
// already while another one is in the way.
func TestLook_WhatHasLandedIsNotShownAgain(t *testing.T) {
	t.Parallel()
	first, second := namedRepo(t, "a-first"), namedRepo(t, "b-second")
	b := ships(t, here, nil, first, second)
	b.set(func(w *workspace.Workspace) { w.LookAt = look.Paths{"db/"} })
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, task.WorktreePaths[first], "db/a.sql", "create table a;")
	commit(t, task.WorktreePaths[second], "db/b.sql", "create table b;")
	writeFile(t, filepath.Join(second, ".git", "index.lock"), "") // seen only when the branch is moved

	got := b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)})
	wantStop(t, got, store.ProblemInTheWay, "Git cannot update main in b-second.")
	if files := b.toLookAt(task); !exists(filepath.Join(first, "db", "a.sql")) || len(files) != 1 || files[0].Path != "db/b.sql" {
		t.Errorf("to be looked at is %+v, want what has not landed", files)
	}
	remove(t, filepath.Join(second, ".git", "index.lock"))
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)}))
	if files := b.toLookAt(task); len(files) != 0 {
		t.Errorf("after all has landed, to be looked at is %+v", files)
	}
}
