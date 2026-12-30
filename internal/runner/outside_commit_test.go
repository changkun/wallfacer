// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// refuseCommits makes git refuse every commit in the repository of dir: it
// asks for a signature from a program that does not exist.
func refuseCommits(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "commit.gpgsign", "true")
	git(t, dir, "config", "gpg.program", filepath.Join(dir, "no-such-program"))
}

// index returns the path of the index of the checkout in dir.
func index(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(git(t, dir, "rev-parse", "--absolute-git-dir"), "index")
}

// breakIndex makes git refuse to work in the checkout in dir.
func breakIndex(t *testing.T, dir string) {
	t.Helper()
	writeFile(t, index(t, dir), "no index")
}

// TestEdge_CommitMergesTheWork checks the way of a task's edits into main: one
// commit with the agent's message, rebased onto what was committed meanwhile.
// The hashes and the commit are stored, and the worktree and its branch go.
func TestEdge_CommitMergesTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("sum: add the operand")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "work.txt"), "edit")
	commit(t, repo, "other.txt", "meanwhile")
	base := testrepo.Tip(t, repo, "main")

	if got := b.land(task); got.Status != store.TaskStatusDone || got.Landing != nil {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
	head := testrepo.Tip(t, repo, "main")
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
	if saved, err := b.store.GetTaskCommits(task.ID); err != nil || len(saved) != 1 || saved[0].Hash != head || saved[0].Subject != "sum: add the operand" || !strings.Contains(saved[0].Patch, "+edit") {
		t.Errorf("stored commits = %+v, %v, want the one with its patch", saved, err)
	}
	if exists(wt) || git(t, repo, "branch", "--list", task.BranchName) != "" {
		t.Error("the worktree or its branch is still there")
	}
}

// TestEdge_TheMessageSaysWhatWasDone checks a task whose agent did something
// else than the prompt asks, as after a reply: who writes the message of the
// commit reads what the agent reported.
func TestEdge_TheMessageSaysWhatWasDone(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{{Match: commitPrompt, Replies: []reply{says("slug: at most 90 letters")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "work.txt"), "edit")
	if err := b.store.SetResult(t.Context(), task.ID, "The limit is 90 letters now, as you asked in your reply."); err != nil {
		t.Fatal(err)
	}
	wantDone(t, b.land(task))
	if l := b.launches(); len(l) != 1 || !strings.Contains(l[0].Input, commitPrompt) || !strings.Contains(l[0].Input, "The limit is 90 letters now") {
		t.Errorf("launches = %+v, want the message asked for with the agent's report", l)
	}
}

// TestEdge_TheSubjectOfACommitIsItsFirstLine checks a message whose agent has
// left out the empty line after the subject.
func TestEdge_TheSubjectOfACommitIsItsFirstLine(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("sum: add the operand\nIt was left out,\nso the sum was too small.")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "work.txt"), "edit")
	if got := b.land(task); got.Status != store.TaskStatusDone {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
	if subject, body := git(t, repo, "log", "-1", "--format=%s", "main"), git(t, repo, "log", "-1", "--format=%b", "main"); subject != "sum: add the operand" || body != "It was left out,\nso the sum was too small." {
		t.Errorf("the commit has the subject %q and the body %q", subject, body)
	}
}

// TestEdge_CommitWithoutChanges checks a task that changed nothing: main stays,
// and the commit the work was compared with is stored.
func TestEdge_CommitWithoutChanges(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	before := testrepo.Tip(t, repo, "main")
	if got := b.land(task); got.Status != store.TaskStatusDone {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
	if got := testrepo.Tip(t, repo, "main"); got != before {
		t.Errorf("main moved from %s to %s", before, got)
	}
	if got := b.task(task).BaseCommitHashes[repo]; got != before {
		t.Errorf("stored base = %q, want %s", got, before)
	}
}

// TestEdge_CommitOfASubmoduleThatIsLeftOut checks a repository whose settings leave a submodule out of
// what git shows. The commit that the agent has moved it to is a part of the work.
func TestEdge_CommitOfASubmoduleThatIsLeftOut(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	git(t, repo, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", filepath.ToSlash(runner.NewRepo(t)), "module")
	git(t, repo, "config", "-f", ".gitmodules", "submodule.module.ignore", "all")
	git(t, repo, "commit", "-q", "-a", "-m", "a module")
	b := newBench(t, []string{repo}, []rule{{Match: commitPrompt, Replies: []reply{says("move the module")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	git(t, wt, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init")
	module := filepath.Join(wt, "module")
	git(t, module, "-c", "user.name=Agent", "-c", "user.email=agent@example.com", "commit", "-q", "--allow-empty", "-m", "moved")
	moved := testrepo.Tip(t, module, "HEAD")
	wantDone(t, b.land(task))
	if got := git(t, repo, "rev-parse", "main:module"); got != moved {
		t.Errorf("the module is at %s, want %s", got, moved)
	}
}

// TestEdge_CommitIntoAFolder checks a workspace that is no repository: the
// edits, a new and a deleted file, reach the folder, which stays a plain one.
func TestEdge_CommitIntoAFolder(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeFile(t, filepath.Join(ws, "kept.txt"), "kept")
	b := newBench(t, []string{ws}, []rule{{Match: commitPrompt, Replies: []reply{says("add work")}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(wt, "sub", "work.txt"), "edit")
	if got := b.land(task); got.Status != store.TaskStatusDone {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
	if got := readFile(filepath.Join(ws, "sub", "work.txt")); got != "edit" || readFile(filepath.Join(ws, "kept.txt")) != "kept" || exists(filepath.Join(ws, ".git")) {
		t.Errorf("the folder holds %q, a repository: %v", got, exists(filepath.Join(ws, ".git")))
	}
	if got := b.task(task).SnapshotDiffs[ws]; !strings.Contains(got, "+edit") {
		t.Errorf("stored diff = %q, want the edit", got)
	}
}

// TestEdge_TheConflictPromptNamesTheSides checks what the agent is told about
// the markers of a conflict against those that git writes during a rebase, where
// HEAD is the branch that the task is put on.
func TestEdge_TheConflictPromptNamesTheSides(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{{Match: oversightPrompt, Replies: []reply{oversightReply}}, {Match: conflictPrompt, Replies: []reply{{
		Git: [][]string{{"rebase", "-X", "theirs", "main"}}, Stdout: says("resolved").Stdout,
	}}}})
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	_ = exec.Command("git", "-C", wt, "rebase", testrepo.Tip(t, repo, "main")).Run() // stops at the conflict
	markers := readFile(filepath.Join(wt, "README.md"))
	git(t, wt, "rebase", "--abort")
	if !strings.HasPrefix(markers, "<<<<<<< HEAD\nmain side\n=======\ntask side\n>>>>>>> ") {
		t.Fatalf("git writes %q, so the test is wrong", markers)
	}
	if got := b.land(task); got.Status != store.TaskStatusDone {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
	prompt := strings.Join(b.taskLaunches()[0].Args, " ")
	upstream := strings.Index(prompt, "<<<<<<< HEAD to ======= is what 'main' has")
	own := strings.Index(prompt, "======= to >>>>>>> is what your branch changed")
	if upstream < 0 || own < upstream {
		t.Errorf("the agent was told %q, want HEAD as the side of main", prompt)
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
	b.SyncWorktreesBackground(task.ID, store.TaskStatusWaiting, func() { done++ })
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

// TestEdge_SyncHandsAConflictToTheAgent checks that a conflict becomes a message
// for the task's own agent, in its conversation, and that the worktree is on its
// branch with all of its commits.
func TestEdge_SyncHandsAConflictToTheAgent(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(says("merged by hand")))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "README.md", "task side\n")
	commit(t, repo, "README.md", "main side\n")
	if err := errors.Join(
		b.store.UpdateTaskResult(t.Context(), task.ID, "changed it", "s0", "end_turn", 0),
		b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress),
	); err != nil {
		t.Fatal(err)
	}
	b.SyncWorktreesBackground(task.ID, store.TaskStatusWaiting)
	b.settle()
	got := b.task(task)
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "merged by hand" {
		t.Errorf("status %s, result %q, want the agent's turn", got.Status, text(got.Result))
	}
	if told := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(told, conflictPrompt) || !strings.Contains(told, "README.md") || !strings.Contains(told, "--resume s0") {
		t.Errorf("the agent was told %q, want the conflict in its conversation", told)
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
	commit(t, behind, "other.txt", "meanwhile")
	lose(t, task.WorktreePaths[gone])
	writeFile(t, filepath.Join(task.WorktreePaths[broken], ".git"), "no link") // which is repaired

	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	if got := b.task(task).Status; got != store.TaskStatusWaiting {
		t.Errorf("status = %s, want waiting", got)
	}
	notes := strings.Split(strings.TrimSpace(b.events(task, store.EventTypeSystem)), "\n")
	wants := []string{
		"Synced behind with main (1 commit).", "current was already up to date with main.",
		"broken was already up to date with main.", "gone was not synced: its working copy no longer exists.",
		"plainfolder was not synced: it is not a git repository.",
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
	b := newBench(t, []string{second, first}, taskRules(says("merged by hand")))
	task, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	commit(t, task.WorktreePaths[first], "README.md", "task side\n")
	commit(t, first, "README.md", "main side\n")
	commit(t, second, "other.txt", "meanwhile")
	b.SyncWorktreesBackground(task.ID, store.TaskStatusWaiting)
	b.settle()
	if got := b.events(task, store.EventTypeSystem); !strings.Contains(got, "b-second was not synced, because the sync stopped at another repository. Sync again") {
		t.Errorf("the timeline does not name the repository that is left:\n%s", got)
	}
}

// TestEdge_SyncOfACancelledTask checks that a task cancelled while its agent
// resolves a conflict gets no other turn, and stays cancelled. The agent ends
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
			b.SyncWorktreesBackground(task.ID, store.TaskStatusWaiting)
			runner.WaitUntil(t, "the agent runs", func() bool { return len(b.launches()) == 1 })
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
			if got := b.task(task); got.Status != store.TaskStatusCancelled || len(b.taskLaunches()) != 1 {
				t.Errorf("status %s after %d turns, want cancelled after one", got.Status, len(b.taskLaunches()))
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
	refuseCommits(t, wt)
	changes, stop := b.store.Subscribe()
	defer stop()
	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	for {
		select {
		case d := <-changes:
			got := d.Value.Task
			if got.Status != store.TaskStatusFailed {
				continue
			}
			if got.FailureCategory != store.FailureCategorySyncError || !strings.Contains(text(got.Result), "no-such-program") {
				t.Errorf("failed with category %q and result %q, want a sync error that names the program", got.FailureCategory, text(got.Result))
			}
			if events := b.events(task, store.EventTypeError); text(got.StopReason) != "sync_failed" || !strings.Contains(events, "no-such-program") {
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
// their worktree, their branch and the work on it, and the person is told which
// repository it is. Accepted again, the work lands once the cause is gone.
func TestEdge_CommitOfSeveralRepositoriesIsAllOrNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		breakIt, mend func(t *testing.T, repo, wt string)
		says          string
	}{
		{"commit refused", func(t *testing.T, _, wt string) { refuseCommits(t, wt) },
			func(t *testing.T, _, wt string) { git(t, wt, "config", "commit.gpgsign", "false") }, "no-such-program"},
		{"not staged", func(t *testing.T, _, wt string) { breakIndex(t, wt) },
			func(t *testing.T, _, wt string) { remove(t, index(t, wt)); git(t, wt, "reset", "-q") }, "index file"},
		{"changes in the way", func(t *testing.T, repo, _ string) { writeFile(t, filepath.Join(repo, "work.txt"), "mine") },
			func(t *testing.T, repo, _ string) { remove(t, filepath.Join(repo, "work.txt")) }, "work.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			good, bad := runner.NewRepo(t), runner.NewRepo(t)
			b := newBench(t, []string{good, bad}, []rule{{Match: commitPrompt, Replies: []reply{says("add work"), says("add work")}}})
			task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
			for repo, wt := range task.WorktreePaths {
				writeFile(t, filepath.Join(wt, "work.txt"), "edit of "+repo)
			}
			tc.breakIt(t, bad, task.WorktreePaths[bad])

			got := b.land(task)
			if got.Status != store.TaskStatusWaiting || got.Landing == nil || got.Landing.Stop == nil {
				t.Fatalf("status %s with landing %+v, want the task waiting with a reason", got.Status, got.Landing)
			}
			if told := b.events(task, store.EventTypeError); !strings.Contains(told, filepath.Base(bad)) || !strings.Contains(told, tc.says) {
				t.Errorf("error events = %s, want the repository and %q", told, tc.says)
			}
			if !exists(filepath.Join(task.WorktreePaths[good], "work.txt")) {
				t.Error("the worktree of the other repository is gone")
			}
			for _, repo := range []string{good, bad} {
				if git(t, task.WorktreePaths[repo], "branch", "--show-current") != task.BranchName {
					t.Errorf("the branch in the copy of %s is gone", repo)
				}
			}
			if exists(filepath.Join(good, "work.txt")) {
				t.Error("the other repository was merged alone")
			}

			tc.mend(t, bad, task.WorktreePaths[bad])
			if got = b.land(got); got.Status != store.TaskStatusDone {
				t.Fatalf("accepted again: status %s with landing %+v", got.Status, got.Landing)
			}
			for _, repo := range []string{good, bad} {
				if got := readFile(filepath.Join(repo, "work.txt")); got != "edit of "+repo {
					t.Errorf("%s holds %q, want its own work", repo, got)
				}
				if head := testrepo.Tip(t, repo, "main"); got.CommitHashes[repo] != head || got.BaseCommitHashes[repo] == head {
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
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		writeFile(t, filepath.Join(wt, name), "rules")
	}
	if got := b.land(task); got.Status != store.TaskStatusDone {
		t.Fatalf("status %s with landing %+v, want done", got.Status, got.Landing)
	}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		if got := readFile(filepath.Join(repo, name)); got != "rules" {
			t.Errorf("%s = %q, want what the task wrote", name, got)
		}
	}
}

// TestEdge_CommitOfAnotherCheckout checks a worktree that the agent did not
// leave on the task's branch. Commits on top of the branch are merged, wherever
// they are. When the branch holds others, the agent is asked to bring both together.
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
			b := newBench(t, []string{repo}, taskRules(reply{
				Git:    [][]string{{"-c", "alias.join=!branch=$(git for-each-ref --format='%(refname:short)' 'refs/heads/task/*') && git rebase $branch && git checkout -B $branch", "join"}},
				Stdout: says("both together").Stdout,
			}))
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			leave(t, wt)
			commit(t, wt, "work.txt", "edit")
			commit(t, repo, "other.txt", "meanwhile")
			got := b.land(task)
			if got.Status != store.TaskStatusDone || readFile(filepath.Join(repo, "work.txt")) != "edit" {
				t.Errorf("status %s with landing %+v and work.txt = %q, want the work merged", got.Status, got.Landing, readFile(filepath.Join(repo, "work.txt")))
			}
			if both := name == "work on both of them"; exists(filepath.Join(repo, "first.txt")) != both || len(b.taskLaunches()) != map[bool]int{true: 1}[both] {
				t.Errorf("first.txt there: %v after %d turns", exists(filepath.Join(repo, "first.txt")), len(b.taskLaunches()))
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
	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	if got := b.task(task).Status; got != store.TaskStatusCancelled || exists(filepath.Join(wt, "other.txt")) {
		t.Errorf("status %s, synced %v, want it cancelled and untouched", got, exists(filepath.Join(wt, "other.txt")))
	}
}
