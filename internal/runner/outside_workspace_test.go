// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// newSwitchBench builds a runner whose workspaces can be switched. The bench's
// store is that of first, the workspace shown at the start.
func newSwitchBench(t *testing.T, first string, rules []rule) (*bench, *workspace.Manager) {
	t.Helper()
	root := t.TempDir()
	mgr, err := workspace.NewManager(root, filepath.Join(root, "data"), "", []string{first})
	if err != nil {
		t.Fatal(err)
	}
	b := newBench(t, []string{first}, rules, func(c *runner.RunnerConfig) { c.WorkspaceManager = mgr })
	b.store, _ = mgr.Store()
	return b, mgr
}

// TestEdge_ATaskStaysInItsWorkspace checks a task whose workspace is not the
// one on screen any more: its turns run in its own worktree, and its status,
// its result and what is generated after the run reach its own store.
func TestEdge_ATaskStaysInItsWorkspace(t *testing.T) {
	t.Parallel()
	mine, other := runner.NewRepo(t), runner.NewRepo(t)
	first := ends("half", "max_tokens", false)
	first.Hold = true
	b, mgr := newSwitchBench(t, mine, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: titlePrompt, Replies: []reply{says("Named later")}},
		{Match: "", Replies: []reply{first, says("whole")}},
	})
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID, "go", "", false)
	runner.WaitUntil(t, "the agent runs", func() bool { return len(b.launches()) == 1 })
	if _, err := mgr.Switch([]string{other}); err != nil {
		t.Fatal(err)
	}
	b.GenerateTitleBackground(task.ID, "go")
	b.release()
	b.settle()

	got := b.task(task)
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "whole" || got.Title != "Named later" {
		t.Errorf("status %s, result %q, title %q, want the finished task", got.Status, text(got.Result), got.Title)
	}
	if o, err := b.store.GetOversight(task.ID); err != nil || len(o.Phases) != 1 {
		t.Errorf("oversight = %+v, %v, want the summary", o, err)
	}
	for _, l := range b.taskLaunches() {
		if !strings.Contains(strings.Join(l.Args, " "), titlePrompt) && realPath(t, l.Dir) != realPath(t, got.WorktreePaths[mine]) {
			t.Errorf("a turn ran in %s, want %s", l.Dir, got.WorktreePaths[mine])
		}
	}
}

// TestEdge_ATaskStartsInItsWorkspace checks a task that starts while another
// workspace is on screen: it gets the folders of its own.
func TestEdge_ATaskStartsInItsWorkspace(t *testing.T) {
	t.Parallel()
	mine, other := runner.NewRepo(t), runner.NewRepo(t)
	b, mgr := newSwitchBench(t, mine, taskRules(says("done")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	if _, err := mgr.Switch([]string{other}); err != nil {
		t.Fatal(err)
	}
	if got := b.run(task, "go", ""); got.Status != store.TaskStatusWaiting || got.WorktreePaths[mine] == "" || len(got.WorktreePaths) != 1 {
		t.Errorf("status %s with worktrees %v, want one of %s", got.Status, got.WorktreePaths, mine)
	}
}

// TestEdge_ConflictInAnotherRepository checks that the agent which resolves a
// conflict works in the worktree that has it, whichever repository of the task
// that is, and is told where it is.
func TestEdge_ConflictInAnotherRepository(t *testing.T) {
	t.Parallel()
	first, second := runner.NewRepo(t), runner.NewRepo(t)
	b := newBench(t, []string{first, second}, []rule{{Match: conflictPrompt, Replies: []reply{{
		Git: [][]string{{"rebase", "-X", "theirs", "main"}}, Stdout: says("resolved").Stdout,
	}}}})
	task, _ := b.addWorktreeTask(store.TaskStatusCommitting)
	wt := task.WorktreePaths[second]
	commit(t, wt, "README.md", "task side\n")
	commit(t, second, "README.md", "main side\n")
	if err := b.Commit(task.ID, ""); err != nil {
		t.Error(err)
	}
	if l := b.launches(); len(l) != 1 || realPath(t, l[0].Dir) != realPath(t, wt) || !strings.Contains(strings.Join(l[0].Args, " "), wt) {
		t.Errorf("launches = %+v, want one in %s", l, wt)
	}
	if got := readFile(filepath.Join(second, "README.md")); got != "task side\n" {
		t.Errorf("README.md = %q, want the resolved text", got)
	}
}
