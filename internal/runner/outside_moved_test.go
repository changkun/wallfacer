// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// earlierBench is a server that works in the folder where version 0.8 had everything.
type earlierBench struct {
	*bench
	home string
}

func newEarlierBench(t *testing.T, workspaces ...string) earlierBench {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".wallfacer")
	ws, err := workspacetest.Manager(t, dir).Create("", workspaces, nil)
	if err == nil {
		_, err = workspacetest.Manager(t, dir).Update(ws.ID, func(w *workspace.Workspace) error {
			w.Shipping = shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone}
			return nil
		})
	}
	if err != nil {
		t.Fatal(err)
	}
	return earlierBench{serverIn(t, dir, nil), home}
}

// moves ends the server, moves its folder and starts one there. The tasks know their copies by the
// paths from before.
func (b earlierBench) moves(rules ...rule) *bench {
	b.t.Helper()
	b.settle()
	b.Shutdown()
	b.store.Close()
	to := homefolder.Settle(b.home, homefolder.Move{IsServed: func(string) bool { return false }, Before: func(string) {}})
	if filepath.Base(to) != ".latere" {
		b.t.Skip("this system makes no links here, so the folder stays")
	}
	next := serverIn(b.t, to, among(rules...))
	next.RecoverOrphanedTasks(b.t.Context(), next.store)
	next.settle()
	return next
}

// replies is the rule for the agent of a task.
func replies(all ...reply) rule { return rule{Match: "", Replies: all} }

// TestMoved_ATaskGoesOn has a task that waits, or whose agent was at work, be continued, checked and
// merged after the folder has moved, with work that is in no commit.
func TestMoved_ATaskGoesOn(t *testing.T) {
	t.Parallel()
	for _, status := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusInProgress} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			repo, folder := runner.NewRepo(t), t.TempDir()
			b := newEarlierBench(t, repo, folder)
			task, wt := b.addWorktreeTask(status)
			commit(t, wt, "work.txt", "work")
			writeFile(t, filepath.Join(wt, "draft.txt"), "draft")
			writeFile(t, filepath.Join(task.WorktreePaths[folder], "page.txt"), "page")

			work := says("done")
			work.Files = map[string]string{"after.txt": "after"}
			next := b.moves(replies(work))
			next.checked("git rev-parse --verify HEAD") // in the copy of each folder
			next.RepairWorktrees()
			next.CollectWorktrees()
			got := next.tell(task, "go on")
			if got.Status != store.TaskStatusWaiting || text(got.Result) != "done" {
				t.Fatalf("status %s with %q, want the task to wait again", got.Status, text(got.Result))
			}
			if said := next.events(task, store.EventTypeSystem); strings.Contains(said, "damaged") {
				t.Errorf("the task was told of a fault: %s", said)
			}
			if is, want := next.taskLaunches()[0].Dir, got.WorktreePaths[repo]; !sameFolder(t, is, want) {
				t.Errorf("the agent worked in %s, want %s", is, want)
			}
			wantDone(t, next.land(task))
			for path, want := range map[string]string{
				filepath.Join(repo, "work.txt"): "work", filepath.Join(repo, "draft.txt"): "draft", filepath.Join(repo, "after.txt"): "after",
				filepath.Join(folder, "page.txt"): "page",
			} {
				if is, err := os.ReadFile(path); err != nil || string(is) != want {
					t.Errorf("%s has %q, %v", path, is, err)
				}
			}
			if left := dirNames(t, next.cfg.WorktreesDir); len(left) != 0 {
				t.Errorf("after the merge is left %v", left)
			}
		})
	}
}

// TestMoved_AcceptedWorkLands has the folder move after a task was accepted and before its work is
// on the branch.
func TestMoved_AcceptedWorkLands(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newEarlierBench(t, repo)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	if err := b.store.Accept(t.Context(), task.ID, store.Acceptance{By: store.TriggerUser}); err != nil {
		t.Fatal(err)
	}
	next := b.moves()
	go next.KeepLine(t.Context())
	runner.WaitUntil(t, "the work has landed", func() bool { return next.task(task).Status != store.TaskStatusCommitting })
	wantDone(t, next.task(task))
	if !exists(filepath.Join(repo, "work.txt")) {
		t.Errorf("the repository has %v", dirNames(t, repo))
	}
}

// TestMoved_AWorktreeOfAnEarlierVersionIsTakenOver has the first start of this version move the
// folder in which version 0.8 has made a worktree, whose path the repository of the person knows.
func TestMoved_AWorktreeOfAnEarlierVersionIsTakenOver(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newEarlierBench(t, repo)
	task, wt := b.asBefore(repo, store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	writeFile(t, filepath.Join(wt, "staged.txt"), "staged")
	git(t, wt, "add", "staged.txt")
	writeFile(t, filepath.Join(wt, "draft.txt"), "draft")

	next := b.moves(replies(says("done")))
	if status := git(t, wt, "status", "--porcelain"); status != "A  staged.txt\n?? draft.txt" {
		t.Errorf("the changes are\n%s", status)
	}
	if list := git(t, repo, "worktree", "list"); strings.Contains(list, "\n") {
		t.Errorf("the worktrees are\n%s", list)
	}
	next.tell(task, "go on")
	wantDone(t, next.land(task))
	if !exists(filepath.Join(repo, "work.txt")) || !exists(filepath.Join(repo, "draft.txt")) {
		t.Errorf("the repository has %v", dirNames(t, repo))
	}
}

// TestMoved_AnEarlierVersionsWorktreeOfNoTask has worktrees of the repository itself whose task was
// deleted before the folder moved, or is in no workspace that is open.
func TestMoved_AnEarlierVersionsWorktreeOfNoTask(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newEarlierBench(t, repo)
	deleted, gone := b.asBefore(repo, store.TaskStatusWaiting)
	commit(t, gone, "gone.txt", "gone")
	unknown := uuid.NewString()
	git(t, repo, "worktree", "add", "-q", "-b", "task/"+unknown[:8], filepath.Join(b.cfg.WorktreesDir, unknown, filepath.Base(repo)))
	writeFile(t, filepath.Join(b.cfg.WorktreesDir, unknown, filepath.Base(repo), "draft.txt"), "draft")
	if err := b.store.DeleteTask(t.Context(), deleted.ID, "not needed"); err != nil {
		t.Fatal(err)
	}
	next := b.moves()
	next.CollectWorktrees()
	if left := dirNames(t, next.cfg.WorktreesDir); !slices.Equal(left, []string{unknown}) {
		t.Errorf("there are the working copies %v, want the one of the task that is not known, %s", left, unknown)
	}
	kept := filepath.Join(next.cfg.WorktreesDir, unknown, filepath.Base(repo))
	if status := git(t, kept, "status", "--porcelain"); status != "?? draft.txt" {
		t.Errorf("the worktree of the task that is not known has %q", status)
	}
	if branches := git(t, repo, "branch", "--list", deleted.BranchName); branches != "" {
		t.Errorf("the branch of the deleted task is left: %s", branches)
	}
}

// TestMoved_WhatIsOverIsCollected has tasks that are over before the folder moves. What is saved
// or given up goes, and the rest stays.
func TestMoved_WhatIsOverIsCollected(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newEarlierBench(t, repo)
	over := func(status store.TaskStatus) *store.Task {
		task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
		writeFile(t, filepath.Join(wt, "work.txt"), "work")
		if err := b.store.ForceUpdateTaskStatus(t.Context(), task.ID, status); err != nil {
			t.Fatal(err)
		}
		return task
	}
	unsaved, givenUp, deleted := over(store.TaskStatusDone), over(store.TaskStatusCancelled), over(store.TaskStatusWaiting)
	next := b.moves()
	if err := next.store.DeleteTask(t.Context(), deleted.ID, "not needed"); err != nil {
		t.Fatal(err)
	}
	next.CollectWorktrees()
	for _, task := range []*store.Task{givenUp, deleted} {
		if exists(filepath.Join(next.cfg.WorktreesDir, task.ID.String())) {
			t.Errorf("the working copy of a task that is %s is still there", task.Status)
		}
	}
	if !exists(filepath.Join(unsaved.WorktreePaths[repo], "work.txt")) {
		t.Error("work that is nowhere else was deleted")
	}

	// The earlier path leads nowhere, as when another Wallfacer has made a folder there.
	remove(t, filepath.Join(b.home, ".wallfacer"))
	next.CollectWorktrees()
	if !exists(filepath.Join(next.cfg.WorktreesDir, unsaved.ID.String(), filepath.Base(repo), "work.txt")) {
		t.Error("work that is nowhere else was deleted, because its path is not known")
	}
}

// TestMoved_WorkStaysWhenItsPathIsGone has somebody delete the link while an agent works.
func TestMoved_WorkStaysWhenItsPathIsGone(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newEarlierBench(t, repo)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "work.txt"), "work")
	next := b.moves(replies(held(says("done"))))
	next.say(task, "go on")
	runner.WaitUntil(t, "the agent works", func() bool { return len(next.taskLaunches()) == 1 })
	remove(t, filepath.Join(b.home, ".wallfacer"))
	next.release()
	next.settle()
	if !exists(filepath.Join(next.cfg.WorktreesDir, task.ID.String(), filepath.Base(repo), "work.txt")) {
		t.Error("the work was deleted, because its path is not known")
	}
}

// TestMoved_PicturesStayOutOfTheWork has an agent commit everything in a copy that is known by
// the path from before.
func TestMoved_PicturesStayOutOfTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	work := says("dark")
	work.Mute, work.Git = true, [][]string{{"add", "-A"}, {"commit", "-qm", "theme"}}
	work.Files = map[string]string{"theme.css": "dark", ".wallfacer-evidence/dark.gif": aPicture}
	b := newEarlierBench(t, repo)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	b.moves(replies(work)).tell(task, "go on")
	if got := git(t, wt, "show", "--name-only", "--format=", "HEAD"); got != "theme.css" {
		t.Errorf("the commit has %q, want the work alone", got)
	}
}

// TestMoved_APreviewEndsWithItsCopy starts the app of a task by the path that the task knows.
func TestMoved_APreviewEndsWithItsCopy(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newEarlierBench(t, repo)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	next := b.moves()
	app := preview.Program{Name: "web", Folder: repo, Start: previewtest.App("silent")}.In(wt)
	if err := next.Previews().Start(preview.Key{Workspace: "w", Of: task.ID.String()}, preview.App{Programs: []preview.Place{app}}); err != nil {
		t.Fatal(err)
	}
	if err := next.PutFilesAway(t.Context(), task.ID); err == nil {
		t.Error("the files were put away while their app runs")
	}
	next.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	if left := next.Previews().Of("w"); len(left) != 0 {
		t.Errorf("left: %+v", left)
	}
}

func sameFolder(t *testing.T, a, b string) bool {
	t.Helper()
	inA, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	inB, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(inA, inB)
}
