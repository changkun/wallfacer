// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// newManagedBench builds a runner that works for the workspaces of the manager.
// The bench's store is that of a workspace with the folder first, which is open
// until leave is called.
func newManagedBench(t *testing.T, first string, rules []rule) (b *bench, mgr *workspace.Manager, leave func()) {
	t.Helper()
	mgr = workspacetest.Manager(t, t.TempDir())
	b = newBench(t, []string{first}, rules, func(c *runner.RunnerConfig) { c.WorkspaceManager = mgr })
	b.store, leave = openFolder(t, mgr, first)
	return b, mgr, leave
}

// openFolder opens a new workspace with one folder.
func openFolder(t *testing.T, mgr *workspace.Manager, folder string) (s *store.Store, leave func()) {
	t.Helper()
	ws, err := mgr.Create("", []string{folder}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snap, release, err := mgr.Open(ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return snap.Store, release
}

// TestEdge_ATaskStaysInItsWorkspace checks a task whose workspace nobody looks
// at any more: its turns run in its own worktree, and its status, its result and
// what is generated after the run reach its own store, which closes afterwards.
func TestEdge_ATaskStaysInItsWorkspace(t *testing.T) {
	t.Parallel()
	mine, other := runner.NewRepo(t), runner.NewRepo(t)
	first := ends("half", "max_tokens", false)
	first.Hold = true
	b, mgr, leave := newManagedBench(t, mine, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: titlePrompt, Replies: []reply{says("Named later")}},
		{Match: "", Replies: []reply{first, says("whole")}},
	})
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent runs", func() bool { return len(b.launches()) == 1 })
	openFolder(t, mgr, other)
	b.GenerateTitleBackground(task.ID, "go")
	leave()
	b.release()
	b.settle()

	got := b.task(task)
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "whole" || got.Title != "Named later" {
		t.Errorf("status %s, result %q, title %q, want the finished task", got.Status, text(got.Result), got.Title)
	}
	if o, err := b.store.GetOversight(task.ID); err != nil || len(o.Phases) != 1 {
		t.Errorf("oversight = %+v, %v, want the summary", o, err)
	}
	if !b.store.IsClosed() {
		t.Error("the workspace is still open after the last work for it")
	}
	for _, l := range b.taskLaunches() {
		if !strings.Contains(l.Input, titlePrompt) && realPath(t, l.Dir) != realPath(t, got.WorktreePaths[mine]) {
			t.Errorf("a turn ran in %s, want %s", l.Dir, got.WorktreePaths[mine])
		}
	}
}

// TestEdge_WorkLandsWhereNobodyLooks checks accepted work of a workspace that was
// closed meanwhile. The workspace stays open for it, and closes afterwards.
func TestEdge_WorkLandsWhereNobodyLooks(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, _, leave := newManagedBench(t, repo, nil)
	task := b.addWork("work.txt", "edit")
	release := b.hold(repo)
	b.accept(task)
	leave()
	if b.store.IsClosed() {
		t.Fatal("the workspace closed under the work that lands")
	}
	release()
	b.settle()
	wantDone(t, b.task(task))
	if !b.store.IsClosed() {
		t.Error("the workspace is still open after the last work for it")
	}
}

// TestEdge_ATaskStartsInItsWorkspace checks a task that starts while another
// workspace is open as well: it gets the folders of its own.
func TestEdge_ATaskStartsInItsWorkspace(t *testing.T) {
	t.Parallel()
	mine, other := runner.NewRepo(t), runner.NewRepo(t)
	b, mgr, _ := newManagedBench(t, mine, taskRules(says("done")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	openFolder(t, mgr, other)
	if got := b.run(task); got.Status != store.TaskStatusWaiting || got.WorktreePaths[mine] == "" || len(got.WorktreePaths) != 1 {
		t.Errorf("status %s with worktrees %v, want one of %s", got.Status, got.WorktreePaths, mine)
	}
}

// TestEdge_ConflictInAnotherRepository checks that the agent which is told about a
// conflict knows which worktree has it, whichever repository of the task that is.
func TestEdge_ConflictInAnotherRepository(t *testing.T) {
	t.Parallel()
	first, second := runner.NewRepo(t), runner.NewRepo(t)
	b := newBench(t, []string{first, second}, taskRules(says("resolved")))
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	wt := task.WorktreePaths[second]
	commit(t, wt, "README.md", "task side\n")
	commit(t, second, "README.md", "main side\n")
	b.accept(task)
	runner.WaitUntil(t, "the agent is told", func() bool { return len(b.taskLaunches()) == 1 })
	if told := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(told, wt) || strings.Contains(told, task.WorktreePaths[first]+" needs") {
		t.Errorf("the agent was told %q, want the worktree %s", told, wt)
	}
}

// TestEdge_ADeletedWorkspaceLeavesNothing checks that the tasks of a deleted
// workspace take their worktrees and branches with them, whether the workspace
// is open or closed, and that an agent at work is stopped. The repository
// and the tasks of other workspaces stay.
func TestEdge_ADeletedWorkspaceLeavesNothing(t *testing.T) {
	t.Parallel()
	mine, other := runner.NewRepo(t), runner.NewRepo(t)
	b, mgr, leave := newManagedBench(t, mine, taskRules(reply{Hold: true}))
	first := mgr.Opened()[0].WorkspaceID
	b.addWorktreeTask(store.TaskStatusFailed)
	leave()
	if !b.store.IsClosed() {
		t.Fatal("the first workspace is still open")
	}
	b.store, _ = openFolder(t, mgr, other)
	second := mgr.Opened()[0].WorkspaceID
	running, _ := b.addWorktreeTask(store.TaskStatusInProgress)

	if err := mgr.Delete(first); err != nil {
		t.Fatal(err)
	}
	b.settle()
	if got := git(t, mine, "for-each-ref"); strings.Contains(got, "wallfacer") {
		t.Errorf("the closed workspace leaves:\n%s", got)
	}
	if entries, err := os.ReadDir(b.WorktreesDir()); err != nil || len(entries) != 1 || !exists(filepath.Join(running.WorktreePaths[other], "README.md")) {
		t.Errorf("folders = %v, %v, want that of the other workspace", entries, err)
	}

	// An app of the folder itself is in no worktree.
	key := preview.Key{Workspace: second, Of: preview.Folder}
	app := preview.Program{Name: "web", Folder: other, Start: previewtest.App("silent")}.In(other)
	if err := b.Previews().Start(key, preview.App{Programs: []preview.Place{app}}); err != nil {
		t.Fatal(err)
	}

	b.RunBackground(running.ID)
	runner.WaitUntil(t, "the agent runs", func() bool { return len(b.launches()) == 1 })
	if err := mgr.Delete(second); err != nil {
		t.Fatal(err)
	}
	if left := b.Previews().Of(second); len(left) != 0 {
		t.Errorf("the deleted workspace still runs %+v", left)
	}
	runner.WaitUntil(t, "the agent has ended", func() bool { return len(b.running()) == 0 })
	b.settle()
	if got := git(t, other, "for-each-ref"); strings.Contains(got, "wallfacer") {
		t.Errorf("the open workspace leaves:\n%s", got)
	}
	if entries, err := os.ReadDir(b.WorktreesDir()); err != nil || len(entries) != 0 {
		t.Errorf("folders = %v, %v, want none", entries, err)
	}
	if !exists(filepath.Join(mine, "README.md")) || !exists(filepath.Join(other, "README.md")) {
		t.Error("a repository has lost its files")
	}
}

// TestEdge_ARunLeavesNoFolderWithoutWorktrees checks a run whose worktrees are
// removed while its agent works: the description of the board, which it keeps
// beside them, goes as well.
func TestEdge_ARunLeavesNoFolderWithoutWorktrees(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(held(says("done"))))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	if !exists(filepath.Join(b.taskDir(task), "board.json")) {
		t.Error("the agent has no board")
	}
	now := b.task(task)
	b.CleanupWorktrees(task.ID, now.WorktreePaths, now.BranchName)
	if exists(now.WorktreePaths[repo]) {
		b.release()
		t.Skip("the folder in which a program works cannot be removed here")
	}
	b.release()
	b.settle()
	if entries, err := os.ReadDir(b.WorktreesDir()); err != nil || len(entries) != 0 {
		t.Errorf("folders = %v, %v, want none", entries, err)
	}
}

// TestEdge_AFolderLeavesTheWorkspace takes the folder of a task out of its workspace while the
// task waits. Its agent goes on where the work is, and not in the folder that is there now.
func TestEdge_AFolderLeavesTheWorkspace(t *testing.T) {
	t.Parallel()
	b, mgr, _ := newManagedBench(t, runner.NewRepo(t), among(rule{Match: "", Replies: []reply{says("done"), says("better")}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if _, err := mgr.Update(mgr.Opened()[0].WorkspaceID, func(w *workspace.Workspace) error {
		w.Folders = []string{runner.NewRepo(t)}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.tell(task, "make it better")
	if all := b.taskLaunches(); len(all) != 2 || all[1].Dir != all[0].Dir {
		t.Errorf("the agents worked in %+v, want the same folder twice", all)
	}
}

// TestEdge_ADeletedWorkspaceLetsAMergeEnd deletes a workspace while work of it lands. A merge
// that is cut off could leave half of it, so it ends first and removes its copy itself.
func TestEdge_ADeletedWorkspaceLetsAMergeEnd(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, mgr, _ := newManagedBench(t, repo, nil)
	task := b.addWork("work.txt", "work")
	begun, goOn := filepath.Join(t.TempDir(), "begun"), filepath.Join(t.TempDir(), "go")
	inHook(t, repo, "post-merge", fmt.Sprintf("touch '%s'; while [ ! -e '%s' ]; do sleep 0.01; done", filepath.ToSlash(begun), filepath.ToSlash(goOn)))
	b.accept(task)
	runner.WaitUntil(t, "the work lands", func() bool { return exists(begun) })
	if err := mgr.Delete(mgr.Opened()[0].WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if !exists(task.WorktreePaths[repo]) {
		t.Error("the copy went under the merge")
	}
	writeFile(t, goOn, "")
	b.settle()
	if got := readFile(filepath.Join(repo, "work.txt")); got != "work" || exists(task.WorktreePaths[repo]) {
		t.Errorf("the folder has %q, and the copy is there: %v", got, exists(task.WorktreePaths[repo]))
	}
}
