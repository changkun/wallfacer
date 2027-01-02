// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// remoteHas has somebody else push a file to the remote.
func remoteHas(t *testing.T, origin, name, content string) {
	t.Helper()
	other := clone(t, origin)
	commit(t, other, name, content)
	git(t, other, "push", "-q", "origin", "HEAD")
}

// inConflict returns a repository and its remote that have both changed README.md. The branch
// here has another commit without a conflict on top.
func inConflict(t *testing.T) (repo, origin string) {
	t.Helper()
	repo = namedRepo(t, "shop")
	origin = testrepo.Publish(t, repo)
	remoteHas(t, origin, "README.md", "of others\n")
	commit(t, repo, "README.md", "mine\n")
	commit(t, repo, "more.txt", "mine\n")
	return repo, origin
}

// syncs brings the branch of a repository and its remote together and pushes, as one press of the
// person does.
func (b *bench) syncs(repo string, changes ...func(*runner.BranchSync)) (runner.Synced, error) {
	b.t.Helper()
	s := runner.BranchSync{Folder: repo, Push: true}
	s.Begin = func(ctx context.Context, conflict runner.SyncWork) error {
		_, err := b.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{ID: conflict.ID, Prompt: "sync", Work: conflict.Work, Syncs: &conflict.Syncs})
		if err == nil {
			err = b.store.AcceptUnstarted(ctx, conflict.ID, store.TriggerUser)
		}
		b.Land(conflict.ID)
		return err
	}
	for _, change := range changes {
		change(&s)
	}
	return b.SyncBranch(b.t.Context(), s)
}

// resolves is syncs for a branch in conflict. It returns the task when nothing runs any more.
func (b *bench) resolves(repo string, changes ...func(*runner.BranchSync)) *store.Task {
	b.t.Helper()
	done, err := b.syncs(repo, changes...)
	if err != nil || done.Task == uuid.Nil || done.Got != 0 {
		b.t.Fatalf("synced %+v, %v, want a task", done, err)
	}
	b.settle()
	return b.task(&store.Task{ID: done.Task})
}

// resolving is an agent that keeps the text of this computer, and does more after that.
func resolving(answer string, more ...[]string) []rule {
	rep := says(answer)
	rep.Git = append([][]string{{"rebase", "-q", "-X", "theirs", "origin/main"}}, more...)
	return []rule{{Match: conflictPrompt, Replies: []reply{rep}}}
}

// alias is a command of a shell for an agent, which runs only git.
func alias(script string) []string { return []string{"-c", "alias.x=!" + script, "x"} }

var amend = []string{"commit", "-q", "--amend", "--no-edit"}

func (b *bench) wantCopies(n int) {
	b.t.Helper()
	copies, err := filepath.Glob(filepath.Join(b.cfg.WorktreesDir, "*", "*", ".git"))
	if err != nil || len(copies) != n {
		b.t.Errorf("there are the copies %v, want %d (%v)", copies, n, err)
	}
}

// TestSyncBranch_GitAlone has no agent run while nothing is in conflict.
func TestSyncBranch_GitAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		there, here bool // who has a commit that the other lacks
		got         int
		after       string
	}{
		"nothing is new":          {after: "start"},
		"the remote has a commit": {there: true, got: 1, after: "start,change theirs.txt"},
		"the branch has a commit": {here: true, after: "start,change mine.txt"},
		"both have one":           {there: true, here: true, got: 1, after: "start,change theirs.txt,change mine.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			origin := testrepo.Publish(t, repo)
			if c.there {
				remoteHas(t, origin, "theirs.txt", "theirs\n")
			}
			if c.here {
				commit(t, repo, "mine.txt", "mine\n")
			}
			writeFile(t, filepath.Join(repo, "draft.txt"), "not committed\n")
			b := newBench(t, []string{repo}, nil)
			done, err := b.syncs(repo)
			if err != nil || done.Got != c.got || done.Kept != 0 || done.Task != uuid.Nil {
				t.Errorf("synced %+v, %v, want %d commits from the remote", done, err, c.got)
			}
			if got := strings.Join(history(t, origin, "main"), ","); got != c.after {
				t.Errorf("the remote has %s, want %s", got, c.after)
			}
			if here, there := testrepo.Tip(t, repo, "main"), testrepo.Tip(t, origin, "main"); here != there {
				t.Errorf("this computer has %v", history(t, repo, "main"))
			}
			if got := git(t, repo, "status", "--porcelain"); got != "?? draft.txt" {
				t.Errorf("the folder has the changes %q, want those of the person", got)
			}
		})
	}
}

// TestSyncBranch_WithoutAPush keeps the commits on this computer, and counts them.
func TestSyncBranch_WithoutAPush(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	remoteHas(t, origin, "theirs.txt", "theirs\n")
	commit(t, repo, "mine.txt", "mine\n")
	b := newBench(t, []string{repo}, nil)
	done, err := b.syncs(repo, func(s *runner.BranchSync) { s.Push = false })
	if err != nil || done.Got != 1 || done.Kept != 1 {
		t.Errorf("synced %+v, %v, want one commit each way", done, err)
	}
	if got := strings.Join(history(t, origin, "main"), ","); got != "start,change theirs.txt" {
		t.Errorf("the remote has %s", got)
	}
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change theirs.txt,change mine.txt" {
		t.Errorf("this computer has %s", got)
	}
}

// TestSyncBranch_OntoAnotherBranch puts the commits of a branch on the main branch of the remote.
func TestSyncBranch_OntoAnotherBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	git(t, repo, "switch", "-q", "-c", "topic")
	commit(t, repo, "mine.txt", "mine\n")
	remoteHas(t, origin, "theirs.txt", "theirs\n")
	b := newBench(t, []string{repo}, nil)
	if _, err := b.syncs(repo); !errors.Is(err, place.ErrFollowsNone) {
		t.Errorf("a branch that follows none is answered with %v", err)
	}
	done, err := b.syncs(repo, func(s *runner.BranchSync) { s.OnMain, s.Push = true, false })
	if err != nil || done.Got != 1 {
		t.Errorf("synced %+v, %v", done, err)
	}
	if got := strings.Join(history(t, repo, "topic"), ","); got != "start,change theirs.txt,change mine.txt" {
		t.Errorf("the branch has %s", got)
	}
}

// TestSyncBranch_AnAgentResolvesAConflict in a task, which is merged and pushed by itself.
func TestSyncBranch_AnAgentResolvesAConflict(t *testing.T) {
	t.Parallel()
	repo, origin := inConflict(t)
	b := newBench(t, []string{repo}, resolving("I kept both."))
	task := b.resolves(repo)
	wantDone(t, task)
	wantBoth(t, origin, repo, "change README.md", "change README.md", "change more.txt")
	if got := readFile(filepath.Join(repo, "README.md")); got != "mine\n" {
		t.Errorf("README.md is %q, want what the agent made", got)
	}
	if got := git(t, repo, "status", "--porcelain"); got != "" {
		t.Errorf("the folder has the changes %q", got)
	}
	ran := b.launchedWith(conflictPrompt)
	if len(ran) != 1 || !strings.Contains(ran[0], "'origin/main'") {
		t.Errorf("the agent was told %q, want the branch of the remote", ran)
	}
	if b.Syncing(t.Context(), repo) {
		t.Error("the repository is still syncing")
	}
}

// TestSyncBranch_AConflictWithoutAPush has the task land on this computer alone. The branch has its own
// commits in another form then, and a draft of the person that is not in the way stays.
func TestSyncBranch_AConflictWithoutAPush(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	remoteHas(t, origin, "a.txt", "theirs\n")
	commit(t, repo, "a.txt", "mine\n")
	writeFile(t, filepath.Join(repo, "draft.txt"), "not committed\n")
	b := newBench(t, []string{repo}, resolving("Both are in."))
	wantDone(t, b.resolves(repo, func(s *runner.BranchSync) { s.Push = false }))
	if got := strings.Join(history(t, repo, "main"), ","); got != "start,change a.txt,change a.txt" {
		t.Errorf("this computer has %s", got)
	}
	if got := git(t, repo, "status", "--porcelain"); got != "?? draft.txt" {
		t.Errorf("the folder has the changes %q", got)
	}
	if got := len(history(t, origin, "main")); got != 2 {
		t.Errorf("the remote has %d commits, want the 2 that it had", got)
	}
}

// TestSyncBranch_NewerCommitsConflict leaves the branch as it is when the person has changed the same
// file while the agent worked, and says what to do.
func TestSyncBranch_NewerCommitsConflict(t *testing.T) {
	t.Parallel()
	repo, _ := inConflict(t)
	rules := resolving("done", alias("echo both > README.md"), []string{"add", "."}, amend)
	rules[0].Replies[0].Hold = true
	b := newBench(t, []string{repo}, rules)
	first, err := b.syncs(repo, func(s *runner.BranchSync) { s.Push = false })
	if err != nil {
		t.Fatal(err)
	}
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	commit(t, repo, "README.md", "mine once more\n")
	here := testrepo.Tip(t, repo, "main")
	b.release()
	b.settle()
	wantStop(t, b.task(&store.Task{ID: first.Task}), store.ProblemConflict, "newer commits that conflict with this work")
	if testrepo.Tip(t, repo, "main") != here || readFile(filepath.Join(repo, "README.md")) != "mine once more\n" {
		t.Error("the branch was changed")
	}
}

// TestSyncBranch_APersonLooksFirst has an agent that did more than the conflict asks for. Nobody
// gets its work before the person has merged it.
func TestSyncBranch_APersonLooksFirst(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rules []rule
		why   string
	}{
		"another file":   {resolving("done", alias("echo more > more.txt"), []string{"add", "."}, amend), "The agent resolved a conflict in shop. The agent also changed files without a conflict: `more.txt`."},
		"it is not sure": {resolving("I kept yours.\n\n**REVIEW:** which text is right"), "The agent resolved a conflict in shop and says: “Which text is right.”"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, origin := inConflict(t)
			here, there := testrepo.Tip(t, repo, "main"), testrepo.Tip(t, origin, "main")
			b := newBench(t, []string{repo}, c.rules)
			task := b.resolves(repo)
			if testrepo.Tip(t, repo, "main") != here || testrepo.Tip(t, origin, "main") != there {
				t.Error("a branch was changed before the person has looked")
			}
			wantStop(t, task, store.ProblemResolved, c.why+" Review the changes, then select Merge.")
			if got := text(task.Result); strings.Contains(got, "REVIEW") {
				t.Errorf("the result is %q, want it without the question, which the person reads beside it", got)
			}
			if again := b.resolves(repo); again.ID != task.ID {
				t.Errorf("synced again it is the task %s, want the one that waits", again.ID)
			}
		})
	}
}

// TestSyncBranch_ThePersonWritesToTheTask has the agent that resolved the conflict go on, in its
// copy and with what it knows. The task is not behind the branch, which it brings up to date
// itself.
func TestSyncBranch_ThePersonWritesToTheTask(t *testing.T) {
	t.Parallel()
	repo, origin := inConflict(t)
	other := says("Now it has both.")
	other.Git = [][]string{alias("echo both > README.md"), {"commit", "-qam", "both"}}
	b := newBench(t, []string{repo}, append(resolving("I kept yours.\n\nREVIEW: Which text is right?"), rule{Match: "keep both", Replies: []reply{other}}))
	task := b.resolves(repo)
	if n, err := computer.New().Work(task).Behind(t.Context(), repo, shipchoice.LandPush); n != 0 || err != nil {
		t.Errorf("the task is %d commits behind, %v", n, err)
	}
	got := b.tell(task, "keep both")
	if told := b.launchedWith("keep both"); got.Status != store.TaskStatusWaiting || len(told) != 1 || !strings.Contains(told[0], "--resume s1") {
		t.Fatalf("status %s, told %q: %s", got.Status, told, b.events(task, store.EventTypeError))
	}
	wantDone(t, b.land(got))
	wantBoth(t, origin, repo, "change README.md", "change README.md", "change more.txt", "both")
	if got := readFile(filepath.Join(repo, "README.md")); got != "both\n" {
		t.Errorf("README.md is %q, want what the person has asked for", got)
	}
}

// TestSyncBranch_TheTaskKeepsItsCommits has a person sync the task itself, whose commits are those
// of the branch in another form. On top of the branch nothing would be left of them.
func TestSyncBranch_TheTaskKeepsItsCommits(t *testing.T) {
	t.Parallel()
	repo, _ := inConflict(t)
	b := newBench(t, []string{repo}, resolving("done\nREVIEW: Which text is right?"))
	task := b.resolves(repo, func(s *runner.BranchSync) { s.Push = false })
	made := testrepo.Tip(t, task.WorktreePaths[repo], "HEAD")
	if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	if got := b.task(task); got.Status != store.TaskStatusWaiting || testrepo.Tip(t, task.WorktreePaths[repo], "HEAD") != made {
		t.Errorf("the task is %s and has other commits: %s", got.Status, b.events(task, store.EventTypeSystem))
	}
}

// TestSyncBranch_ThePersonMergesTheTask brings the commits that came to the branch meanwhile along.
func TestSyncBranch_ThePersonMergesTheTask(t *testing.T) {
	t.Parallel()
	for name, inFolder := range map[string]bool{"merged as it is": false, "with a new commit": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, origin := inConflict(t)
			b := newBench(t, []string{repo}, resolving("done\nREVIEW: Which text is right?"))
			task := b.resolves(repo)
			want := []string{"change README.md", "change README.md", "change more.txt"}
			if inFolder {
				commit(t, repo, "later.txt", "later\n")
				want = append(want, "change later.txt")
			}
			wantDone(t, b.land(task))
			if on := strings.Join(history(t, repo, "main"), ","); on != "start,"+strings.Join(want, ",") {
				t.Errorf("the branch has %s, want %v", on, want)
			}
			if on := strings.Join(history(t, origin, "main"), ","); on != "start,change README.md,change README.md,change more.txt" {
				t.Errorf("the remote has %s, want what the person has looked at", on)
			}
			if again, err := b.syncs(repo); err != nil || again.Task != uuid.Nil {
				t.Errorf("synced again: %+v, %v", again, err)
			}
			wantBoth(t, origin, repo, want...)
		})
	}
}

// TestSyncBranch_TheCommandsBeforeMerging run on what the agent made. Nobody gets work on which one
// fails.
func TestSyncBranch_TheCommandsBeforeMerging(t *testing.T) {
	t.Parallel()
	for text, passes := range map[string]bool{"mine": true, "of others": false} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			repo, origin := inConflict(t)
			b := ships(t, push, append(resolving("done"), taskRules(says("I cannot"))...), repo)
			b.checked(testrepo.Command(t, repo, "grep -q '"+text+"' README.md"))
			before := testrepo.Tip(t, origin, "main")
			task := b.resolves(repo, func(s *runner.BranchSync) { s.Workspace = b.key() })
			if moved := testrepo.Tip(t, origin, "main") != before; moved != passes || (task.Status == store.TaskStatusDone) != passes {
				t.Errorf("the remote has the result: %v, and the task is %s", moved, task.Status)
			}
		})
	}
}

// TestSyncBranch_NothingChangesWhenItFails leaves the branch, the folder and the remote alone.
func TestSyncBranch_NothingChangesWhenItFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before  func(t *testing.T, repo, origin string)
		is      func(error) bool
		changes string
	}{
		"the remote is gone": {before: func(t *testing.T, _, origin string) { remove(t, origin) }, is: func(err error) bool {
			failed, ok := errors.AsType[*runner.SyncError](err)
			return ok && failed.Step == runner.SyncFetch
		}},
		"my change is in the way": {before: func(t *testing.T, repo, _ string) { writeFile(t, filepath.Join(repo, "README.md"), "a draft\n") }, changes: "M README.md",
			is: func(err error) bool {
				blocked, ok := errors.AsType[*place.InTheWay](err)
				return ok && strings.Join(blocked.Files, ",") == "README.md"
			}},
		"a merge is not finished": {before: func(t *testing.T, repo, _ string) {
			writeFile(t, filepath.Join(repo, ".git", "MERGE_HEAD"), testrepo.Tip(t, repo, "main")+"\n")
		}, is: func(err error) bool {
			blocked, ok := errors.AsType[*place.InTheWay](err)
			return ok && blocked.Busy
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, origin := inConflict(t)
			here := testrepo.Tip(t, repo, "main")
			c.before(t, repo, origin)
			b := newBench(t, []string{repo}, nil)
			done, err := b.syncs(repo)
			if !c.is(err) || done.Task != uuid.Nil {
				t.Errorf("synced %+v, %v", done, err)
			}
			if testrepo.Tip(t, repo, "main") != here || git(t, repo, "status", "--porcelain") != c.changes {
				t.Errorf("the branch or the folder was changed: %s", git(t, repo, "status", "--porcelain"))
			}
			b.wantCopies(0)
		})
	}
}

// TestSyncBranch_TheAgentFails leaves both branches as they are. The task begins with the same
// commits when the person has it try again, also in a new copy, and none of them is lost.
func TestSyncBranch_TheAgentFails(t *testing.T) {
	t.Parallel()
	repo, origin := inConflict(t)
	here, there := testrepo.Tip(t, repo, "main"), testrepo.Tip(t, origin, "main")
	rules := resolving("I kept both.")
	works := rules[0].Replies[0]
	rules[0].Replies = []reply{{Exit: 3, Stderr: "broken"}, works}
	b := newBench(t, []string{repo}, append(rules, rule{Match: "sync", Replies: []reply{works}}))
	task := b.resolves(repo)
	if task.Status != store.TaskStatusFailed || testrepo.Tip(t, repo, "main") != here || testrepo.Tip(t, origin, "main") != there {
		t.Fatalf("status %s, want a failure and both branches as before", task.Status)
	}
	b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	if err := b.store.ResetTaskForRetry(t.Context(), task.ID, task.Prompt, true); err != nil {
		t.Fatal(err)
	}
	if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	again := b.run(b.task(task))
	if again.WorktreePaths[repo] == "" {
		t.Fatal("the task has no copy")
	}
	wantDone(t, b.land(again))
	wantBoth(t, origin, repo, "change README.md", "change README.md", "change more.txt")
}

// TestSyncBranch_TheBranchGoesBack has the only copy of the commits in the task: its person has put the
// branch back to where the remote is, and the task begins anew. The commits are its work all the same.
func TestSyncBranch_TheBranchGoesBack(t *testing.T) {
	t.Parallel()
	repo, origin := inConflict(t)
	rules := resolving("I kept both.")
	rules[0].Replies = append([]reply{{Exit: 3, Stderr: "broken"}}, rules[0].Replies...)
	b := newBench(t, []string{repo}, append(rules, rule{Match: "sync", Replies: []reply{says("Nothing to do.")}}))
	task := b.resolves(repo)
	b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	if err := b.store.ResetTaskForRetry(t.Context(), task.ID, task.Prompt, true); err != nil {
		t.Fatal(err)
	}
	if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "reset", "-q", "--hard", "origin/main")
	wantDone(t, b.land(b.run(b.task(task))))
	wantBoth(t, origin, repo, "change README.md", "change README.md", "change more.txt")
}

// TestSyncBranch_ThePersonCancelsTheTask leaves the branch as it was, and the next sync begins anew.
func TestSyncBranch_ThePersonCancelsTheTask(t *testing.T) {
	t.Parallel()
	repo, _ := inConflict(t)
	here := testrepo.Tip(t, repo, "main")
	b := newBench(t, []string{repo}, resolving("done\nREVIEW: Which text is right?"))
	task := b.resolves(repo)
	if err := b.store.CancelTask(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	if testrepo.Tip(t, repo, "main") != here {
		t.Error("the branch was changed")
	}
	if again := b.resolves(repo); again.ID == task.ID {
		t.Error("the sync leads to the task that was cancelled")
	}
}

// TestSyncBranch_WhileAnAgentResolves lets the person work on, and leads a second sync to the same
// task. What they commit or edit meanwhile is kept.
func TestSyncBranch_WhileAnAgentResolves(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		meanwhile func(t *testing.T, repo string)
		here      string
	}{
		"nothing happens": {here: "start,change README.md,change README.md,change more.txt"},
		"a commit": {meanwhile: func(t *testing.T, repo string) { commit(t, repo, "later.txt", "later\n") },
			here: "start,change README.md,change README.md,change more.txt,change later.txt"},
		"an edit in the way": {meanwhile: func(t *testing.T, repo string) { writeFile(t, filepath.Join(repo, "README.md"), "a draft\n") },
			here: "start,change README.md,change more.txt"}, // it follows with the next sync
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, origin := inConflict(t)
			rules := resolving("done", alias("echo both > README.md"), []string{"add", "."}, amend)
			rules[0].Replies[0].Hold = true
			b := newBench(t, []string{repo}, rules)
			first, err := b.syncs(repo)
			if err != nil {
				t.Fatal(err)
			}
			runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
			if second, err := b.syncs(repo); err != nil || second.Task != first.Task {
				t.Errorf("a second sync is %+v, %v, want the task %s", second, err, first.Task)
			}
			if c.meanwhile != nil {
				c.meanwhile(t, repo)
			}
			b.release()
			b.settle()
			got := b.task(&store.Task{ID: first.Task})
			wantDone(t, got)
			if on := strings.Join(history(t, origin, "main"), ","); on != "start,change README.md,change README.md,change more.txt" {
				t.Errorf("the remote has %s", on)
			}
			if on := strings.Join(history(t, repo, "main"), ","); on != c.here {
				t.Errorf("this computer has %s, want %s", on, c.here)
			}
			if name == "an edit in the way" && readFile(filepath.Join(repo, "README.md")) != "a draft\n" {
				t.Error("the edit of the person is gone")
			}
		})
	}
}

// TestSyncBranch_TheRemoteMovesBeforeThePush gets the new commit too, and pushes again.
func TestSyncBranch_TheRemoteMovesBeforeThePush(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	other := clone(t, origin)
	commit(t, other, "theirs.txt", "theirs\n")
	commit(t, repo, "mine.txt", "mine\n")
	once := filepath.ToSlash(filepath.Join(t.TempDir(), "once"))
	inHook(t, repo, "pre-push", "test -e '"+once+"' || { touch '"+once+"'; unset GIT_DIR; git -C '"+filepath.ToSlash(other)+"' push -q; }")
	b := newBench(t, []string{repo}, nil)
	if done, err := b.syncs(repo); err != nil || done.Got != 1 {
		t.Errorf("synced %+v, %v", done, err)
	}
	wantBoth(t, origin, repo, "change theirs.txt", "change mine.txt")
}

// TestSyncBranch_TheRemoteRefuses returns the words of the remote.
func TestSyncBranch_TheRemoteRefuses(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	commit(t, repo, "mine.txt", "mine\n")
	inHook(t, origin, "pre-receive", "echo main is protected; exit 1")
	b := newBench(t, []string{repo}, nil)
	_, err := b.syncs(repo)
	if failed, ok := errors.AsType[*runner.SyncError](err); !ok || failed.Step != runner.SyncPush || !strings.Contains(err.Error(), "main is protected") {
		t.Errorf("err = %v", err)
	}
}

// TestLine_AResolvedConflictThatAPersonHasToSee is the same judgement for the work of a task: the
// agent did more than resolve, so nothing is merged before the person accepts it once more.
func TestLine_AResolvedConflictThatAPersonHasToSee(t *testing.T) {
	t.Parallel()
	for name, s := range map[string]shipchoice.Shipping{"here": here, "pushed": push} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := namedRepo(t, "shop")
			origin := testrepo.Publish(t, repo)
			rep := says("I kept the text of the task.\n\nREVIEW: Which of the two texts is right?")
			rep.Git = [][]string{{"rebase", "-q", "-X", "theirs", "main"}}
			b := ships(t, s, taskRules(rep), repo)
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			commit(t, wt, "README.md", "task side\n")
			remoteHas(t, origin, "README.md", "of others\n")
			git(t, repo, "pull", "-q", "--ff-only")

			got := b.land(task)
			wantStop(t, got, store.ProblemResolved, "The agent resolved a conflict in shop and says: “Which of the two texts is right?” Review the changes, then select Merge.")
			if text := readFile(filepath.Join(repo, "README.md")); text != "of others\n" {
				t.Errorf("README.md is %q before the person has looked", text)
			}
			wantDone(t, b.land(task))
			if text := readFile(filepath.Join(repo, "README.md")); text != "task side\n" {
				t.Errorf("README.md is %q, want the work of the task", text)
			}
		})
	}
}

// TestLine_ASyncTaskPassesTheQuestion settles a repository in which nothing lands because its
// branch and the remote have gone apart.
func TestLine_ASyncTaskPassesTheQuestion(t *testing.T) {
	t.Parallel()
	repo, origin := inConflict(t)
	b := ships(t, push, append(resolving("done\nREVIEW: Which text is right?"), taskRules()...), repo)
	task := b.addWork("work.txt", "edit")
	b.accept(task)
	runner.WaitUntil(t, "the line stands still", func() bool { return b.Question(t.Context(), repo) != nil })
	var s runner.BranchSync
	if _, err := b.syncs(repo, func(set *runner.BranchSync) { s, set.Folder = *set, t.TempDir() }); err == nil {
		t.Error("a folder without a repository is synced")
	}
	s.Workspace = b.key()
	done, err := b.Settle(t.Context(), s) // as the question on the page does
	if err != nil || done.Task == uuid.Nil {
		t.Fatalf("synced %+v, %v", done, err)
	}
	syncs := &store.Task{ID: done.Task}
	runner.WaitUntil(t, "a person has to look", func() bool { return b.task(syncs).Status == store.TaskStatusWaiting })
	wantDone(t, b.land(syncs))
	wantDone(t, b.task(task))
	wantBoth(t, origin, repo, "change README.md", "change README.md", "change more.txt", "change work.txt")
}
