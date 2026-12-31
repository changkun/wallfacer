// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// A server can be killed while it puts the commits of a person on others. The working copy for it
// is then where the next server looks, and that one takes it out of the repository.
func TestForgetCopies_OfAKilledProcess(t *testing.T) {
	const repoVar, ontoVar, ownVar, begunVar = "WALLFACER_GITBRANCH_TEST_REPO", "WALLFACER_GITBRANCH_TEST_ONTO", "WALLFACER_GITBRANCH_TEST_OWN", "WALLFACER_GITBRANCH_TEST_BEGUN"
	if repo := os.Getenv(repoVar); repo != "" { // the process that is killed
		err := gitbranch.Reapply(t.Context(), repo, "main", os.Getenv(ontoVar), os.Getenv(ownVar))
		t.Fatalf("error %v, want no end before the process is killed", err)
	}
	for at, file := range map[string]string{
		"while the copy is made": "mine.txt",   // which is in the copy from the beginning
		"during the rebase":      "theirs.txt", // which comes with the other commits
	} {
		t.Run(at, func(t *testing.T) {
			repo, work := withWork(t)
			mine := commit(t, repo, "mine.txt", "mine\n")
			onto := commit(t, work, "theirs.txt", "theirs\n")
			before := git(t, repo, "worktree", "list")
			// Git has this command write the file, and waits for its end.
			git(t, repo, "config", "filter.endless.smudge", `echo > "$`+begunVar+`"; sleep 600`)
			write(t, repo, ".git/info/attributes", file+" filter=endless\n")

			own, temporary, begun := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "begun")
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestForgetCopies_OfAKilledProcess$")
			cmd.Env = append(os.Environ(), repoVar+"="+repo, ontoVar+"="+onto, ownVar+"="+own, begunVar+"="+begun,
				"TMPDIR="+temporary, "TMP="+temporary, "TEMP="+temporary)
			group, err := procgroup.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			kill := sync.OnceFunc(func() {
				_ = group.Kill() // it only fails when nothing of it runs
				_ = cmd.Wait()   // which is an error after that
			})
			t.Cleanup(kill)
			testwait.Until(t, func() bool { _, err := os.Stat(begun); return err == nil }, "git to write the file")
			kill()
			left, err := os.ReadDir(temporary)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range left {
				t.Errorf("%s is left in the temporary folder of the system", entry.Name())
			}
			if git(t, repo, "worktree", "list") == before {
				t.Fatal("the repository knows of no copy, and this test shows nothing")
			}

			if err := gitbranch.ForgetCopies(t.Context(), own); err != nil {
				t.Error(err)
			}
			if after := git(t, repo, "worktree", "list"); after != before {
				t.Errorf("the working copies are\n%s\nwant\n%s", after, before)
			}
			if known, err := os.ReadDir(filepath.Join(repo, ".git", "worktrees")); err != nil || len(known) != 1 {
				t.Errorf("the repository keeps %v, %v, want one copy", known, err)
			}
			if now := git(t, repo, "rev-parse", "main"); now != mine {
				t.Errorf("the branch is at %s, want it where the person had it", now)
			}
		})
	}
}

// What is not such a copy, or has lost its repository, is no reason to stop.
func TestForgetCopies_OfNothing(t *testing.T) {
	t.Parallel()
	own := t.TempDir()
	write(t, own, "wallfacer-answer-1/file", "text\n")
	write(t, own, "wallfacer-rebase-1/copy/.git", "gitdir: "+filepath.ToSlash(filepath.Join(own, "gone"))+"\n")
	write(t, own, "wallfacer-rebase-2/file", "text\n")
	if err := gitbranch.ForgetCopies(t.Context(), own); err != nil {
		t.Error(err)
	}
	if err := gitbranch.ForgetCopies(t.Context(), filepath.Join(own, "none")); err == nil || !strings.Contains(err.Error(), "none") {
		t.Errorf("of a folder that is not there: %v", err)
	}
}
