// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// host has the pull requests of some folders, which come from bare repositories.
type host struct {
	t       *testing.T
	origins map[string]string // by folder, which is also the name on the host

	mu     sync.Mutex
	fail   error // what every request gets
	pulls  []*hosted
	opened []github.Proposal
}

type hosted struct {
	github.Pull
	origin string // the bare repository
}

func (h *host) RepoOf(folder string) (github.Repo, bool) {
	return github.Repo{Name: folder}, h.origins[folder] != ""
}

func (h *host) Propose(_ context.Context, repo github.Repo, p github.Proposal) (github.Pull, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail != nil {
		return github.Pull{}, h.fail
	}
	n := len(h.pulls) + 1
	pull := &hosted{
		origin: h.origins[repo.Name], ID: fmt.Sprintf("P%d", n), Number: n, URL: fmt.Sprintf("https://host/pull/%d", n), Branch: p.Branch, State: github.PullOpen,
	}
	h.pulls, h.opened = append(h.pulls, pull), append(h.opened, p)
	return h.now(pull), nil
}

func (h *host) PullOf(_ context.Context, repo github.Repo, branch string) (*github.Pull, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail != nil {
		return nil, h.fail
	}
	for _, pull := range h.pulls {
		if pull.origin == h.origins[repo.Name] && pull.Branch == branch && pull.State == github.PullOpen {
			now := h.now(pull)
			return &now, nil
		}
	}
	return nil, nil
}

func (h *host) Pull(_ context.Context, id string) (github.Pull, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail != nil {
		return github.Pull{}, h.fail
	}
	for _, pull := range h.pulls {
		if pull.ID == id {
			return h.now(pull), nil
		}
	}
	return github.Pull{}, github.ErrNotFound
}

func (h *host) now(pull *hosted) github.Pull {
	if pull.State == github.PullOpen {
		pull.Head = git(h.t, pull.origin, "rev-parse", pull.Branch)
	}
	return pull.Pull
}

// answers sets what every request gets from now on, nil for an answer.
func (h *host) answers(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fail = err
}

func (h *host) proposed() []github.Proposal {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.opened
}

// merge merges a pull request in one of the ways of a host, and removes its
// branch. It returns the last commit on main.
func (h *host) merge(number int, how string) string {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	pull := h.pulls[number-1]
	pull.Head = h.now(pull).Head
	dir := clone(h.t, pull.origin)
	switch how {
	case "squash":
		git(h.t, dir, "merge", "-q", "--squash", "origin/"+pull.Branch)
		git(h.t, dir, "commit", "-q", "-m", fmt.Sprintf("the work (#%d)", number))
	case "merge":
		git(h.t, dir, "merge", "-q", "--no-ff", "-m", fmt.Sprintf("Merge #%d", number), "origin/"+pull.Branch)
	case "rebase":
		git(h.t, dir, "cherry-pick", "--allow-empty", "main..origin/"+pull.Branch)
	}
	git(h.t, dir, "push", "-q", "origin", "main")
	git(h.t, pull.origin, "update-ref", fmt.Sprintf("refs/pull/%d/head", number), pull.Head)
	git(h.t, pull.origin, "branch", "-q", "-D", pull.Branch)
	pull.State, pull.Merged = github.PullMerged, git(h.t, dir, "rev-parse", "HEAD")
	return pull.Merged
}

func (h *host) set(number int, state github.PullState) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pulls[number-1].State = state
}

// onHost is a server whose work goes through pull requests to the remotes of the
// folders.
func onHost(t *testing.T, s shipchoice.Shipping, rules []rule, folders ...string) (*bench, *host) {
	t.Helper()
	h := &host{t: t, origins: map[string]string{}}
	for _, folder := range folders {
		h.origins[folder] = testrepo.Publish(t, folder)
	}
	return serverIn(t, shipsFrom(t, s, folders...), rules, h.serve), h
}

func (h *host) serve(c *runner.RunnerConfig) { c.Host = h }

var pull = shipchoice.Shipping{Land: shipchoice.LandPull}

// decided brings a task back into the line after its pull request has ended.
func (b *bench) decided(task *store.Task) *store.Task {
	b.t.Helper()
	if err := b.store.HostHasDecided(b.t.Context(), task.ID, "decided"); err != nil {
		b.t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	return b.task(task)
}

// wantOnHost checks that the work waits in a pull request with this number.
func wantOnHost(t *testing.T, got *store.Task, repo string, number int) {
	t.Helper()
	if got.Status != store.TaskStatusWaiting || got.Landing == nil || !got.Landing.OnHost || got.Landing.Stop != nil {
		t.Fatalf("status %s with landing %+v, want it to wait for the host", got.Status, got.Landing)
	}
	if ref := got.Pulls[repo]; ref.Number != number || !ref.IsOpen() || ref.Head == "" {
		t.Errorf("the pull request is %+v, want #%d", ref, number)
	}
}

// TestPull_HoldsUpNobody has two tasks land through pull requests. The second gets
// its own while the first waits for a review. The first is squashed into one
// commit by the host, also after a restart, and is done as that one.
func TestPull_HoldsUpNobody(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"squash", "merge", "rebase"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			h := &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo)}}
			dir := shipsFrom(t, shipchoice.Shipping{Land: shipchoice.LandPull}, repo)
			b := serverIn(t, dir, nil, h.serve).checked("git log -1")
			first, second := b.addWork("first.txt", "work"), b.addWork("second.txt", "work")
			commit(t, first.WorktreePaths[repo], "more.txt", "work")
			if err := b.store.UpdateTaskCommitMessage(t.Context(), first.ID, "Count signs\n\nThe parser needs them."); err != nil {
				t.Fatal(err)
			}
			b.accept(first)
			b.accept(second)
			b.settle()
			wantOnHost(t, b.task(first), repo, 1)
			wantOnHost(t, b.task(second), repo, 2)
			if got := h.proposed()[0]; got.Title != "Count signs" || got.Text != "The parser needs them.\n\n`git log -1` passes." || got.Onto != "main" || got.Branch != first.BranchName {
				t.Errorf("the pull request is %+v", got)
			}
			if exists(filepath.Join(repo, "first.txt")) || !exists(filepath.Join(first.WorktreePaths[repo], "first.txt")) {
				t.Error("the work is in the folder of the person, or no longer with the task")
			}

			before := testrepo.Tip(t, h.origins[repo], "main")
			merged := h.merge(1, how)
			b.Shutdown()
			b = serverIn(t, dir, nil, h.serve)
			wantOnHost(t, b.task(first), repo, 1)
			got := b.decided(first)
			wantDone(t, got)
			if got.CommitHashes[repo] != merged || got.BaseCommitHashes[repo] != before {
				t.Errorf("the work is %s..%s, want %s..%s", got.BaseCommitHashes[repo], got.CommitHashes[repo], before, merged)
			}
			if testrepo.Tip(t, repo, "main") != merged || exists(first.WorktreePaths[repo]) {
				t.Error("main has not moved forward here, or the working copy is left")
			}
			wantOnHost(t, b.task(second), repo, 2)
		})
	}
}

// TestPull_TheBranchOnlyGrows changes work that is in a pull request, in each of
// the ways in which that happens. No commit is ever taken from the branch.
func TestPull_TheBranchOnlyGrows(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		agent  []string // the git command of its turn
		others bool     // somebody has pushed to the branch as well
		want   string   // files on the branch
	}{
		"a commit more":           {agent: []string{"commit", "-q", "--allow-empty", "-m", "better"}, want: "README.md new.txt work.txt"},
		"the agent begins anew":   {agent: []string{"commit", "-q", "--amend", "-m", "all of it"}, want: "README.md new.txt work.txt"},
		"with a commit of others": {agent: []string{"commit", "-q", "--amend", "-m", "all of it"}, others: true, want: "README.md new.txt theirs.txt work.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			turn := says("changed")
			turn.Files, turn.Git = map[string]string{"new.txt": "new"}, [][]string{{"add", "-A"}, c.agent}
			b, h := onHost(t, pull, taskRules(turn), repo)
			task := b.land(b.addWork("work.txt", "work"))
			wantOnHost(t, task, repo, 1)
			had := []string{task.Pulls[repo].Head}
			if c.others {
				dir := clone(t, h.origins[repo])
				git(t, dir, "switch", "-q", task.BranchName)
				commit(t, dir, "theirs.txt", "theirs")
				git(t, dir, "push", "-q")
				had = append(had, testrepo.Tip(t, dir, "HEAD"))
			}

			got := b.tell(task, "a reviewer wants more")
			wantOnHost(t, got, repo, 1)
			tip := git(t, h.origins[repo], "rev-parse", task.BranchName)
			if tip != got.Pulls[repo].Head || len(h.proposed()) != 1 {
				t.Errorf("the branch is at %s, the task has %+v", tip, got.Pulls[repo])
			}
			for _, commit := range had {
				git(t, h.origins[repo], "merge-base", "--is-ancestor", commit, tip)
			}
			if files := strings.Join(strings.Fields(git(t, h.origins[repo], "ls-tree", "--name-only", tip)), " "); files != c.want {
				t.Errorf("the branch has %s, want %s", files, c.want)
			}
		})
	}
}

// TestPull_AnEarlierAttempt has a branch of this name on the remote with work that
// was given up, as after a fresh start. What it changes does not come back.
func TestPull_AnEarlierAttempt(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.addWork("work.txt", "second")
	other := clone(t, h.origins[repo])
	git(t, other, "switch", "-q", "-c", task.BranchName)
	commit(t, other, "work.txt", "first")
	commit(t, other, "given up.txt", "first")
	git(t, other, "push", "-q", "origin", task.BranchName)
	wantOnHost(t, b.land(task), repo, 1)
	if got := git(t, h.origins[repo], "show", "--format=%P", "--name-only", task.BranchName); !strings.Contains(got, testrepo.Tip(t, other, "HEAD")) {
		t.Errorf("the first attempt is not part of the branch any more:\n%s", got)
	}
	if diff := git(t, h.origins[repo], "diff", "main.."+task.BranchName); !strings.Contains(diff, "+second") || strings.Contains(diff, "first") || strings.Contains(diff, "given up") {
		t.Errorf("the pull request has\n%s", diff)
	}
}

// TestPull_MergedWithoutTheLastChanges has the host merge a pull request while the
// agent has something newer. The work is kept, and lands in a second one that has
// only the rest.
func TestPull_MergedWithoutTheLastChanges(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.land(b.addWork("work.txt", "one\ntwo\nthree\n"))
	h.merge(1, "squash")
	commit(t, task.WorktreePaths[repo], "work.txt", "one\ntwo, better\nthree\n")
	got := b.decided(task)
	wantStop(t, got, store.ProblemMerged, "#1")
	if ref := got.Pulls[repo]; ref.Merged == "" {
		t.Errorf("the task does not know that it was merged: %+v", ref)
	}
	got = b.land(got)
	wantOnHost(t, got, repo, 2)
	if diff := git(t, h.origins[repo], "diff", "--stat", "main.."+task.BranchName); !strings.Contains(diff, "1 file changed, 1 insertion(+), 1 deletion(-)") {
		t.Errorf("the second pull request has\n%s", diff)
	}
	h.merge(2, "squash")
	wantDone(t, b.decided(got))
	if text := readFile(filepath.Join(repo, "work.txt")); text != "one\ntwo, better\nthree\n" {
		t.Errorf("main has %q", text)
	}
}

// TestPull_CommitsOfOthers has somebody push the last commit of a pull request,
// which this computer never had, and the person commit to their own main meanwhile.
// The first is part of the work and the second is not.
func TestPull_CommitsOfOthers(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.addWork("work.txt", "work")
	commit(t, repo, "mine.txt", "not for others")
	task = b.land(task)
	wantOnHost(t, task, repo, 1)
	if git(t, h.origins[repo], "ls-tree", "--name-only", task.BranchName, "mine.txt") != "" {
		t.Error("the pull request has what the person has not pushed")
	}
	dir := clone(t, h.origins[repo])
	git(t, dir, "switch", "-q", task.BranchName)
	commit(t, dir, "theirs.txt", "theirs")
	git(t, dir, "push", "-q")
	merged := h.merge(1, "squash")
	got := b.decided(task)
	wantDone(t, got)
	if got.CommitHashes[repo] != merged || got.Pulls[repo].Head != testrepo.Tip(t, dir, "HEAD") {
		t.Errorf("the work is %s in %+v, want %s", got.CommitHashes[repo], got.Pulls[repo], merged)
	}
	if notes := b.events(task, store.EventTypeSystem); readFile(filepath.Join(repo, "mine.txt")) != "not for others" || !strings.Contains(notes, "was not updated") {
		t.Errorf("the commit of the person is gone, or nobody says that main has not moved:\n%s", notes)
	}
}

// TestPull_Closed has the person decide after a pull request was closed: they
// accept the work again for another one, or open it again on the host.
func TestPull_Closed(t *testing.T) {
	t.Parallel()
	for name, reopen := range map[string]bool{"another one": false, "the same one": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b, h := onHost(t, pull, nil, repo)
			task := b.land(b.addWork("work.txt", "work"))
			h.set(1, github.PullClosed)
			got := b.decided(task)
			wantStop(t, got, store.ProblemClosed, "#1")
			if !got.Pulls[repo].Closed {
				t.Error("the task does not know that it was closed")
			}
			want := 2
			if reopen {
				h.set(1, github.PullOpen)
				want = 1
			}
			wantOnHost(t, b.land(got), repo, want)
		})
	}
}

// TestPull_ClosedAfterAnotherChoice has work in a pull request while the workspace
// goes over to pushing. That somebody has closed the pull request is a no, so the
// work is not pushed before its person has decided.
func TestPull_ClosedAfterAnotherChoice(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.land(b.addWork("work.txt", "work"))
	b.choose(push)
	h.set(1, github.PullClosed)
	before := testrepo.Tip(t, h.origins[repo], "main")
	got := b.decided(task)
	wantStop(t, got, store.ProblemClosed, "was closed without merging. To merge the work anyway, select Retry merge.")
	if now := testrepo.Tip(t, h.origins[repo], "main"); now != before {
		t.Error("the work was pushed")
	}
	wantDone(t, b.land(got))
	if len(h.proposed()) != 1 {
		t.Error("the work is in another pull request")
	}
	if said := b.events(got, store.EventTypeSystem); strings.Contains(said, "was not merged") {
		t.Errorf("a closed pull request is called open: %s", said)
	}
}

// TestPull_LandsInAnotherWay accepts work again whose pull request is open, after
// the workspace has gone over to another way. The pull request stays, and the
// person is told.
func TestPull_LandsInAnotherWay(t *testing.T) {
	t.Parallel()
	for _, way := range []shipchoice.Land{shipchoice.LandPush, shipchoice.LandHere} {
		t.Run(string(way), func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b, h := onHost(t, pull, nil, repo)
			task := b.land(b.addWork("work.txt", "work"))
			b.choose(shipchoice.Shipping{Land: way})
			got := b.land(task)
			wantDone(t, got)
			if said := b.events(got, store.EventTypeSystem); !strings.Contains(said, "but the pull request #1 of") || len(h.proposed()) != 1 {
				t.Errorf("told %q after %d pull requests", said, len(h.proposed()))
			}
		})
	}
}

// TestPull_ARuleAgainstThePush has GitHub take no push to the branch. The person is
// told of the way that it takes.
func TestPull_ARuleAgainstThePush(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, push, nil, repo)
	inHook(t, h.origins[repo], "pre-receive", "echo 'main is protected' >&2; exit 1")
	wantStop(t, b.land(b.addWork("work.txt", "work")), store.ProblemRefused, "If it requires pull requests, choose them in the workspace settings")
}

// TestPull_MergedAfterItWasClosed opens a pull request again that the task knows
// as closed, and merges it.
func TestPull_MergedAfterItWasClosed(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.land(b.addWork("work.txt", "work"))
	h.set(1, github.PullClosed)
	got := b.decided(task)
	wantStop(t, got, store.ProblemClosed, "To merge the work anyway, select Retry.")
	h.set(1, github.PullOpen)
	merged := h.merge(1, "squash")
	got = b.decided(got)
	wantDone(t, got)
	if got.CommitHashes[repo] != merged || len(h.proposed()) != 1 {
		t.Errorf("the work is %s after %d pull requests, want %s after one", got.CommitHashes[repo], len(h.proposed()), merged)
	}
}

// TestPull_SeveralRepositories opens a pull request in each repository with a
// change. The task is done when all of them are merged.
func TestPull_SeveralRepositories(t *testing.T) {
	t.Parallel()
	one, two, same := runner.NewRepo(t), runner.NewRepo(t), runner.NewRepo(t)
	b, h := onHost(t, pull, nil, one, two, same)
	task := b.addWork("work.txt", "work")
	commit(t, task.WorktreePaths[two], "work.txt", "work")
	if testrepo.Tip(t, h.origins[same], "main") != testrepo.Tip(t, task.WorktreePaths[same], "HEAD") {
		t.Fatal("the third repository has a change")
	}
	task = b.land(task)
	if len(task.Pulls) != 2 || len(h.proposed()) != 2 {
		t.Fatalf("the pull requests are %+v", task.Pulls)
	}
	head := task.Pulls[two].Head
	h.merge(1, "squash")
	other := clone(t, h.origins[two]) // which is no reason to push the second again
	commit(t, other, "theirs.txt", "theirs")
	git(t, other, "push", "-q")
	got := b.decided(task)
	wantOnHost(t, got, two, 2)
	if git(t, h.origins[two], "rev-parse", task.BranchName) != head || !exists(filepath.Join(one, "work.txt")) {
		t.Error("the second pull request has changed, or the first folder has not got the work")
	}
	h.merge(2, "squash")
	got = b.decided(got)
	wantDone(t, got)
	if got.CommitHashes[one] == "" || got.CommitHashes[two] == "" || got.CommitHashes[same] != "" {
		t.Errorf("the commits are %v", got.CommitHashes)
	}
	if notes := b.events(task, store.EventTypeSystem); strings.Count(notes, "has no changes to merge") != 1 {
		t.Errorf("the timeline says more than once what has no changes:\n%s", notes)
	}
}

// TestPull_ThePersonBringsTheTarget accepts work again that is in a pull request
// already. What is new on main is merged into the branch, and a conflict goes to
// the agent, who is told not to rebase.
func TestPull_ThePersonBringsTheTarget(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	turn := says("resolved")
	turn.Git = [][]string{{"merge", "-q", "-X", "ours", "-m", "Merge main", "origin/main"}}
	b, h := onHost(t, pull, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: "Do NOT rebase", Replies: []reply{turn}},
	}, repo)
	task := b.land(b.addWork("work.txt", "mine"))
	other := clone(t, h.origins[repo])
	commit(t, other, "theirs.txt", "theirs")
	git(t, other, "push", "-q")
	task = b.land(task)
	wantOnHost(t, task, repo, 1)
	if git(t, h.origins[repo], "ls-tree", "--name-only", task.BranchName, "theirs.txt") == "" {
		t.Error("the pull request does not have what is new on main")
	}
	commit(t, other, "work.txt", "theirs")
	git(t, other, "push", "-q")
	task = b.land(task)
	wantOnHost(t, task, repo, 1)
	if got := git(t, h.origins[repo], "show", task.BranchName+":work.txt"); got != "mine" {
		t.Errorf("work.txt has %q, want what the agent has made of it", got)
	}
}

// wanted accepts work for a pull request, and returns the task when that is over.
func (b *bench) wanted(task *store.Task, repo string) *store.Task {
	b.t.Helper()
	if err := b.store.Accept(b.t.Context(), task.ID, store.Acceptance{By: store.TriggerUser, InPull: []string{repo}}); err != nil {
		b.t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	return b.task(task)
}

// TestPull_Wanted has a person want a pull request for work that would land in another way.
// Everything of it goes there, also what is not committed yet and what the agent changes
// later, and nothing lands before it is merged.
func TestPull_Wanted(t *testing.T) {
	t.Parallel()
	for _, way := range []shipchoice.Land{shipchoice.LandHere, shipchoice.LandPush} {
		t.Run(string(way), func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			turn := says("changed")
			turn.Files = map[string]string{"new.txt": "new"}
			messages := rule{Match: commitPrompt, Replies: []reply{says("draft it"), says("answer the reviewer"), says("finish it")}}
			b, h := onHost(t, shipchoice.Shipping{Land: way}, append([]rule{messages}, taskRules(turn)...), repo)
			before := testrepo.Tip(t, h.origins[repo], "main")
			task := b.addWork("work.txt", "work")
			writeFile(t, filepath.Join(task.WorktreePaths[repo], "draft.txt"), "draft")
			wantFiles := func(want string) {
				t.Helper()
				if files := strings.Join(strings.Fields(git(t, h.origins[repo], "ls-tree", "--name-only", task.BranchName)), " "); files != want {
					t.Errorf("the pull request has %s, want %s", files, want)
				}
			}

			got := b.wanted(task, repo)
			wantOnHost(t, got, repo, 1)
			wantFiles("README.md draft.txt work.txt")
			got = b.tell(got, "a reviewer wants more")
			wantOnHost(t, got, repo, 1)
			wantFiles("README.md draft.txt new.txt work.txt")
			if err := b.store.UpdateTaskStatus(t.Context(), got.ID, store.TaskStatusInProgress); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(task.WorktreePaths[repo], "last.txt"), "last")
			if err := b.store.UpdateTaskStatus(t.Context(), got.ID, store.TaskStatusWaiting); err != nil {
				t.Fatal(err)
			}
			wantOnHost(t, b.land(got), repo, 1)
			wantFiles("README.md draft.txt last.txt new.txt work.txt")
			if len(h.proposed()) != 1 || testrepo.Tip(t, h.origins[repo], "main") != before || exists(filepath.Join(repo, "work.txt")) {
				t.Errorf("%d pull requests were opened, or the work has landed without its own", len(h.proposed()))
			}

			merged := h.merge(1, "squash")
			got = b.decided(got)
			wantDone(t, got)
			if got.CommitHashes[repo] != merged || !exists(filepath.Join(repo, "last.txt")) {
				t.Errorf("the work is %s, want %s and in the folder", got.CommitHashes[repo], merged)
			}
		})
	}
}

// TestPull_WantedOutlivesAStop has a later change fail its check, and the person write to the
// agent about it. Nothing is accepted any more then, but the pull request is open, so the work
// goes there and not past it.
func TestPull_WantedOutlivesAStop(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, push, taskRules(says("no idea"), says("I see")), repo)
	b.checked(testrepo.Command(t, repo, "test ! -e broken.txt"))
	before := testrepo.Tip(t, h.origins[repo], "main")
	task := b.addWork("work.txt", "work")
	copied := task.WorktreePaths[repo]
	got := b.wanted(task, repo)
	wantOnHost(t, got, repo, 1)

	commit(t, copied, "broken.txt", "broken")
	got = b.land(got)
	wantStop(t, got, store.ProblemCheck, "Nothing has changed")
	got = b.tell(got, "why does it fail?")
	if got.Landing != nil {
		t.Fatalf("the work is still accepted: %+v", got.Landing)
	}
	git(t, copied, "rm", "-q", "broken.txt")
	git(t, copied, "commit", "-q", "-m", "mend it")
	wantOnHost(t, b.land(got), repo, 1)
	if testrepo.Tip(t, h.origins[repo], "main") != before {
		t.Error("the work has landed past its pull request")
	}
}

// TestPull_WantedAndClosed gives up the pull request on the host. The work lands as that of
// the workspace when it is accepted again, unless the person wants another one.
func TestPull_WantedAndClosed(t *testing.T) {
	t.Parallel()
	for name, again := range map[string]bool{"the way of the workspace": false, "another one": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b, h := onHost(t, push, nil, repo)
			got := b.wanted(b.addWork("work.txt", "work"), repo)
			h.set(1, github.PullClosed)
			got = b.decided(got)
			wantStop(t, got, store.ProblemClosed, "#1")
			if again {
				wantOnHost(t, b.wanted(got, repo), repo, 2)
				return
			}
			wantDone(t, b.land(got))
			if len(h.proposed()) != 1 || git(t, h.origins[repo], "ls-tree", "--name-only", "main", "work.txt") == "" {
				t.Errorf("%d pull requests were opened, or the work is not on main", len(h.proposed()))
			}
		})
	}
}

// byHand has a person open a pull request for work that nobody has accepted.
func (b *bench) byHand(h *host, task *store.Task, repo string) {
	b.t.Helper()
	git(b.t, task.WorktreePaths[repo], "push", "-q", "origin", task.BranchName)
	opened, err := h.Propose(b.t.Context(), github.Repo{Name: repo}, github.Proposal{Branch: task.BranchName})
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.store.SetPull(b.t.Context(), task.ID, repo, store.PullRef{ID: opened.ID, Number: opened.Number}); err != nil {
		b.t.Fatal(err)
	}
}

// TestPull_ByHand has a person open and merge a pull request for work that would
// land by a push. The task is done with it.
func TestPull_ByHand(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, push, nil, repo)
	task := b.addWork("work.txt", "work")
	b.byHand(h, task, repo)
	merged := h.merge(1, "squash")
	got := b.decided(task)
	wantDone(t, got)
	if got.CommitHashes[repo] != merged || testrepo.Tip(t, h.origins[repo], "main") != merged {
		t.Errorf("the work is %s, want %s and nothing after it", got.CommitHashes[repo], merged)
	}
}

// TestPull_ByHandAndNoAnswer has the host say that a pull request was merged, and
// then nothing. The work waits for the answer.
func TestPull_ByHandAndNoAnswer(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, push, nil, repo)
	task := b.addWork("work.txt", "work")
	b.byHand(h, task, repo)
	merged := h.merge(1, "squash")
	h.answers(fmt.Errorf("no route to host"))
	if err := b.store.HostHasDecided(t.Context(), task.ID, "merged"); err != nil {
		t.Fatal(err)
	}
	b.Land(task.ID)
	b.waitNoAnswer(repo, "no route")
	h.answers(nil)
	if _, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo}); err != nil {
		t.Fatal(err)
	}
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusDone || got.CommitHashes[repo] != merged {
		t.Errorf("the task is %s as %s, want it done as %s", got.Status, got.CommitHashes[repo], merged)
	}
}

// waitNoAnswer waits until the line of a repository stands still for this reason.
func (b *bench) waitNoAnswer(repo, says string) {
	b.t.Helper()
	runner.WaitUntil(b.t, "the line stands still", func() bool {
		q := b.Question(b.t.Context(), repo)
		return q != nil && strings.Contains(q.NoAnswer, says)
	})
}

// TestPull_ByHandWithoutAll merges a pull request that has only some of the work.
// Nobody has accepted the rest, so it waits, and lands when somebody does.
func TestPull_ByHandWithoutAll(t *testing.T) {
	t.Parallel()
	for name, more := range map[string]func(t *testing.T, task *store.Task, repo, other, plain string) string{
		"a later commit": func(t *testing.T, task *store.Task, repo, _, _ string) string {
			commit(t, task.WorktreePaths[repo], "more.txt", "more")
			return repo
		},
		"another repository": func(t *testing.T, task *store.Task, _, other, _ string) string {
			commit(t, task.WorktreePaths[other], "more.txt", "more")
			return other
		},
		"a folder without git": func(t *testing.T, task *store.Task, _, _, plain string) string {
			commit(t, task.WorktreePaths[plain], "more.txt", "more")
			return plain
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, other, plain := runner.NewRepo(t), runner.NewRepo(t), t.TempDir()
			h := &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo), other: testrepo.Publish(t, other)}}
			b := serverIn(t, shipsFrom(t, push, repo, other, plain), nil, h.serve)
			task := b.addWork("work.txt", "work")
			b.byHand(h, task, repo)
			h.merge(1, "squash")
			where := more(t, task, repo, other, plain)
			got := b.decided(task)
			wantStop(t, got, store.ProblemMerged, "merged")
			if exists(filepath.Join(where, "more.txt")) {
				t.Error("the rest has landed")
			}
			wantDone(t, b.land(got))
			if !exists(filepath.Join(where, "more.txt")) || !exists(filepath.Join(repo, "work.txt")) {
				t.Error("the work is not in the folder of the person")
			}
		})
	}
}

// TestPull_WhatTheHostRefuses checks who has to act on an answer of the host.
func TestPull_WhatTheHostRefuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer  error
		problem store.LandingProblem
		says    string
	}{
		"no connection": {github.ErrNotConnected, store.ProblemHost, "Connect it in Settings › Connections"},
		"no access":     {github.ErrNotFound, store.ProblemHost, "Add the repository"},
		"a rule":        {fmt.Errorf("%w: no", github.ErrRefused), store.ProblemRefused, "rejected the pull request"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b, h := onHost(t, pull, nil, repo)
			h.answers(c.answer)
			task := b.land(b.addWork("work.txt", "work"))
			wantStop(t, task, c.problem, c.says)
			h.answers(nil)
			wantOnHost(t, b.land(task), repo, 1)
		})
	}
	t.Run("nowhere to go", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		testrepo.Publish(t, repo)
		b := ships(t, pull, nil, repo)
		wantStop(t, b.land(b.addWork("work.txt", "work")), store.ProblemHost, "not on GitHub")
	})
	t.Run("no answer", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		b, h := onHost(t, pull, nil, repo)
		h.answers(fmt.Errorf("no route to host"))
		task := b.addWork("work.txt", "work")
		b.accept(task)
		b.waitNoAnswer(repo, "no route")
		h.answers(nil)
		if _, err := b.Settle(t.Context(), runner.BranchSync{Folder: repo}); err != nil {
			t.Fatal(err)
		}
		b.settle()
		wantOnHost(t, b.task(task), repo, 1)
	})
}

// TestPull_ATaskThatGoesOn has a finished task go on, whose work the host has merged as
// one commit that this computer does not have yet. The new work begins there, and gets a
// pull request of its own.
func TestPull_ATaskThatGoesOn(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	first, second := says("made it"), says("documented it")
	first.Files, second.Files = map[string]string{"find.go": "package store\n"}, map[string]string{"find.md": "# Find\n"}
	b, h := onHost(t, pull, among(rule{Match: "", Replies: []reply{first, second}}), repo)
	task := b.land(b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "find things"})))
	wantOnHost(t, task, repo, 1)
	merged := h.merge(1, "squash")
	task = b.decided(task)
	wantDone(t, task)
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")

	task = b.tell(task, "and the docs")
	if got := git(t, task.WorktreePaths[repo], "merge-base", "HEAD", merged); got != merged {
		t.Errorf("the new work begins at %s, want %s with the work so far", got, merged)
	}
	task = b.land(task)
	wantOnHost(t, task, repo, 2)
	if one, two := h.proposed()[0].Branch, h.proposed()[1].Branch; two != one+"-2" {
		t.Errorf("the branches are %q and %q", one, two)
	}
	h.merge(2, "squash")
	task = b.decided(task)
	wantDone(t, task)
	if len(task.Merges) != 2 || task.Merges[0].Pulls[repo].Number != 1 || task.Merges[1].Pulls[repo].Number != 2 {
		t.Errorf("the merges are %+v", task.Merges)
	}
	if files := git(t, h.origins[repo], "ls-tree", "--name-only", "main"); files != "README.md\nfind.go\nfind.md" {
		t.Errorf("main of the remote has %q", files)
	}
}
