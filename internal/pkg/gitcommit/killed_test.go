// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitcommit

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}

// A server that is killed while it commits leaves its indexes where the next commit removes them.
func TestFiles_Killed(t *testing.T) {
	const repoVar, begunVar = "WALLFACER_GITCOMMIT_TEST_REPO", "WALLFACER_GITCOMMIT_TEST_BEGUN"
	if dir := os.Getenv(repoVar); dir != "" { // the process that is killed
		files, err := commitFiles(t.Context(), dir, "x", []string{"specs/a.md"})
		t.Fatalf("files %q, error %v, want no end before the process is killed", files, err)
	}
	t.Parallel()
	dir, temporary, begun := newRepo(t), t.TempDir(), filepath.Join(t.TempDir(), "begun")
	write(t, dir, "specs/a.md", "two\n")
	hook := filepath.Join(dir, ".git", "hooks", "pre-commit")
	write(t, dir, ".git/hooks/pre-commit", "#!/bin/sh\necho > \"$"+begunVar+"\"\nsleep 600\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	own := namesIn(t, filepath.Join(dir, ".git"))

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), repoVar+"="+dir, begunVar+"="+begun, "TMPDIR="+temporary, "TMP="+temporary, "TEMP="+temporary)
	group, err := procgroup.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	kill := sync.OnceFunc(func() {
		_ = group.Kill() // it only fails when nothing of it runs
		_ = cmd.Wait()   // which is an error after that
	})
	t.Cleanup(kill)
	testwait.Until(t, func() bool { _, err := os.Stat(begun); return err == nil }, "git to run the hook")
	kill()
	if left := namesIn(t, temporary); len(left) > 0 {
		t.Errorf("%q is left in the temporary folder of the system", left)
	}
	if left := namesIn(t, filepath.Join(dir, ".git")); !slices.Contains(left, "wallfacer-commit") {
		t.Errorf("the folder of git has %q, and nothing of the commit", left)
	}

	// The lock stays too, as that of a git that is killed. The next one tells the person to remove it.
	for _, file := range []string{hook, filepath.Join(dir, ".git", "index.lock")} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := commitFiles(t.Context(), dir, "x", []string{"specs/a.md"}); err != nil {
		t.Fatal(err)
	}
	wantOnly(t, dir, "specs/a.md")
	if now := namesIn(t, filepath.Join(dir, ".git")); !slices.Equal(now, own) {
		t.Errorf("the folder of git has %q after the next commit, want %q", now, own)
	}
}
