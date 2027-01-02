// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// twoComputers are those of two people who work on the same two repositories. The remote is
// that of the first one.
func twoComputers(t *testing.T) (hers, his *bench, app, docs string) {
	t.Helper()
	app, docs = runner.NewRepo(t), runner.NewRepo(t)
	return newBench(t, []string{app, docs}, nil), newBench(t, []string{clone(t, testrepo.Publish(t, app)), clone(t, testrepo.Publish(t, docs))}, nil), app, docs
}

// takesUp makes a task that goes on with what was handed over.
func (b *bench) takesUp(handed map[string]teamboard.Work) (*store.Task, []string) {
	b.t.Helper()
	id := uuid.New()
	work, lost, err := b.TakeUp(b.t.Context(), id, b.cfg.Workspaces, handed)
	if err != nil {
		b.t.Fatal(err)
	}
	task, err := b.store.CreateTaskWithOptions(b.t.Context(), store.TaskCreateOptions{ID: id, Prompt: "go on", Work: work})
	if err != nil {
		b.t.Fatal(err)
	}
	return task, lost
}

func (b *bench) handsOver(task *store.Task) map[string]teamboard.Work {
	b.t.Helper()
	handed, err := b.HandOver(b.t.Context(), task)
	if err != nil {
		b.t.Fatal(err)
	}
	return handed
}

// TestHandOver has one person begin a task and another one finish it. What was not in a
// commit gets there too, the target is the same, and nothing is left on the remote.
func TestHandOver(t *testing.T) {
	t.Parallel()
	hers, his, app, docs := twoComputers(t)
	task, worktree := hers.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, worktree, "first.txt", "first")
	writeFile(t, filepath.Join(worktree, "second.txt"), "second")
	// A check that nothing passes before the work is finished.
	hook := filepath.Join(app, ".git", "hooks", "pre-commit")
	writeFile(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}

	handed := hers.handsOver(task)
	if _, too := handed[docs]; too || handed[app].Target != "main" || handed[app].Pull != nil {
		t.Fatalf("handed over is %+v", handed)
	}
	there := his.cfg.Workspaces[0]
	got, lost := his.takesUp(map[string]teamboard.Work{there: handed[app]})
	if len(lost) > 0 || got.Targets[there] != "main" || got.Targets[his.cfg.Workspaces[1]] != "main" {
		t.Errorf("lost is %v, and the targets are %v", lost, got.Targets)
	}
	for name, content := range map[string]string{"first.txt": "first", "second.txt": "second"} {
		if has := readFile(filepath.Join(got.WorktreePaths[there], name)); has != content {
			t.Errorf("%s has %q", name, has)
		}
	}
	if log := git(t, got.WorktreePaths[there], "log", "-1", "--format=%s"); !strings.HasPrefix(log, "Work so far: ") {
		t.Errorf("the last commit is %q", log)
	}
	origin := git(t, app, "remote", "get-url", "origin")
	if branches := git(t, origin, "branch", "--format=%(refname:short)"); branches != handed[app].Branch+"\nmain" && branches != "main\n"+handed[app].Branch {
		t.Errorf("the remote has %q", branches)
	}
	ofPull := handed[app]
	ofPull.Pull = &teamboard.Pull{ID: "PR_1"}
	his.DropBranch(t.Context(), there, ofPull) // somebody still needs it
	if branches := git(t, origin, "branch", "--list", handed[app].Branch); branches == "" {
		t.Error("the branch of a pull request is dropped")
	}
	his.DropBranch(t.Context(), there, handed[app])
	if branches := git(t, origin, "branch", "--format=%(refname:short)"); branches != "main" {
		t.Errorf("the remote still has %q", branches)
	}

	// Without the branch, whoever has not got the work yet begins anew and knows of it.
	git(t, origin, "gc", "-q", "--prune=now")
	third := newBench(t, []string{clone(t, origin)}, nil)
	got, lost = third.takesUp(map[string]teamboard.Work{third.cfg.Workspaces[0]: handed[app]})
	if !slices.Equal(lost, third.cfg.Workspaces) || got.Targets[lost[0]] != "main" || readFile(filepath.Join(got.WorktreePaths[lost[0]], "first.txt")) != "<no file>" {
		t.Errorf("lost is %v, and the task is %+v", lost, got)
	}
}

// TestHandOver_InAPullRequest goes on in the pull request that the work is in.
func TestHandOver_InAPullRequest(t *testing.T) {
	t.Parallel()
	app := runner.NewRepo(t)
	b, h := onHost(t, pull, among(), app)
	task := b.addWork("work.txt", "work")
	task = b.land(task)
	ref := task.Pulls[app]
	if !ref.IsOpen() {
		t.Fatalf("the pull request is %+v", ref)
	}
	commit(t, task.WorktreePaths[app], "more.txt", "more")

	handed := b.handsOver(task)[app]
	if handed.Pull == nil || handed.Pull.Number != ref.Number || handed.Branch != task.BranchName || handed.Pull.Head != handed.Commit {
		t.Fatalf("handed over is %+v", handed)
	}
	his := newBench(t, []string{clone(t, h.origins[app])}, nil)
	there := his.cfg.Workspaces[0]
	got, _ := his.takesUp(map[string]teamboard.Work{there: handed})
	want := store.PullRef{ID: ref.ID, Number: ref.Number, URL: ref.URL, Branch: task.BranchName, Head: handed.Commit, Wanted: true}
	if got.Pulls[there] != want {
		t.Errorf("the pull request is %+v", got.Pulls[there])
	}
	his.DropBranch(t.Context(), there, handed)
	if tip := git(t, h.origins[app], "rev-parse", task.BranchName); tip != handed.Commit {
		t.Errorf("the branch of the pull request is at %s", tip)
	}
	// Somebody has pushed to it meanwhile.
	dir := clone(t, h.origins[app])
	git(t, dir, "switch", "-q", task.BranchName)
	commit(t, dir, "theirs.txt", "theirs")
	git(t, dir, "push", "-q")
	commit(t, task.WorktreePaths[app], "again.txt", "again")
	if handed, err := b.HandOver(t.Context(), task); err == nil {
		t.Errorf("it is handed over as %+v", handed)
	}
}

// TestHandOver_Nothing has a task without work, one whose work is gone, and one in the
// middle of a command.
func TestHandOver_Nothing(t *testing.T) {
	t.Parallel()
	hers, _, app, _ := twoComputers(t)
	if handed := hers.handsOver(hers.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})); len(handed) != 0 {
		t.Errorf("handed over is %+v", handed)
	}
	task, worktree := hers.addWorktreeTask(store.TaskStatusWaiting)
	if handed := hers.handsOver(task); len(handed) != 0 {
		t.Errorf("handed over is %+v", handed)
	}
	commit(t, worktree, "first.txt", "first")
	git(t, worktree, "push", "-q", "origin", "HEAD:main") // by hand, and main here is behind
	if handed := hers.handsOver(task); len(handed) != 0 {
		t.Errorf("handed over is %+v, which the remote has", handed)
	}
	commit(t, worktree, "first.txt", "second")
	commit(t, app, "first.txt", "another")
	if exec.Command("git", "-C", worktree, "rebase", testrepo.Tip(t, app, "main")).Run() == nil {
		t.Fatal("there is no conflict")
	}
	_, err := hers.HandOver(t.Context(), task)
	if half, ok := errors.AsType[*place.Unfinished](err); !ok || half.Command != "rebase" || half.Folder != app || !strings.Contains(err.Error(), "rebase") {
		t.Errorf("err = %v", err)
	}
	gone, worktree := hers.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, worktree, "first.txt", "first")
	hers.CleanupWorktrees(gone.ID, gone.WorktreePaths, gone.BranchName)
	if handed := hers.handsOver(gone); len(handed) != 0 {
		t.Errorf("handed over is %+v", handed)
	}
}

// TestTakeUp_AnotherTarget has work for a branch that the new computer does not know.
func TestTakeUp_AnotherTarget(t *testing.T) {
	t.Parallel()
	hers, his, app, _ := twoComputers(t)
	task, worktree := hers.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, worktree, "first.txt", "first")
	handed, there := hers.handsOver(task)[app], his.cfg.Workspaces[0]
	handed.Target = "develop"
	if got, _ := his.takesUp(map[string]teamboard.Work{there: handed}); got.Targets[there] != "main" {
		t.Errorf("the target is %s", got.Targets[there])
	}
	git(t, there, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	handed.Commit = strings.Repeat("a", 40)
	id := uuid.New()
	if work, _, err := his.TakeUp(t.Context(), id, his.cfg.Workspaces, map[string]teamboard.Work{there: handed}); err == nil {
		t.Errorf("without a remote, there is %+v", work)
	}
	if left := git(t, there, "branch", "--list", "task/"+id.String()[:8]); left != "" {
		t.Errorf("%s is left", left)
	}
	his.DropBranch(t.Context(), there, handed) // which only says so

	// The first folder is ready when the second one fails.
	folders := slices.Sorted(slices.Values(his.cfg.Workspaces))
	git(t, folders[0], "remote", "set-url", "origin", git(t, app, "remote", "get-url", "origin"))
	git(t, folders[1], "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	if work, _, err := his.TakeUp(t.Context(), id, folders, map[string]teamboard.Work{folders[1]: handed}); err == nil {
		t.Errorf("without a remote, there is %+v", work)
	}
	if left := git(t, folders[0], "worktree", "list"); strings.Contains(left, id.String()) {
		t.Errorf("a worktree is left:\n%s", left)
	}
}

// TestHandOver_WithAFolderWithoutGit has a workspace with a folder that no remote has a place
// for. The rest is handed over, and the other computer begins with that folder as it is there.
func TestHandOver_WithAFolderWithoutGit(t *testing.T) {
	t.Parallel()
	app, hersPlain, hisPlain := runner.NewRepo(t), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(hersPlain, "notes.txt"), "hers")
	writeFile(t, filepath.Join(hisPlain, "notes.txt"), "his")
	there := clone(t, testrepo.Publish(t, app))
	hers, his := newBench(t, []string{app, hersPlain}, nil), newBench(t, []string{there, hisPlain}, nil)
	task, worktree := hers.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, worktree, "first.txt", "first")
	writeFile(t, filepath.Join(task.WorktreePaths[hersPlain], "notes.txt"), "changed")
	handed := hers.handsOver(task)
	if len(handed) != 1 || handed[app].Commit == "" {
		t.Fatalf("handed over is %+v, want only what is in the repository", handed)
	}
	got, lost := his.takesUp(map[string]teamboard.Work{there: handed[app]})
	if len(lost) != 0 || readFile(filepath.Join(got.WorktreePaths[there], "first.txt")) != "first" || readFile(filepath.Join(got.WorktreePaths[hisPlain], "notes.txt")) != "his" {
		t.Errorf("the other computer goes on in %+v, without %v", got.WorktreePaths, lost)
	}
}

// TestHandOver_TheTargetIsGone hands work over although nothing says any more that others have
// it: the branch that it was for is gone here and on the remote.
func TestHandOver_TheTargetIsGone(t *testing.T) {
	t.Parallel()
	hers, _, app, _ := twoComputers(t)
	git(t, app, "switch", "-q", "-c", "feature")
	task, worktree := hers.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, worktree, "first.txt", "first")
	git(t, app, "switch", "-q", "main")
	git(t, app, "branch", "-q", "-D", "feature")
	if work := hers.handsOver(task)[app]; work.Commit != testrepo.Tip(t, worktree, "HEAD") || work.Target != "feature" {
		t.Errorf("handed over is %+v", work)
	}
}
