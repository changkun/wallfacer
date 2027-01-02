// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// addWork is a task that waits, with one commit that writes a file.
func (b *bench) addWork(name, content string) *store.Task {
	b.t.Helper()
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(b.t, wt, name, content)
	b.showChecked(task)
	return task
}

// wantBoth checks what the remote has, and that this computer has the same.
func wantBoth(t *testing.T, origin, repo string, subjects ...string) {
	t.Helper()
	want := "start," + strings.Join(subjects, ",")
	if got := strings.Join(history(t, origin, "main"), ","); got != want {
		t.Errorf("the remote has %s, want %s", got, want)
	}
	if here, there := testrepo.Tip(t, repo, "main"), testrepo.Tip(t, origin, "main"); here != there {
		t.Errorf("this computer has %v", history(t, repo, "main"))
	}
}

// TestPublish_Pushes checks work that lands on the remote: on top of what others
// have pushed, together with what the person had not pushed yet. A repository that
// has no remote gets its part on this computer.
func TestPublish_Pushes(t *testing.T) {
	t.Parallel()
	repo, alone := runner.NewRepo(t), runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo, alone)
	task := b.addWork("work.txt", "edit")
	commit(t, task.WorktreePaths[alone], "alone.txt", "edit")
	other := clone(t, origin)
	commit(t, other, "theirs.txt", "meanwhile")
	git(t, other, "push", "-q")
	got := b.land(task)
	wantDone(t, got)
	wantBoth(t, origin, repo, "change theirs.txt", "change work.txt")
	if tip := testrepo.Tip(t, origin, "main"); got.CommitHashes[repo] != tip || got.BaseCommitHashes[repo] != git(t, origin, "rev-parse", "main~1") {
		t.Errorf("on record are %s and %s, want %s and the one before", got.BaseCommitHashes[repo], got.CommitHashes[repo], tip)
	}
	if on := strings.Join(history(t, alone, "main"), ","); on != "start,change alone.txt" {
		t.Errorf("the repository without a remote has %s", on)
	}
	if notes := b.events(task, store.EventTypeSystem); !strings.Contains(notes, "Pushed to main of "+filepath.Base(repo)) {
		t.Errorf("the timeline does not say that it was pushed:\n%s", notes)
	}

	commit(t, repo, "mine.txt", "not pushed yet")
	wantDone(t, b.land(b.addWork("more.txt", "edit")))
	wantBoth(t, origin, repo, "change theirs.txt", "change work.txt", "change mine.txt", "change more.txt")
}

// TestPublish_ThePersonsFolder checks that work gets to the remote while the
// person has changes in the same files. Their folder stays as it is.
func TestPublish_ThePersonsFolder(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	task := b.addWork("README.md", "task side\n")
	writeFile(t, filepath.Join(repo, "README.md"), "my side \r\n\x00")
	before := testrepo.Tip(t, repo, "main")
	wantDone(t, b.land(task))
	if got := strings.Join(history(t, origin, "main"), ","); got != "start,change README.md" {
		t.Errorf("the remote has %s", got)
	}
	if readFile(filepath.Join(repo, "README.md")) != "my side \r\n\x00" || testrepo.Tip(t, repo, "main") != before || git(t, repo, "stash", "list") != "" {
		t.Error("the folder of the person is not as it was")
	}
	if notes := b.events(task, store.EventTypeSystem); !strings.Contains(notes, "was not updated because of your uncommitted changes in `README.md`") {
		t.Errorf("the timeline does not say what became of the branch here:\n%s", notes)
	}
}

// TestPublish_TheRemoteMoves has somebody push between the fetch and the push of
// the server, as often as they like.
func TestPublish_TheRemoteMoves(t *testing.T) {
	t.Parallel()
	for name, times := range map[string]string{"once": "1", "always": "9"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			origin := testrepo.Publish(t, repo)
			other := filepath.ToSlash(clone(t, origin))
			// The check runs in between, and again because there are other files each time.
			check := testrepo.Command(t, repo, `cd '`+other+`' && [ $(git rev-list --count HEAD) -gt `+times+` ] || { git rev-list --count HEAD > theirs.txt && git add theirs.txt && git commit -q -m theirs && git push -q; }`)
			b := ships(t, push, nil, repo).checked(check)
			got := b.land(b.addWork("work.txt", "edit"))
			if name == "once" {
				wantDone(t, got)
				wantBoth(t, origin, repo, "theirs", "change work.txt")
				return
			}
			wantStop(t, got, store.ProblemOther, "changed 3 times during the merge")
			if on := strings.Join(history(t, origin, "main"), ","); on != "start,theirs,theirs,theirs" {
				t.Errorf("the remote has %s", on)
			}
		})
	}
}

// TestPublish_TwoServers lands the work of two servers on one remote at the same
// time. All of it is there once and in one line.
func TestPublish_TwoServers(t *testing.T) {
	t.Parallel()
	first := runner.NewRepo(t)
	origin := testrepo.Publish(t, first)
	second := clone(t, origin)
	servers := []*bench{ships(t, push, nil, first), ships(t, push, nil, second)}
	const each = 2 // no server can be faster than the other more often than it may try
	var tasks [2][]*store.Task
	for i, b := range servers {
		for n := range each {
			tasks[i] = append(tasks[i], b.addWork("work-"+string(rune('a'+2*i+n))+".txt", "edit"))
		}
	}
	for i, b := range servers {
		for _, task := range tasks[i] {
			b.accept(task)
		}
	}
	for i, b := range servers {
		b.settle()
		for _, task := range tasks[i] {
			wantDone(t, b.task(task))
		}
	}
	linear(t, origin, "main")
	got := strings.Join(history(t, origin, "main"), ",")
	for _, letter := range []string{"a", "b", "c", "d"} {
		if strings.Count(got, "change work-"+letter+".txt") != 1 {
			t.Errorf("the remote has %s, want the work %s once", got, letter)
		}
	}
}

// TestPublish_BothSidesHaveCommits checks a branch that has commits of its own on
// this computer and on the remote: nobody lands, all keep their places, and the
// person says what becomes of their commits or brings the sides together by hand.
func TestPublish_BothSidesHaveCommits(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(t *testing.T, b *bench, repo string){
		"in the console": func(t *testing.T, b *bench, repo string) {
			if _, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo}); err != nil {
				t.Fatal(err)
			}
		},
		"by hand": func(t *testing.T, b *bench, repo string) {
			git(t, repo, "pull", "-q", "--rebase")
			if q := b.Question(t.Context(), repo); q != nil {
				t.Errorf("%+v is still asked", q)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, free := runner.NewRepo(t), runner.NewRepo(t)
			origin := testrepo.Publish(t, repo)
			b := ships(t, push, nil, repo, free)
			other := clone(t, origin)
			commit(t, other, "theirs.txt", "theirs")
			git(t, other, "push", "-q")
			commit(t, repo, "mine.txt", "mine")
			tasks := []*store.Task{b.addWork("first.txt", "edit"), b.addWork("second.txt", "edit")}
			for _, task := range tasks {
				b.accept(task)
			}
			runner.WaitUntil(t, "the line stands still", func() bool {
				line := storetest.Line(t.Context(), b.store)
				return len(line) == 4 && b.Question(t.Context(), repo) != nil && line[0].Step == "" && line[2].Step == ""
			})
			if q := b.Question(t.Context(), repo); q.Folder != repo || q.Branch != "main" || q.Here != 1 || q.Remote != 1 || q.NoAnswer != "" {
				t.Errorf("the question is %+v", q)
			}
			for _, in := range storetest.Line(t.Context(), b.store) {
				if in.Held != (in.Folder == repo) {
					t.Errorf("held is %v in %s", in.Held, in.Folder)
				}
			}
			if q := b.Question(t.Context(), free); q != nil {
				t.Errorf("the other repository has the question %+v", q)
			}
			answer(t, b, repo)
			b.settle()
			for _, task := range tasks {
				wantDone(t, b.task(task))
			}
			wantBoth(t, origin, repo, "change theirs.txt", "change mine.txt", "change first.txt", "change second.txt")
		})
	}
}

// TestPublish_TheirCommitsDoNotFit checks a person who wants their commits on top of the remote
// where git cannot do it alone: a task gets them, and nothing is changed until it lands.
func TestPublish_TheirCommitsDoNotFit(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	other := clone(t, origin)
	commit(t, other, "README.md", "theirs\n")
	git(t, other, "push", "-q")
	commit(t, repo, "README.md", "mine\n")
	b.accept(b.addWork("work.txt", "edit"))
	runner.WaitUntil(t, "the line stands still", func() bool { return b.Question(t.Context(), repo) != nil })
	before := testrepo.Tip(t, repo, "main")
	var got runner.SyncWork
	done, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo, Begin: func(_ context.Context, conflict runner.SyncWork) error {
		got = conflict
		return nil
	}})
	if err != nil || done.Task != got.ID || got.Syncs.Commit != before || got.Syncs.Remote() != "origin/main" || got.Syncs.Branch != "main" {
		t.Errorf("settled %+v, %v with the task %+v", done, err, got)
	}
	if testrepo.Tip(t, repo, "main") != before || git(t, repo, "status", "--porcelain") != "" || b.Question(t.Context(), repo) == nil {
		t.Error("the branch is not as it was, or nobody asks any more")
	}
}

// TestPublish_TheRemoteDoesNotAnswer checks that work keeps its place while the
// remote cannot be reached.
func TestPublish_TheRemoteDoesNotAnswer(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	task := b.addWork("work.txt", "edit")
	move(t, origin, origin+".away")
	b.accept(task)
	runner.WaitUntil(t, "the line stands still", func() bool { return b.Question(t.Context(), repo) != nil })
	if q := b.Question(t.Context(), repo); q.NoAnswer == "" || b.task(task).Status != store.TaskStatusCommitting {
		t.Errorf("the question is %+v and the task %s, want what git said and its place kept", q, b.task(task).Status)
	}
	move(t, origin+".away", origin)
	if _, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo}); err != nil {
		t.Fatal(err)
	}
	b.settle()
	wantDone(t, b.task(task))
	wantBoth(t, origin, repo, "change work.txt")
}

// TestPublish_ARuleOfTheRemote checks work for two repositories of which one does
// not take the push. The other has its part. Accepted again, the rest lands, and
// the commits of both are on record.
func TestPublish_ARuleOfTheRemote(t *testing.T) {
	t.Parallel()
	repos := map[string]string{}
	open, closed := runner.NewRepo(t), runner.NewRepo(t)
	if open > closed { // the parts land in this order
		open, closed = closed, open
	}
	repos[open], repos[closed] = testrepo.Publish(t, open), testrepo.Publish(t, closed)
	allow := inHook(t, repos[closed], "pre-receive", "echo 'main is protected' >&2; exit 1")
	b := ships(t, push, nil, open, closed)
	task := b.addWork("work.txt", "edit")
	commit(t, task.WorktreePaths[closed], "work.txt", "edit")
	got := b.land(task)
	wantStop(t, got, store.ProblemRefused, "main is protected")
	if strings.Contains(got.Landing.Stop.Text, "pull requests") {
		t.Errorf("a remote that has none is said to take pull requests: %s", got.Landing.Stop.Text)
	}
	wantBoth(t, repos[open], open, "change work.txt")
	if n := git(t, repos[closed], "rev-list", "--count", "main"); n != "1" {
		t.Errorf("the closed remote has %s commits", n)
	}
	allow()
	got = b.land(got)
	wantDone(t, got)
	for repo, origin := range repos {
		wantBoth(t, origin, repo, "change work.txt")
		if tip := testrepo.Tip(t, origin, "main"); got.CommitHashes[repo] != tip || got.BaseCommitHashes[repo] != git(t, origin, "rev-parse", "main~1") {
			t.Errorf("on record are %q and %q, want %s and the one before", got.BaseCommitHashes[repo], got.CommitHashes[repo], tip)
		}
	}
}

// TestPublish_OnThisComputerOnly lands on this computer while the remote has other
// commits. They are the person's to bring together, and nothing is pushed.
func TestPublish_OnThisComputerOnly(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	other := clone(t, origin)
	commit(t, other, "theirs.txt", "theirs")
	git(t, other, "push", "-q")
	b := ships(t, shipchoice.Shipping{Land: shipchoice.LandHere}, nil, repo)
	task := b.addWork("work.txt", "edit")
	git(t, repo, "fetch", "-q")
	wantDone(t, b.land(task))
	if here, there := strings.Join(history(t, repo, "main"), ","), strings.Join(history(t, origin, "main"), ","); here != "start,change work.txt" || there != "start,change theirs.txt" {
		t.Errorf("this computer has %s and the remote %s", here, there)
	}
}

// TestSync_BringsTheRemote checks that a task is synced with what its work will
// land on: the remote, when others get it from there.
func TestSync_BringsTheRemote(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := ships(t, push, nil, repo)
	task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
	other := clone(t, origin)
	commit(t, other, "theirs.txt", "theirs")
	git(t, other, "push", "-q")
	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	if !exists(filepath.Join(wt, "theirs.txt")) || exists(filepath.Join(repo, "theirs.txt")) {
		t.Error("the working copy of the task does not have the commit of the remote, or the person's has it")
	}

	move(t, origin, origin+".away")
	if err := b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	if notes := b.events(task, store.EventTypeSystem); !strings.Contains(notes, "could not be fetched from its remote") {
		t.Errorf("the timeline does not say that the remote did not answer:\n%s", notes)
	}
}

// inHook makes git run a command when it comes to a point in a repository.
func inHook(t *testing.T, repo, name, command string) (remove func()) {
	t.Helper()
	path := filepath.Join(git(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"), "hooks", name)
	writeFile(t, path, "#!/bin/sh\n"+command+"\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}
