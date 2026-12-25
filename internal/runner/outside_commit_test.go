// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// refuseCommits makes git refuse every commit in the repository of dir: it
// asks for a signature from a program that does not exist.
func refuseCommits(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "commit.gpgsign", "true")
	git(t, dir, "config", "gpg.program", filepath.Join(dir, "no-such-program"))
}

// lockIndex makes git refuse every change to the index of the checkout in dir.
func lockIndex(t *testing.T, dir string) {
	t.Helper()
	writeFile(t, filepath.Join(git(t, dir, "rev-parse", "--absolute-git-dir"), "index.lock"), "")
}

// TestEdge_CommitMergesTheWork checks the way of a task's edits into main: one
// commit with the agent's message, rebased onto what was committed meanwhile.
// The hashes and the commit are stored, and the worktree and its branch go.
func TestEdge_CommitMergesTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("sum: add the operand")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	writeFile(t, filepath.Join(wt, "work.txt"), "edit")
	commit(t, repo, "other.txt", "meanwhile")
	base := git(t, repo, "rev-parse", "main")

	if err := b.Commit(task.ID, ""); err != nil {
		t.Fatal(err)
	}
	head := git(t, repo, "rev-parse", "main")
	if got := git(t, repo, "log", "-1", "--format=%s %P", "main"); got != "sum: add the operand "+base {
		t.Errorf("last commit = %q, want the agent's message on top of %s", got, base)
	}
	if got := readFile(filepath.Join(repo, "work.txt")); got != "edit" {
		t.Errorf("work.txt = %q, want the edit", got)
	}
	task = b.task(task)
	if task.CommitHashes[repo] != head || task.BaseCommitHashes[repo] != base {
		t.Errorf("stored hashes %v on %v, want %s on %s", task.CommitHashes, task.BaseCommitHashes, head, base)
	}
	if saved, err := b.store.GetTaskCommits(task.ID); err != nil || len(saved) != 1 || saved[0].Subject != "sum: add the operand" || !strings.Contains(saved[0].Patch, "+edit") {
		t.Errorf("stored commits = %+v, %v, want the one with its patch", saved, err)
	}
	if exists(wt) || git(t, repo, "branch", "--list", task.BranchName) != "" {
		t.Error("the worktree or its branch is still there")
	}
}

// TestEdge_TwoTasksOnOneRepository checks two tasks that are committed at the
// same time. Neither sees the other's files before, and both end up on main in
// one line, the second on top of the first.
func TestEdge_TwoTasksOnOneRepository(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("add work"), says("add work")}}})
	first, wt1 := b.addWorktreeTask(store.TaskStatusCommitting)
	second, wt2 := b.addWorktreeTask(store.TaskStatusCommitting)
	writeFile(t, filepath.Join(wt1, "README.md"), "changed\n")
	writeFile(t, filepath.Join(wt2, "work.txt"), "new")
	if first.BranchName == second.BranchName || exists(filepath.Join(wt1, "work.txt")) || exists(filepath.Join(repo, "work.txt")) || readFile(filepath.Join(wt2, "README.md")) != "start\n" {
		t.Error("the worktrees are not apart")
	}
	var wg sync.WaitGroup
	for _, task := range []*store.Task{first, second} {
		wg.Go(func() {
			if err := b.Commit(task.ID, ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if readme, work := readFile(filepath.Join(repo, "README.md")), readFile(filepath.Join(repo, "work.txt")); readme != "changed\n" || work != "new" {
		t.Errorf("README.md = %q, work.txt = %q, want the work of both", readme, work)
	}
	if all, merges := git(t, repo, "rev-list", "--count", "main"), git(t, repo, "rev-list", "--merges", "--count", "main"); all != "3" || merges != "0" {
		t.Errorf("main has %s commits and %s merges, want 3 and none", all, merges)
	}
}

// TestEdge_CommitWithoutChanges checks a task that changed nothing: main stays,
// and the commit the work was compared with is stored.
func TestEdge_CommitWithoutChanges(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusCommitting)
	before := git(t, repo, "rev-parse", "main")
	if err := b.Commit(task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := git(t, repo, "rev-parse", "main"); got != before {
		t.Errorf("main moved from %s to %s", before, got)
	}
	if got := b.task(task).BaseCommitHashes[repo]; got != before {
		t.Errorf("stored base = %q, want %s", got, before)
	}
}

// TestEdge_CommitIntoAFolder checks a workspace that is no repository: the
// edits, a new and a deleted file, reach the folder, which stays a plain one.
func TestEdge_CommitIntoAFolder(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeFile(t, filepath.Join(ws, "kept.txt"), "kept")
	b := newBench(t, []string{ws}, []rule{{Match: commitPrompt, Replies: []reply{says("add work")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	writeFile(t, filepath.Join(wt, "sub", "work.txt"), "edit")
	if err := b.Commit(task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := readFile(filepath.Join(ws, "sub", "work.txt")); got != "edit" || readFile(filepath.Join(ws, "kept.txt")) != "kept" || exists(filepath.Join(ws, ".git")) {
		t.Errorf("the folder holds %q, a repository: %v", got, exists(filepath.Join(ws, ".git")))
	}
	if got := b.task(task).SnapshotDiffs[ws]; !strings.Contains(got, "+edit") {
		t.Errorf("stored diff = %q, want the edit", got)
	}
}

// TestEdge_CommitResolvesAConflict checks that an agent is asked to rebase the
// worktree when git cannot, and that the merge goes on from what it did.
func TestEdge_CommitResolvesAConflict(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: conflictPrompt, Replies: []reply{{
		Git: [][]string{{"rebase", "-X", "theirs", "main"}}, Stdout: says("resolved").Stdout, Stderr: "a warning",
	}}}})
	task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	if err := b.Commit(task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := readFile(filepath.Join(repo, "README.md")); got != "task side\n" {
		t.Errorf("README.md = %q, want the resolved text", got)
	}
	if got := b.events(task, store.EventTypeSystem); !strings.Contains(got, "conflict_resolver") || !strings.Contains(got, "stderr.txt") {
		t.Errorf("events = %s, want the resolver and its stderr", got)
	}
}

// TestEdge_CommitNamesChangesLeftInTheStash checks a merge into a folder with
// uncommitted changes. They come back, and when they do not fit with what was
// merged, the task says where they are: git keeps them in its stash.
func TestEdge_CommitNamesChangesLeftInTheStash(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file string // that the person changed
		left bool   // in the stash
	}{
		"another file": {"mine.txt", false},
		"the same one": {"README.md", true},
		"a new one":    {"work.txt", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, nil)
			task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
			commit(t, wt, "README.md", "task side\n")
			commit(t, wt, "work.txt", "task side\n")
			writeFile(t, filepath.Join(repo, c.file), "my side\n")
			if err := b.Commit(task.ID, ""); err != nil {
				t.Fatal(err)
			}
			if got := git(t, repo, "show", "main:README.md"); got != "task side" {
				t.Errorf("README.md on main = %q, want the task's", got)
			}
			events := b.events(task, store.EventTypeError)
			if told := strings.Contains(events, "git stash"); told != c.left {
				t.Errorf("errors = %s, want the stash named: %v", events, c.left)
			}
			if kept := git(t, repo, "stash", "list") != ""; kept != c.left {
				t.Errorf("a stash is left: %v, want %v", kept, c.left)
			}
			if got := readFile(filepath.Join(repo, c.file)); !c.left && got != "my side\n" {
				t.Errorf("%s = %q, want the person's text", c.file, got)
			}
		})
	}
}

// TestEdge_TheConflictPromptNamesTheSides checks what the agent is told about
// the markers of a conflict against those that git writes during a rebase, where
// HEAD is the branch that the task is put on.
func TestEdge_TheConflictPromptNamesTheSides(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: conflictPrompt, Replies: []reply{{
		Git: [][]string{{"rebase", "-X", "theirs", "main"}}, Stdout: says("resolved").Stdout,
	}}}})
	task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	_ = exec.Command("git", "-C", wt, "rebase", "main").Run() // stops at the conflict
	markers := readFile(filepath.Join(wt, "README.md"))
	git(t, wt, "rebase", "--abort")
	if !strings.HasPrefix(markers, "<<<<<<< HEAD\nmain side\n=======\ntask side\n>>>>>>> ") {
		t.Fatalf("git writes %q, so the test is wrong", markers)
	}
	if err := b.Commit(task.ID, ""); err != nil {
		t.Fatal(err)
	}
	prompt := strings.Join(b.taskLaunches()[0].Args, " ")
	upstream := strings.Index(prompt, "<<<<<<< HEAD to ======= is what 'main' has")
	own := strings.Index(prompt, "======= to >>>>>>> is what the task changed")
	if upstream < 0 || own < upstream {
		t.Errorf("the agent was told %q, want HEAD as the side of main", prompt)
	}
}

// TestEdge_CommitKeepsTheWorkOnFailure checks the steps at which the pipeline
// can fail: the error and an event name the step, the worktree stays, and main
// does not move.
func TestEdge_CommitKeepsTheWorkOnFailure(t *testing.T) {
	t.Parallel()
	message := rule{Match: commitPrompt, Replies: []reply{says("add work")}}
	for _, tc := range []struct {
		name    string
		rule    rule
		prepare func(t *testing.T, repo, wt string)
		want    string
	}{
		{"staging", message, func(t *testing.T, _, wt string) {
			writeFile(t, filepath.Join(wt, "work.txt"), "edit")
			lockIndex(t, wt)
		}, "staging failed"},
		{"message", rule{Match: commitPrompt, Replies: []reply{{Stderr: "no agent today", Exit: 1}}}, func(t *testing.T, _, wt string) {
			writeFile(t, filepath.Join(wt, "work.txt"), "edit")
		}, "no agent today"},
		{"committing", message, func(t *testing.T, _, wt string) {
			writeFile(t, filepath.Join(wt, "work.txt"), "edit")
			refuseCommits(t, wt)
		}, "commit failed"},
		{"merging", message, func(t *testing.T, repo, wt string) {
			commit(t, wt, "work.txt", "edit")
			lockIndex(t, repo)
		}, "ff-merge"},
		{"resolving a conflict", rule{Match: conflictPrompt, Replies: []reply{{Stderr: "resolver died", Exit: 1}}}, func(t *testing.T, repo, wt string) {
			commit(t, wt, "README.md", "task side\n")
			commit(t, repo, "README.md", "main side\n")
		}, "resolver died"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, []rule{tc.rule})
			task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
			tc.prepare(t, repo, wt)
			before := git(t, repo, "rev-parse", "main")
			if err := b.Commit(task.ID, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if got := b.events(task, store.EventTypeError); !strings.Contains(got, tc.want) {
				t.Errorf("error events = %s, want %q", got, tc.want)
			}
			if !exists(wt) || git(t, repo, "rev-parse", "main") != before {
				t.Errorf("worktree there: %v, main moved: %v", exists(wt), git(t, repo, "rev-parse", "main") != before)
			}
		})
	}
}

// TestEdge_CommitWithoutAWorktree checks that a task without a worktree, and
// one whose server is stopping, is an error and no commit.
func TestEdge_CommitWithoutAWorktree(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task := b.addTask(store.TaskStatusCommitting, store.TaskCreateOptions{})
	if err := b.Commit(task.ID, ""); err == nil || !strings.Contains(err.Error(), "no worktrees") {
		t.Errorf("without a worktree: err = %v", err)
	}
	task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	writeFile(t, filepath.Join(wt, "work.txt"), "edit")
	b.Shutdown()
	if err := b.Commit(task.ID, ""); err == nil || !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Errorf("after the shutdown: err = %v", err)
	}
	if git(t, wt, "status", "--porcelain") == "" || len(b.launches()) != 0 {
		t.Error("the stopped commit went on")
	}
}

// TestEdge_PushAfterACommit checks the push that follows a commit: from the
// threshold on the work reaches the remote, below it nothing is sent, and a
// push the remote refuses is an error on the task, which is committed all the
// same. A workspace without a task follows the same settings.
func TestEdge_PushAfterACommit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		threshold string
		broken    bool
		pushed    bool
		typ       store.EventType
		event     string
	}{
		{"default threshold", "", false, true, store.EventTypeSystem, "Pushed "},
		{"below the threshold", "WALLFACER_AUTO_PUSH_THRESHOLD=2", false, false, store.EventTypeError, ""},
		{"remote gone", "", true, false, store.EventTypeError, "could not be pushed"},
		{"switched off", "WALLFACER_AUTO_PUSH=false", false, false, store.EventTypeError, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			origin, repo := t.TempDir(), runner.NewRepo(t)
			git(t, origin, "init", "--bare", "-b", "main")
			git(t, repo, "remote", "add", "origin", origin)
			git(t, repo, "push", "-u", "origin", "main")
			if tc.broken {
				git(t, repo, "remote", "set-url", "--push", "origin", filepath.Join(origin, "gone"))
			}
			b := newBench(t, []string{repo}, nil, withEnv(t, "WALLFACER_AUTO_PUSH=true", tc.threshold))
			pushed := func() bool { return git(t, origin, "rev-parse", "main") == git(t, repo, "rev-parse", "main") }

			task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
			commit(t, wt, "work.txt", "edit")
			if err := b.Commit(task.ID, ""); err != nil {
				t.Fatal(err)
			}
			if got := b.events(task, tc.typ); pushed() != tc.pushed || !strings.Contains(got, tc.event) || (tc.event == "" && got != "") {
				t.Errorf("pushed: %v, events = %s, want %v and %q", pushed(), got, tc.pushed, tc.event)
			}
			if tc.threshold == "" {
				commit(t, repo, "plan.md", "plan")
				b.MaybeAutoPushWorkspace(context.Background(), repo)
				if pushed() != tc.pushed {
					t.Errorf("workspace pushed: %v, want %v", pushed(), tc.pushed)
				}
			}
		})
	}
}

// TestEdge_SyncBringsInMain checks a task that is behind main: its commits and
// uncommitted edits end up on top of main, main itself does not move, and the
// task returns to the state it had.
func TestEdge_SyncBringsInMain(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, wt, "work.txt", "edit")
	writeFile(t, filepath.Join(wt, "draft.txt"), "not committed")
	commit(t, repo, "other.txt", "meanwhile")
	done := 0
	b.SyncWorktreesBackground(task.ID, "", store.TaskStatusWaiting, func() { done++ })
	b.settle()
	if got := b.task(task).Status; got != store.TaskStatusWaiting || done != 1 {
		t.Errorf("status = %s after %d callbacks, want waiting after one", got, done)
	}
	for name, want := range map[string]string{"work.txt": "edit", "other.txt": "meanwhile", "draft.txt": "not committed"} {
		if got := readFile(filepath.Join(wt, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got := git(t, wt, "rev-list", "--count", "HEAD..main"); got != "0" || exists(filepath.Join(repo, "work.txt")) {
		t.Errorf("behind main by %s, main has the work: %v", got, exists(filepath.Join(repo, "work.txt")))
	}
}

// TestEdge_SyncHandsAConflictToTheAgent checks that a conflict the resolver
// cannot clear becomes a turn of the task's own agent, which is told what to
// do, and that the worktree is on its branch with its commits.
func TestEdge_SyncHandsAConflictToTheAgent(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, append([]rule{{Match: conflictPrompt, Replies: []reply{{Stderr: "resolver died", Exit: 1}}}}, taskRules(says("merged by hand"))...))
	task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	if err := b.store.UpdateTaskResult(t.Context(), task.ID, "changed it", "s0", "end_turn", 0); err != nil {
		t.Fatal(err)
	}
	b.SyncWorktreesBackground(task.ID, "s0", store.TaskStatusWaiting)
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || text(got.Result) != "merged by hand" {
		t.Errorf("status %s, result %q, want the agent's turn", got.Status, text(got.Result))
	}
	last := strings.Join(b.taskLaunches()[1].Args, " ")
	if !strings.Contains(last, "conflicting changes") || !strings.Contains(last, "--resume s0") {
		t.Errorf("the agent was told %q, want the conflict in its session", last)
	}
	// Both agents have a turn of their own, so neither output is lost.
	for name, want := range map[string]string{"outputs/turn-0001.stderr.txt": "resolver died", "outputs/turn-0002.json": "merged by hand"} {
		if got, err := b.store.ReadBlob(task.ID, name); err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s = %q, %v, want %q", name, got, err, want)
		}
	}
	if got := readFile(filepath.Join(wt, "README.md")); got != "task side\n" || git(t, wt, "branch", "--show-current") != task.BranchName {
		t.Errorf("README.md = %q on %q", got, git(t, wt, "branch", "--show-current"))
	}
}

// namedRepo is runner.NewRepo in a folder of the given name.
func namedRepo(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	move(t, runner.NewRepo(t), dir)
	return dir
}

// TestEdge_SyncSaysWhatItDid checks the timeline of a sync of several folders:
// each is named with what happened to it, and one that could not be synced is
// never called up to date.
func TestEdge_SyncSaysWhatItDid(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "plainfolder")
	writeFile(t, filepath.Join(folder, "notes.txt"), "text")
	behind, current, gone, broken := namedRepo(t, "behind"), namedRepo(t, "current"), namedRepo(t, "gone"), namedRepo(t, "broken")
	b := newBench(t, []string{behind, current, gone, broken, folder}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	git(t, behind, "remote", "add", "origin", filepath.Join(behind, "no-such-remote"))
	commit(t, behind, "other.txt", "meanwhile")
	remove(t, task.WorktreePaths[gone])
	writeFile(t, filepath.Join(task.WorktreePaths[broken], ".git"), "no link")

	b.SyncWorktrees(task.ID, "", store.TaskStatusWaiting)
	if got := b.task(task).Status; got != store.TaskStatusWaiting {
		t.Errorf("status = %s, want waiting", got)
	}
	notes := strings.Split(strings.TrimSpace(b.events(task, store.EventTypeSystem)), "\n")
	wants := []string{
		"behind could not be fetched from its remote", "Brought 1 commit of main into behind.", "current was already up to date with main.",
		"broken is not synced: it could not be compared with main", "gone is not synced: its working copy no longer exists.",
		"plainfolder is not synced: it is not a git repository.",
	}
	all := strings.Join(notes, "\n")
	for _, want := range wants {
		if !strings.Contains(all, want) {
			t.Errorf("the history does not say %q:\n%s", want, all)
		}
	}
	if len(notes) != len(wants) {
		t.Errorf("%d entries, want one for each fact:\n%s", len(notes), all)
	}
	if !exists(filepath.Join(task.WorktreePaths[behind], "other.txt")) {
		t.Error("the repository that was behind has not been synced")
	}
}

// TestEdge_SyncNamesWhatIsLeft checks a sync that stops at a conflict: the
// repositories after it are named, since the task's agent takes over.
func TestEdge_SyncNamesWhatIsLeft(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	first, second := filepath.Join(folder, "a-first"), filepath.Join(folder, "b-second")
	move(t, runner.NewRepo(t), first)
	move(t, runner.NewRepo(t), second)
	b := newBench(t, []string{second, first}, append([]rule{{Match: conflictPrompt, Replies: []reply{{Stderr: "resolver died", Exit: 1}}}}, taskRules(says("merged by hand"))...))
	task, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, task.WorktreePaths[first], "README.md", "task side\n")
	commit(t, first, "README.md", "main side\n")
	commit(t, second, "other.txt", "meanwhile")
	b.SyncWorktreesBackground(task.ID, "s0", store.TaskStatusWaiting)
	b.settle()
	if got := b.events(task, store.EventTypeSystem); !strings.Contains(got, "b-second is not synced: the sync stopped before it") {
		t.Errorf("the timeline does not name the repository that is left:\n%s", got)
	}
}

// TestEdge_SyncOfACancelledTask checks that a task cancelled while an agent
// resolves a conflict gets no other agent, and stays cancelled. The agent ends
// before or after the change is stored.
func TestEdge_SyncOfACancelledTask(t *testing.T) {
	t.Parallel()
	for _, killedFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("agent ends first %v", killedFirst), func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, append([]rule{{Match: conflictPrompt, Replies: []reply{{Hold: true}}}}, taskRules(says("too late"))...))
			task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
			commit(t, wt, "README.md", "task side\n")
			commit(t, repo, "README.md", "main side\n")
			b.SyncWorktreesBackground(task.ID, "s0", store.TaskStatusWaiting)
			runner.WaitUntil(t, "the resolver runs", func() bool { return len(b.launches()) == 1 })
			steps := []func(){
				func() { b.StopAgents(task.ID); b.settle() },
				func() {
					if err := b.store.CancelTask(context.Background(), task.ID); err != nil {
						t.Fatal(err)
					}
				},
			}
			if !killedFirst {
				slices.Reverse(steps)
			}
			for _, step := range steps {
				step()
			}
			if got := b.task(task); got.Status != store.TaskStatusCancelled || len(b.launches()) != 1 {
				t.Errorf("status %s after %d agents, want cancelled after the resolver alone", got.Status, len(b.launches()))
			}
		})
	}
}

// TestEdge_ASyncThatFailsSaysWhyFirst checks a sync that git refuses. What
// failed is on the task when its status changes, since the automation decides
// about a retry at that moment.
func TestEdge_ASyncThatFailsSaysWhyFirst(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, wt, "work.txt", "edit")
	commit(t, repo, "other.txt", "meanwhile")
	lockIndex(t, wt)
	id, changes := b.store.Subscribe()
	defer b.store.Unsubscribe(id)
	b.SyncWorktrees(task.ID, "s0", store.TaskStatusWaiting)
	for {
		select {
		case d := <-changes:
			got := d.Value.Task
			if got.Status != store.TaskStatusFailed {
				continue
			}
			if got.FailureCategory != store.FailureCategorySyncError || !strings.Contains(text(got.Result), "index.lock") {
				t.Errorf("failed with category %q and result %q, want a sync error that names the lock", got.FailureCategory, text(got.Result))
			}
			if events := b.events(task, store.EventTypeError); text(got.StopReason) != "sync_failed" || !strings.Contains(events, "index.lock") {
				t.Errorf("stop reason %q, errors on the timeline %q", text(got.StopReason), events)
			}
			return
		default:
			t.Fatalf("the task did not fail; it is %s", b.task(task).Status)
		}
	}
}

// TestEdge_CommitOfSeveralRepositoriesIsAllOrNothing checks a task on two
// repositories of which one cannot go through. Neither is merged, both keep
// their worktree, their branch and the work on it, and the error and an event
// name the repository. The same commit goes through once the cause is gone.
func TestEdge_CommitOfSeveralRepositoriesIsAllOrNothing(t *testing.T) {
	t.Parallel()
	index := func(t *testing.T, dir string) string {
		return filepath.Join(git(t, dir, "rev-parse", "--absolute-git-dir"), "index.lock")
	}
	for _, tc := range []struct {
		name          string
		breakIt, mend func(t *testing.T, repo, wt string)
		says          string
	}{
		{"commit refused", func(t *testing.T, _, wt string) { refuseCommits(t, wt) },
			func(t *testing.T, _, wt string) { git(t, wt, "config", "commit.gpgsign", "false") }, "no-such-program"},
		{"not staged", func(t *testing.T, _, wt string) { lockIndex(t, wt) },
			func(t *testing.T, _, wt string) { remove(t, index(t, wt)) }, "index.lock"},
		{"worktree gone", func(t *testing.T, _, wt string) { move(t, wt, wt+".away") },
			func(t *testing.T, _, wt string) { move(t, wt+".away", wt) }, "missing"},
		{"link to the repository gone", func(t *testing.T, _, wt string) { move(t, filepath.Join(wt, ".git"), wt+".link") },
			func(t *testing.T, _, wt string) { move(t, wt+".link", filepath.Join(wt, ".git")) }, "no longer linked"},
		{"main cannot move", func(t *testing.T, repo, _ string) { lockIndex(t, repo) },
			func(t *testing.T, repo, _ string) { remove(t, index(t, repo)) }, "index.lock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			good, bad := runner.NewRepo(t), runner.NewRepo(t)
			b := newBench(t, []string{good, bad}, []rule{{Match: commitPrompt, Replies: []reply{says("add work"), says("add work")}}})
			task, _ := b.addWorktreeTask(store.TaskStatusCommitting)
			for repo, wt := range task.WorktreePaths {
				writeFile(t, filepath.Join(wt, "work.txt"), "edit of "+repo)
			}
			tc.breakIt(t, bad, task.WorktreePaths[bad])

			err := b.Commit(task.ID, "")
			if err == nil || !strings.Contains(err.Error(), bad) || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("err = %v, want %s and %q", err, bad, tc.says)
			}
			if got := b.events(task, store.EventTypeError); !strings.Contains(got, filepath.Base(bad)) || !strings.Contains(got, tc.says) {
				t.Errorf("error events = %s, want the repository and %q", got, tc.says)
			}
			if got := b.events(task, store.EventTypeSystem); strings.Contains(got, "of "+filepath.Base(bad)+" as commit") {
				t.Errorf("a merge that did not happen is on record: %s", got)
			}
			if !exists(filepath.Join(task.WorktreePaths[good], "work.txt")) {
				t.Error("the worktree of the other repository is gone")
			}
			for _, repo := range []string{good, bad} {
				if git(t, repo, "branch", "--list", task.BranchName) == "" {
					t.Errorf("the branch in %s is gone", repo)
				}
			}
			if tc.name != "main cannot move" && exists(filepath.Join(good, "work.txt")) {
				t.Error("the other repository was merged alone")
			}

			tc.mend(t, bad, task.WorktreePaths[bad])
			if err := b.Commit(task.ID, ""); err != nil {
				t.Fatalf("second commit: %v", err)
			}
			got := b.task(task)
			for _, repo := range []string{good, bad} {
				if got := readFile(filepath.Join(repo, "work.txt")); got != "edit of "+repo {
					t.Errorf("%s holds %q, want its own work", repo, got)
				}
				if head := git(t, repo, "rev-parse", "main"); got.CommitHashes[repo] != head || got.BaseCommitHashes[repo] == head {
					t.Errorf("stored hashes of %s: %s on %s, main is at %s", repo, got.CommitHashes[repo], got.BaseCommitHashes[repo], head)
				}
			}
		})
	}
}

// TestEdge_CommitKeepsInstructionFiles checks that a CLAUDE.md or AGENTS.md the
// task wrote is committed like any other file.
func TestEdge_CommitKeepsInstructionFiles(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("add instructions")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		writeFile(t, filepath.Join(wt, name), "rules")
	}
	if err := b.Commit(task.ID, ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		if got := readFile(filepath.Join(repo, name)); got != "rules" {
			t.Errorf("%s = %q, want what the task wrote", name, got)
		}
	}
}

// TestEdge_CommitOfAnotherCheckout checks a worktree that the agent did not
// leave on the task's branch. Commits on top of the branch are merged, wherever
// they are; when the branch holds others, nothing is merged and nothing goes.
func TestEdge_CommitOfAnotherCheckout(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(t *testing.T, wt string){
		"another branch": func(t *testing.T, wt string) { git(t, wt, "checkout", "-b", "mine") },
		"no branch":      func(t *testing.T, wt string) { git(t, wt, "checkout", "--detach") },
		"work on both of them": func(t *testing.T, wt string) {
			commit(t, wt, "first.txt", "1")
			git(t, wt, "checkout", "--detach", "HEAD~1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, always())
			task, wt := b.addWorktreeTask(store.TaskStatusCommitting)
			leave(t, wt)
			commit(t, wt, "work.txt", "edit")
			commit(t, repo, "other.txt", "meanwhile")
			err := b.Commit(task.ID, "")
			if name == "work on both of them" {
				if err == nil || !strings.Contains(err.Error(), repo) || !exists(wt) {
					t.Errorf("err = %v, worktree there: %v, want an error that names %s and the worktree", err, exists(wt), repo)
				}
				return
			}
			if err != nil || readFile(filepath.Join(repo, "work.txt")) != "edit" {
				t.Errorf("err = %v and work.txt = %q, want the work merged", err, readFile(filepath.Join(repo, "work.txt")))
			}
		})
	}
}

// TestEdge_ACancelledTaskIsNotSynced checks a task that was cancelled before the
// sync got to its repository: its worktree stays as it is.
func TestEdge_ACancelledTaskIsNotSynced(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, repo, "other.txt", "meanwhile")
	if err := b.store.CancelTask(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.SyncWorktrees(task.ID, "", store.TaskStatusWaiting)
	if got := b.task(task).Status; got != store.TaskStatusCancelled || exists(filepath.Join(wt, "other.txt")) {
		t.Errorf("status %s, synced %v, want it cancelled and untouched", got, exists(filepath.Join(wt, "other.txt")))
	}
}
