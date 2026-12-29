// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// killedDirVar holds the folder of a server that runs in another process, which
// has it and everything that it starts found. A hook is not given the variables whose
// names begin with WALLFACER_.
const killedDirVar = "TEST_KILLED_SERVER"

func landingRules() []rule {
	return []rule{{Match: commitPrompt, Replies: []reply{says("work: add it")}}}
}

// TestServerThatIsKilled is the other process of TestLanding_AKillAfterEachStep.
func TestServerThatIsKilled(t *testing.T) {
	dir := os.Getenv(killedDirVar)
	if dir == "" {
		return
	}
	serverIn(t, dir, landingRules()).KeepLine(t.Context())
}

// TestLanding_AKillAfterEachStep kills a server, with all that it has started, at
// each step of a landing. The next one brings the work onto the target, once.
func TestLanding_AKillAfterEachStep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		step store.LandingStep
		// block has the step wait in the command.
		block func(t *testing.T, repo, origin, command string)
		check bool
	}{
		{"staging", store.StepCommit, func(t *testing.T, repo, _, command string) {
			script := filepath.Join(t.TempDir(), "filter")
			writeFile(t, script, command+"\ncat\n")
			git(t, repo, "config", "filter.slow.clean", "sh "+script)
			writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "work.txt filter=slow\n")
		}, false},
		{"commit", store.StepCommit, func(t *testing.T, repo, _, command string) { inHook(t, repo, "pre-commit", command) }, false},
		{"fetch", store.StepBase, func(t *testing.T, repo, _, command string) {
			script := filepath.Join(t.TempDir(), "upload-pack")
			writeFile(t, script, "#!/bin/sh\n"+command+"\nexec git-upload-pack \"$@\"\n")
			git(t, repo, "config", "remote.origin.uploadpack", "sh "+script)
		}, false},
		{"rebase", store.StepRebase, func(t *testing.T, repo, _, command string) { inHook(t, repo, "post-checkout", command) }, false},
		{"check", store.StepCheck, func(*testing.T, string, string, string) {}, true},
		{"before the push", store.StepPublish, func(t *testing.T, repo, _, command string) { inHook(t, repo, "pre-push", command) }, false},
		{"after the push", store.StepPublish, func(t *testing.T, _, origin, command string) { inHook(t, origin, "post-receive", command) }, false},
		{"the person's folder", store.StepHere, func(t *testing.T, repo, _, command string) { inHook(t, repo, "post-merge", command) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, dir := runner.NewRepo(t), t.TempDir()
			origin := testrepo.Publish(t, repo)
			waits := waitFor(dir)
			b := ships(t, push, landingRules(), repo)
			if tc.check {
				b.checked("echo half > README.md; " + waits)
			}
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			writeFile(t, filepath.Join(wt, "work.txt"), "edit")
			other := clone(t, origin)
			commit(t, other, "theirs.txt", "meanwhile")
			git(t, other, "push", "-q")
			writeFile(t, filepath.Join(repo, "mine.txt"), "my side \r\n\x00")
			tc.block(t, repo, origin, waits)
			if err := b.store.Accept(t.Context(), task.ID, store.Acceptance{By: store.TriggerUser}); err != nil {
				t.Fatal(err)
			}

			home := filepath.Dir(b.cfg.WorktreesDir)
			killServerAt(t, home, filepath.Join(dir, "reached"))
			writeFile(t, filepath.Join(dir, "go"), "")

			next := serverIn(t, home, landingRules())
			if got := next.task(task); got.Status != store.TaskStatusCommitting || got.Landing.Step != tc.step {
				t.Fatalf("the killed server has left %s with landing %+v", got.Status, got.Landing)
			}
			next.RecoverOrphanedTasks(t.Context(), next.store)
			go next.KeepLine(t.Context())
			runner.WaitUntil(t, "the work has landed", func() bool { return next.task(task).Status != store.TaskStatusCommitting })
			got := next.task(task)
			wantDone(t, got)
			wantBoth(t, origin, repo, "change theirs.txt", "work: add it")
			if tip := git(t, origin, "rev-parse", "main"); got.CommitHashes[repo] != tip || got.BaseCommitHashes[repo] != git(t, origin, "rev-parse", "main~1") {
				t.Errorf("on record are %q and %q, want %s and the one before", got.BaseCommitHashes[repo], got.CommitHashes[repo], tip)
			}
			if git(t, repo, "status", "--porcelain") != "?? mine.txt" || readFile(filepath.Join(repo, "mine.txt")) != "my side \r\n\x00" {
				t.Errorf("the folder of the person has %q", git(t, repo, "status", "--porcelain"))
			}
			if exists(wt) || git(t, repo, "branch", "--list", task.BranchName) != "" {
				t.Error("the worktree or its branch is left")
			}
		})
	}
}

// killServerAt runs a server on dir until the file appears, and kills it.
func killServerAt(t *testing.T, dir, reached string) {
	t.Helper()
	server := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestServerThatIsKilled$")
	server.Env = append(os.Environ(), killedDirVar+"="+dir, "TMPDIR="+t.TempDir())
	var out bytes.Buffer
	server.Stdout, server.Stderr = &out, &out
	server.WaitDelay = 1 // what it has started holds its output open
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { defer close(ended); _ = server.Wait() }() // it is killed
	defer func() {
		killAll(t, dir)
		<-ended
		if t.Failed() {
			t.Logf("the server said:\n%s", out.String())
		}
	}()
	runner.WaitUntil(t, "the server is at the step", func() bool { return exists(reached) })
}

// killAll kills the server on dir and what it has started, all at the same time as
// far as they can tell: git would clean up when only its hook ended.
func killAll(t *testing.T, dir string) {
	t.Helper()
	known := map[int]bool{}
	for found := true; found; {
		found = false
		for _, pid := range processesOf(dir) {
			if !known[pid] {
				known[pid], found = true, true
				_ = syscall.Kill(pid, syscall.SIGSTOP) // or it has just ended
			}
		}
	}
	for pid := range known {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	runner.WaitUntil(t, "all of them are gone", func() bool { return len(processesOf(dir)) == 0 })
}

// processesOf returns the processes that have the variable of the server on dir.
func processesOf(dir string) []int {
	var pids []int
	paths, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, path := range paths {
		environ, err := os.ReadFile(path)
		if err != nil || !strings.Contains("\x00"+string(environ), fmt.Sprintf("\x00%s=%s\x00", killedDirVar, dir)) {
			continue
		}
		if pid, err := strconv.Atoi(filepath.Base(filepath.Dir(path))); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}
