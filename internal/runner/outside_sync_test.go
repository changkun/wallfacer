// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestSync_SaysWhyABranchCannotBeBroughtIn leaves the work as it is where there is no one
// state of the target that it could go on, and says so.
func TestSync_SaysWhyABranchCannotBeBroughtIn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(t *testing.T, repo, origin string)
		says   []string
	}{
		"the person has renamed it": {
			func(t *testing.T, repo, origin string) {
				git(t, repo, "branch", "-m", "main", "trunk")
				git(t, origin, "branch", "-m", "main", "trunk")
				git(t, repo, "fetch", "-q", "--prune")
			},
			[]string{"was not synced: the branch main no longer exists."},
		},
		"both sides have commits of their own": {
			func(t *testing.T, repo, origin string) {
				other := clone(t, origin)
				commit(t, other, "theirs.txt", "theirs")
				git(t, other, "push", "-q")
				commit(t, repo, "mine.txt", "mine")
			},
			[]string{"was not synced: main has 1 commit of its own in ", ", and the remote has 1 commit."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			origin := testrepo.Publish(t, repo)
			b := ships(t, push, nil, repo)
			task, wt := b.addWorktreeTask(store.TaskStatusInProgress)
			commit(t, wt, "work.txt", "edit")
			before := testrepo.Tip(t, wt, "HEAD")
			tc.change(t, repo, origin)

			b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
			if got := b.task(task); got.Status != store.TaskStatusWaiting || testrepo.Tip(t, wt, "HEAD") != before {
				t.Errorf("status %s, and the work is at %s, want it to wait as it was at %s", got.Status, testrepo.Tip(t, wt, "HEAD"), before)
			}
			notes := b.events(task, store.EventTypeSystem)
			for _, want := range tc.says {
				if !strings.Contains(notes, want) {
					t.Errorf("the timeline does not say %q:\n%s", want, notes)
				}
			}
		})
	}
}

// TestSync_AMessageMeanwhileIsRead has the agent go on with what its person writes while the
// work is being brought up to date.
func TestSync_AMessageMeanwhileIsRead(t *testing.T) {
	t.Parallel()
	repo, dir := runner.NewRepo(t), t.TempDir()
	testrepo.Publish(t, repo)
	b := ships(t, push, taskRules(says("dark as well")), repo)
	task, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	script := filepath.Join(t.TempDir(), "upload-pack")
	writeFile(t, script, "#!/bin/sh\n"+waitFor(dir)+"\nexec git-upload-pack \"$@\"\n")
	git(t, repo, "config", "remote.origin.uploadpack", "sh "+filepath.ToSlash(script))

	b.SyncWorktreesBackground(task.ID, store.TaskStatusWaiting)
	runner.WaitUntil(t, "the sync asks the remote", func() bool { return exists(filepath.Join(dir, "reached")) })
	b.say(task, "make it dark too")
	writeFile(t, filepath.Join(dir, "go"), "")
	runner.WaitUntil(t, "the agent has answered", func() bool { return text(b.task(task).Result) == "dark as well" })
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || !strings.Contains(strings.Join(b.taskLaunches()[0].Args, " "), "make it dark too") {
		t.Errorf("status %s, and the agent was told %q", got.Status, b.taskLaunches()[0].Args)
	}
}
