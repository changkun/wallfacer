// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/pkg/yamldir"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestEdge_HealthWatcherRestoresAWorktree checks the first scan of the watcher
// on worktrees that lost their folder while something works in them, or their link to the
// repository: they are rebuilt with the work committed on the branch, and the task's events
// and the counter record it. The watcher ends with its context.
func TestEdge_HealthWatcherRestoresAWorktree(t *testing.T) {
	t.Parallel()
	for lost, status := range map[string]store.TaskStatus{"": store.TaskStatusInProgress, ".git": store.TaskStatusWaiting} {
		t.Run("lost folder/"+lost, func(t *testing.T) {
			t.Parallel()
			reg := metrics.NewRegistry()
			b := newBench(t, []string{runner.NewRepo(t)}, nil, func(c *runner.RunnerConfig) { c.Reg = reg })
			task, wt := b.addWorktreeTask(status)
			commit(t, wt, "work.txt", "committed work")
			remove(t, filepath.Join(wt, lost))

			stop := start(t, b.StartWorktreeHealthWatcher)
			runner.WaitUntil(t, "the restore is on record", func() bool {
				return strings.Contains(b.events(task, store.EventTypeSystem), "has been restored")
			})
			stop()
			if got := readFile(filepath.Join(wt, "work.txt")); got != "committed work" || git(t, wt, "branch", "--show-current") != task.BranchName {
				t.Errorf("work.txt = %q on %q, want the committed work on the task's branch", got, git(t, wt, "branch", "--show-current"))
			}
			var sb strings.Builder
			reg.WritePrometheus(&sb)
			if !strings.Contains(sb.String(), "wallfacer_worktree_restorations_total 1") {
				t.Errorf("metrics lack the restoration:\n%s", sb.String())
			}
		})
	}
}

// TestEdge_HealthWatcherLeavesFilesAway checks that files which were put away are not taken for
// lost. The task that is looked at last tells that the watcher has seen all.
func TestEdge_HealthWatcherLeavesFilesAway(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	waits, away := b.addWorktreeTask(store.TaskStatusWaiting)
	b.putAway(waits, away)
	lands, lost := b.addWorktreeTask(store.TaskStatusCommitting)
	remove(t, lost)
	stop := start(t, b.StartWorktreeHealthWatcher)
	runner.WaitUntil(t, "the copy of the task that lands is restored", func() bool {
		return strings.Contains(b.events(lands, store.EventTypeSystem), "has been restored")
	})
	stop()
	if exists(away) {
		t.Error("the files that were put away are there again")
	}
}

// start runs a watcher and returns a function that stops it and waits.
func start(t *testing.T, watcher func(context.Context)) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		watcher(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

// TestEdge_CollectionRemovesFinishedWorktrees checks the collection and the
// recovery at start, which both remove the folders of finished tasks:
// the folder of a cancelled task goes, while that of a waiting task, an
// unknown task and a plain file stay.
func TestEdge_CollectionRemovesFinishedWorktrees(t *testing.T) {
	t.Parallel()
	for name, collect := range map[string]func(*bench){
		"collection": func(b *bench) { b.CollectWorktrees() },
		"recovery":   func(b *bench) { b.RecoverOrphanedTasks(context.Background(), b.store) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, nil)
			_, gone := b.addWorktreeTask(store.TaskStatusCancelled)
			_, waiting := b.addWorktreeTask(store.TaskStatusWaiting)
			unknown, plain := filepath.Join(b.WorktreesDir(), uuid.NewString(), "a.txt"), filepath.Join(b.WorktreesDir(), "file.txt")
			writeFile(t, unknown, "x")
			writeFile(t, plain, "x")
			collect(b)
			if exists(filepath.Dir(gone)) {
				t.Error("the folder of the cancelled task is still there")
			}
			for _, kept := range []string{waiting, unknown, plain} {
				if !exists(kept) {
					t.Errorf("%s was removed", kept)
				}
			}
			if got := git(t, waiting, "status", "--porcelain"); got != "" {
				t.Errorf("the waiting task's worktree reports %q", got)
			}
		})
	}
}

// TestEdge_WorktreesOfSeveralWorkspaces checks the set-up and removal of a task
// on two workspaces, and that a workspace that cannot be set up takes the
// worktrees before it back.
func TestEdge_WorktreesOfSeveralWorkspaces(t *testing.T) {
	t.Parallel()
	repo, folder := runner.NewRepo(t), t.TempDir()
	writeFile(t, filepath.Join(folder, "a.txt"), "a")
	b := newBench(t, []string{repo, folder}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	if got := readFile(filepath.Join(task.WorktreePaths[folder], "a.txt")); got != "a" || !exists(filepath.Join(task.WorktreePaths[repo], "README.md")) {
		t.Errorf("a.txt = %q, README.md there: %v, want a copy of both workspaces", got, exists(filepath.Join(task.WorktreePaths[repo], "README.md")))
	}
	b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	if exists(filepath.Join(b.WorktreesDir(), task.ID.String())) || git(t, repo, "branch", "--list", "task/*") != "" {
		t.Error("the task's folder or branch is still there")
	}

	b = newBench(t, []string{repo, filepath.Join(folder, "gone")}, nil)
	task = b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if task.Status != store.TaskStatusFailed || task.FailureCategory != store.FailureCategoryWorktree || len(b.launches()) != 0 {
		t.Errorf("status %s, category %q after %d launches, want the failed set-up", task.Status, task.FailureCategory, len(b.launches()))
	}
	if exists(filepath.Join(b.WorktreesDir(), task.ID.String())) || git(t, repo, "branch", "--list", "task/*") != "" {
		t.Error("the failed set-up left a folder or a branch")
	}
}

// TestEdge_RecoveryAfterARestart checks what a start does with the tasks it
// finds under way: an agent that stopped with the server leaves its task
// waiting, a task without its worktree fails, and accepted work stays accepted.
func TestEdge_RecoveryAfterARestart(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	stopped, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	committing, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	writeFile(t, filepath.Join(wt, "work.txt"), "not committed yet")
	lost, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	lose(t, wt)
	away, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	remove(t, wt)
	if err := b.store.UpdateTaskTestRun(t.Context(), stopped.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	b.RecoverOrphanedTasks(context.Background(), b.store)
	if got := b.task(committing).Status; got != store.TaskStatusCommitting {
		t.Errorf("a task that was landing is %s, want it in its place", got)
	}
	// The test ended without a verdict. While it counts as running, no other
	// one starts and nothing is submitted.
	if got := b.task(stopped); got.IsTestRun || got.LastTestResult != "" {
		t.Errorf("still testing %v, verdict %q, want neither", got.IsTestRun, got.LastTestResult)
	}
	for _, tc := range []struct {
		task   *store.Task
		status store.TaskStatus
		typ    store.EventType
		event  string
	}{
		{stopped, store.TaskStatusWaiting, store.EventTypeSystem, "The server restarted while the agent was working"},
		{away, store.TaskStatusWaiting, store.EventTypeSystem, "The server restarted while the agent was working"},
		{lost, store.TaskStatusFailed, store.EventTypeError, "the working copy of the task is gone"},
	} {
		if got := b.task(tc.task).Status; got != tc.status {
			t.Errorf("%q: status = %s, want %s", tc.event, got, tc.status)
		}
		if got := b.events(tc.task, tc.typ); !strings.Contains(got, tc.event) {
			t.Errorf("events = %s, want %q", got, tc.event)
		}
	}
}

// TestEdge_BoardShowsTheWorkspace checks what a task is told about the others:
// the tasks on its own workspace, itself marked, with a shortened prompt, and
// none of another workspace.
func TestEdge_BoardShowsTheWorkspace(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, nil)
	add := func(repo, prompt string) *store.Task {
		task := b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{Prompt: prompt})
		if err := b.store.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{repo: t.TempDir()}, "task/x"); err != nil {
			t.Fatal(err)
		}
		return task
	}
	self, sibling, _ := add("repo-a", "self"), add("repo-a", strings.Repeat("long ", 1000)), add("repo-b", "elsewhere")
	m, err := b.GenerateBoardManifest("", self.ID, true)
	if err != nil || len(m.Tasks) != 2 {
		t.Fatalf("board = %+v, %v, want the two tasks of the workspace", m, err)
	}
	for _, got := range m.Tasks {
		if got.IsSelf != (got.ID == self.ID.String()) || len(got.Prompt) >= 5000 {
			t.Errorf("task %s: marked as itself %v, prompt of %d bytes", got.ShortID, got.IsSelf, len(got.Prompt))
		}
		if got.ID == sibling.ID.String() && got.WorktreeMount == nil {
			t.Error("the sibling's worktree is not named")
		}
	}
}

// Whoever watches hears of a file that somebody has edited, and finds what is in it.
func TestEdge_WatchDefinitions(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, nil)
	changed, stop := b.WatchDefinitions()
	defer stop()
	writeFile(t, filepath.Join(b.AgentsDir(), "mine.yaml"), "slug: mine\ntitle: Mine\n")
	for {
		testwait.Closed(t, changed)
		if _, known := b.AgentsRegistry().Get("mine"); known {
			break
		}
	}
	writeFile(t, filepath.Join(b.FlowsDir(), "mine.yaml"), "slug: mine\nname: Mine\nsteps:\n  - agent_slug: mine\n")
	for {
		testwait.Closed(t, changed)
		if _, known := b.FlowsRegistry().Get("mine"); known {
			return
		}
	}
}

// TestEdge_ReloadOfUserFiles checks that a role and a flow written to disk are
// known after a reload, and that a broken file beside them is reported and
// changes nothing else.
func TestEdge_ReloadOfUserFiles(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, nil)
	writeFile(t, filepath.Join(b.AgentsDir(), "mine.yaml"), "slug: mine\ntitle: Mine\n")
	writeFile(t, filepath.Join(b.FlowsDir(), "mine.yaml"), "slug: mine\nname: Mine\nsteps:\n  - agent_slug: mine\n")
	known := func() bool {
		_, role := b.AgentsRegistry().Get("mine")
		_, flow := b.FlowsRegistry().Get("mine")
		return role && flow
	}
	if err := errors.Join(b.ReloadAgents(), b.ReloadFlows()); err != nil || !known() {
		t.Fatalf("reload = %v, known: %v", err, known())
	}
	writeFile(t, filepath.Join(b.AgentsDir(), "broken.yaml"), "slug: [")
	writeFile(t, filepath.Join(b.FlowsDir(), "broken.yaml"), "slug: [")
	if err := errors.Join(b.ReloadAgents(), b.ReloadFlows()); err != nil {
		t.Errorf("reload beside a broken file: %v", err)
	}
	for name, problems := range map[string][]yamldir.Problem{"agents": b.AgentsRegistry().Problems(), "flows": b.FlowsRegistry().Problems()} {
		if len(problems) != 1 || filepath.Base(problems[0].Path) != "broken.yaml" {
			t.Errorf("problems of the %s = %v, want the broken file", name, problems)
		}
	}
	if !known() {
		t.Error("the broken file took the sound one with it")
	}
}

// TestEdge_ReloadWhileRead checks that roles and flows can be read
// while the folder watcher and the API replace them.
func TestEdge_ReloadWhileRead(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, nil)
	done := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if _, ok := b.AgentsRegistry().Get("title"); !ok {
					t.Error("a built-in role is missing")
					return
				}
				if _, ok := b.FlowsRegistry().Get("implement"); !ok {
					t.Error("a built-in flow is missing")
					return
				}
			}
		})
	}
	for range 50 {
		if err := errors.Join(b.ReloadAgents(), b.ReloadFlows()); err != nil {
			t.Error(err)
		}
	}
	close(done)
	readers.Wait()
}

// TestEdge_BoardOfAPersonsTask checks that the board an agent reads leaves out
// the tasks that the owner of its task may not see, with their worktrees.
func TestEdge_BoardOfAPersonsTask(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, nil)
	add := func(owner string) string {
		return b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{CreatedBy: owner}).ID.String()
	}
	alice, bob, nobody := add("alice"), add("bob"), add("")
	for self, want := range map[string][]string{
		alice:  {alice, nobody},
		nobody: {alice, bob, nobody},
	} {
		m, err := b.GenerateBoardManifest("", uuid.MustParse(self), true)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, task := range m.Tasks {
			got = append(got, task.ID)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("the board of %s holds %v, want %v", self, got, want)
		}
	}
}
