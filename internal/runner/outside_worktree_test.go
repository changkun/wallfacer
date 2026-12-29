// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestEdge_ABrokenLinkKeepsTheWork checks working copies that are no checkout any
// more: the health watcher and the next run link them again, with the commits
// on the branch and the files nobody committed. Without their repository, the files are
// what is left of the commits.
func TestEdge_ABrokenLinkKeepsTheWork(t *testing.T) {
	t.Parallel()
	link := func(t *testing.T, wt string) { remove(t, filepath.Join(wt, ".git")) }
	repository := func(t *testing.T, wt string) {
		remove(t, git(t, wt, "rev-parse", "--absolute-git-dir"))
	}
	for name, tc := range map[string]struct {
		repo    bool
		breakIt []func(*testing.T, string)
		last    string // commit
		changes string
	}{
		"link":                {true, []func(*testing.T, string){link}, "change work.txt", "?? sub/"},
		"repository":          {true, []func(*testing.T, string){repository}, "start", "?? sub/\n?? work.txt"},
		"link and repository": {true, []func(*testing.T, string){repository, link}, "start", "?? sub/\n?? work.txt"},
		"copy of a folder":    {false, []func(*testing.T, string){link}, "", "?? sub/"},
	} {
		for _, by := range []string{"watcher", "run"} {
			t.Run(name+" by the "+by, func(t *testing.T) {
				t.Parallel()
				ws := t.TempDir()
				if tc.repo {
					ws = runner.NewRepo(t)
				}
				b := newBench(t, []string{ws}, taskRules(says("done")))
				task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
				if tc.repo {
					commit(t, wt, "work.txt", "committed")
				}
				writeFile(t, filepath.Join(wt, "sub", "draft.txt"), "not committed")
				for _, f := range tc.breakIt {
					f(t, wt)
				}

				if by == "watcher" {
					stop := start(t, b.StartWorktreeHealthWatcher)
					runner.WaitUntil(t, "the restore is on record", func() bool {
						return strings.Contains(b.events(task, store.EventTypeSystem), "has been restored")
					})
					stop()
				} else if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
					t.Fatal(err)
				} else if got := b.run(task).Status; got != store.TaskStatusWaiting {
					t.Errorf("status after the run = %s", got)
				}

				if got := readFile(filepath.Join(wt, "sub", "draft.txt")); got != "not committed" {
					t.Errorf("draft.txt = %q, want what was there", got)
				}
				if got := git(t, wt, "status", "--porcelain"); got != tc.changes {
					t.Errorf("git status = %q, want %q", got, tc.changes)
				}
				if tc.repo && (git(t, wt, "branch", "--show-current") != task.BranchName || git(t, wt, "log", "-1", "--format=%s") != tc.last) {
					t.Error("the worktree is not on the task's branch")
				}
				left, _ := filepath.Glob(filepath.Join(filepath.Dir(wt), "*"))
				left = slices.DeleteFunc(left, func(path string) bool { return strings.HasPrefix(filepath.Base(path), ".") })
				if making, _ := filepath.Glob(filepath.Join(filepath.Dir(wt), ".making*")); len(making) > 0 {
					t.Errorf("left is %v", making)
				}
				if len(left) != 1 {
					t.Errorf("the task's folder holds %v", left)
				}
			})
		}
	}
}

// TestEdge_ALostFolderComesBack checks a task that goes on after the folder of
// its worktree was deleted: the run finds the committed work in the same place,
// on the same branch.
func TestEdge_ALostFolderComesBack(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(says("done")))
	task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, wt, "work.txt", "committed")
	work := testrepo.Tip(t, wt, "HEAD")
	remove(t, wt)
	got := b.run(task)
	if got.Status != store.TaskStatusWaiting || got.WorktreePaths[repo] != wt || got.BranchName != task.BranchName {
		t.Errorf("status %s in %v on %s, want waiting in %s on %s", got.Status, got.WorktreePaths, got.BranchName, wt, task.BranchName)
	}
	if git(t, wt, "rev-parse", task.BranchName) != work || git(t, wt, "branch", "--show-current") != task.BranchName || readFile(filepath.Join(wt, "work.txt")) != "committed" {
		t.Error("the worktree does not hold the work on the task's branch")
	}
	if l := b.taskLaunches(); len(l) != 1 || realPath(t, l[0].Dir) != realPath(t, wt) {
		t.Errorf("launches = %+v, want one in %s", l, wt)
	}
}

// TestEdge_WorktreesComeAndGoDuringCollections checks that worktrees can be set
// up and removed while others are collected: one of a task that is not over
// outlives a collection, and of tasks that are over none stays.
func TestEdge_WorktreesComeAndGoDuringCollections(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	var changes, collections sync.WaitGroup
	done := make(chan struct{})
	var passes atomic.Int64
	collections.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
				b.CollectWorktrees()
				passes.Add(1)
			}
		}
	})
	tasks := []*store.Task{
		b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{}),
		b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{}),
	}
	paths, branches := make([]map[string]string, len(tasks)), make([]string, len(tasks))
	for i, task := range tasks {
		changes.Go(func() {
			var err error
			if paths[i], branches[i], err = b.EnsureTaskWorktrees(task.ID, nil, ""); err != nil {
				t.Error(err)
			} else if err := b.store.UpdateTaskWorktrees(t.Context(), task.ID, paths[i], branches[i]); err != nil {
				t.Error(err)
			}
		})
	}
	changes.Wait()
	// The collection that ends first may have begun before the set-up.
	seen := passes.Load()
	runner.WaitUntil(t, "a whole collection passed", func() bool { return passes.Load() >= seen+2 })
	for _, p := range paths {
		if !exists(filepath.Join(p[repo], "README.md")) {
			t.Errorf("%s was collected", p[repo])
		}
	}
	// The worktree of the second task is left to the collections.
	changes.Go(func() { b.CleanupWorktrees(tasks[0].ID, paths[0], branches[0]) })
	for _, task := range tasks {
		if err := b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCancelled); err != nil {
			t.Error(err)
		}
	}
	changes.Wait()
	close(done)
	collections.Wait()
	b.CollectWorktrees()
	for _, task := range tasks {
		if exists(filepath.Join(b.WorktreesDir(), task.ID.String())) {
			t.Errorf("the worktree of %s is still there", task.ID)
		}
	}
	if got := git(t, repo, "branch", "--list", "task/*"); got != "" {
		t.Errorf("branches left: %s", got)
	}
}

// TestEdge_LostWorkIsNotReplaced checks a task whose working copy cannot come back, because
// nothing of it is left: that is an error, and no fresh one takes the place of the work.
func TestEdge_LostWorkIsNotReplaced(t *testing.T) {
	t.Parallel()
	repo, folder := runner.NewRepo(t), t.TempDir()
	b := newBench(t, []string{repo, folder}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	for ws, says := range map[string]string{repo: "nothing of the working copy", folder: "copy"} {
		wt := task.WorktreePaths[ws]
		lose(t, wt)
		_, _, err := b.EnsureTaskWorktrees(task.ID, map[string]string{ws: wt}, task.BranchName)
		if err == nil || !strings.Contains(err.Error(), ws) || !strings.Contains(err.Error(), says) {
			t.Errorf("err = %v, want %s and %q", err, ws, says)
		}
		if exists(wt) {
			t.Errorf("%s was made anew", wt)
		}
	}
}

// TestEdge_AFailedSetUpKeepsOtherWorktrees checks that a repository that
// cannot be set up does not cost the task the worktree of another.
func TestEdge_AFailedSetUpKeepsOtherWorktrees(t *testing.T) {
	t.Parallel()
	good, bad := runner.NewRepo(t), runner.NewRepo(t)
	b := newBench(t, []string{good, bad}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	draft := filepath.Join(task.WorktreePaths[good], "draft.txt")
	writeFile(t, draft, "not committed")
	remove(t, task.WorktreePaths[bad])
	remove(t, bad)
	if _, _, err := b.EnsureTaskWorktrees(task.ID, task.WorktreePaths, task.BranchName); err == nil {
		t.Error("the set-up of a repository that is gone passed")
	}
	if readFile(draft) != "not committed" || git(t, task.WorktreePaths[good], "branch", "--show-current") != task.BranchName {
		t.Error("the other working copy or its branch is gone")
	}
}

// TestEdge_WorkspacesOfTheSameName checks that two workspace folders with the
// same last name get a worktree each.
func TestEdge_WorkspacesOfTheSameName(t *testing.T) {
	t.Parallel()
	var repos []string
	for range 2 {
		repo := filepath.Join(t.TempDir(), "app")
		move(t, runner.NewRepo(t), repo)
		commit(t, repo, "where.txt", repo)
		repos = append(repos, repo)
	}
	b := newBench(t, repos, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	for _, repo := range repos {
		if got := readFile(filepath.Join(task.WorktreePaths[repo], "where.txt")); got != repo {
			t.Errorf("the worktree of %s is that of %s", repo, got)
		}
	}
}

// TestEdge_AServerInACopyEndsWithIt has a server that an agent or a person has started in the
// copy of a task and forgotten. It ends when the copy goes, also when it does not listen, and
// one that runs elsewhere stays.
func TestEdge_AServerInACopyEndsWithIt(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("nothing tells where the programs run: ", err)
	}
	// The path to the copies has a link in it, as each temporary folder of a Mac.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	b := newBench(t, []string{runner.NewRepo(t)}, nil, func(c *runner.RunnerConfig) { c.WorktreesDir = filepath.Join(link, "worktrees") })
	task, wt := b.addWorktreeTask(store.TaskStatusCancelled)
	serve := func(dir string) (ended chan struct{}) {
		up := filepath.Join(t.TempDir(), "up")
		server := exec.Command("sh", "-c", `trap "" TERM; touch "$1"; read -r _`, "sh", up)
		server.Dir = dir
		in, err := server.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
		ended = make(chan struct{})
		go func() { defer close(ended); _ = server.Wait() }()
		t.Cleanup(func() { _ = server.Process.Kill(); _ = in.Close(); <-ended })
		runner.WaitUntil(t, "the server runs", func() bool { return exists(up) })
		return ended
	}
	inside, outside := serve(wt), serve(t.TempDir())
	b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	runner.WaitUntil(t, "the server in the copy has ended", func() bool {
		select {
		case <-inside:
			return true
		default:
			return false
		}
	})
	select {
	case <-outside:
		t.Error("a server that has nothing to do with the task was ended")
	default:
	}
	if exists(wt) {
		t.Error("the copy is still there")
	}
}
