// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// choosy is a host that takes no pull request while it says why, and answers all else.
type choosy struct {
	*host
	refuses error
}

func (c *choosy) Propose(ctx context.Context, repo github.Repo, p github.Proposal) (github.Pull, error) {
	if c.refuses != nil {
		return github.Pull{}, c.refuses
	}
	return c.host.Propose(ctx, repo, p)
}

// mergedInPart has the host merge the first commit of a task whose agent has made another one
// since. The person has heard of it.
func mergedInPart(t *testing.T, b *bench, h *host, repo string) *store.Task {
	t.Helper()
	task := b.land(b.addWork("work.txt", "one\ntwo\nthree\n"))
	wantOnHost(t, task, repo, 1)
	h.merge(1, "squash")
	commit(t, task.WorktreePaths[repo], "work.txt", "one\ntwo, better\nthree\n")
	task = b.decided(task)
	wantStop(t, task, store.ProblemMerged, "#1")
	return task
}

// TestPull_TheHostRefuses has GitHub not take the pull request for the rest of the work. The
// person hears it, and what was done before is not done twice when they try again.
func TestPull_TheHostRefuses(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	h := &choosy{host: &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo)}}}
	b := serverIn(t, shipsFrom(t, pull, repo), nil, func(c *runner.RunnerConfig) { c.Host = h })
	task := mergedInPart(t, b, h.host, repo)
	h.refuses = github.ErrRefused
	task = b.land(task)
	wantStop(t, task, store.ProblemRefused, "GitHub rejected the pull request")
	tip := testrepo.Tip(t, task.WorktreePaths[repo], "HEAD")
	h.refuses = nil
	task = b.land(task)
	wantOnHost(t, task, repo, 2)
	if now := task.Pulls[repo].Head; now != tip {
		t.Errorf("the second try has pushed %s, want %s of the first", now, tip)
	}
}

// TestPull_TheAgentHasBegunAnew has an agent replace its commits after the first one was
// merged. What it has now counts, in a pull request that shows only what main does not have.
func TestPull_TheAgentHasBegunAnew(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := mergedInPart(t, b, h, repo)
	wt := task.WorktreePaths[repo]
	git(t, wt, "reset", "-q", "--hard", "HEAD~2")
	commit(t, wt, "other.txt", "another way")
	task = b.land(task)
	wantOnHost(t, task, repo, 2)
	if files := git(t, h.origins[repo], "diff", "--name-only", "main..."+task.BranchName); files != "other.txt" {
		t.Errorf("the second pull request changes %q, want only what is new", files)
	}
}

// TestPull_TheRestConflicts has somebody change the same line on main after the pull request
// was merged. The agent gets the files with both sides, and merges.
func TestPull_TheRestConflicts(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	turn := says("resolved")
	turn.Git = [][]string{{"merge", "-q", "-X", "ours", "-m", "Merge main", "origin/main"}}
	b, h := onHost(t, pull, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: "Do NOT rebase", Replies: []reply{turn}},
	}, repo)
	task := mergedInPart(t, b, h, repo)
	other := clone(t, h.origins[repo])
	commit(t, other, "work.txt", "one\ntwo of others\nthree\n")
	git(t, other, "push", "-q")
	task = b.land(task)
	wantOnHost(t, task, repo, 2)
	if got := git(t, h.origins[repo], "show", task.BranchName+":work.txt"); got != "one\ntwo, better\nthree" {
		t.Errorf("the branch has %q, want what the agent has made of it", got)
	}
}

// TestPull_NobodyNeedsTheHost lands work on this computer that has a pull request, while GitHub
// does not answer. What became of the pull request is only good to know then.
func TestPull_NobodyNeedsTheHost(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.land(b.addWork("work.txt", "work"))
	wantOnHost(t, task, repo, 1)
	b.choose(shipchoice.Shipping{Land: shipchoice.LandHere})
	h.answers(errors.New("no route to the host"))
	wantDone(t, b.land(task))
	if got := readFile(filepath.Join(repo, "work.txt")); got != "work" {
		t.Errorf("the folder has %q", got)
	}
}

// TestPull_SomebodyOpensAnother has a person close the pull request of a task and open another
// one for the same branch. The work goes on in that one.
func TestPull_SomebodyOpensAnother(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.land(b.addWork("work.txt", "work"))
	h.set(1, github.PullClosed)
	task = b.decided(task)
	wantStop(t, task, store.ProblemClosed, "#1")
	if _, err := h.Propose(t.Context(), github.Repo{Name: repo}, github.Proposal{Branch: task.BranchName, Onto: "main", Title: "by hand"}); err != nil {
		t.Fatal(err)
	}
	task = b.land(task)
	wantOnHost(t, task, repo, 2)
	if all := h.proposed(); len(all) != 2 || !strings.Contains(all[1].Title, "by hand") {
		t.Errorf("the pull requests are %+v, want none after that of the person", all)
	}
}
