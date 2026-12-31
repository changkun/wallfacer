// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestCwdInDir verifies separator-aware path containment: a process cwd that is
// the worktree dir or strictly inside it matches, while a sibling that merely
// shares the dir as a leading string (the prefix bug) must NOT match.
func TestCwdInDir(t *testing.T) {
	t.Parallel()
	sep := string(os.PathSeparator)
	dir := sep + "tmp" + sep + "worktrees" + sep + "abc"

	cases := []struct {
		name string
		cwd  string
		want bool
	}{
		{"exact dir", dir, true},
		{"descendant", dir + sep + "sub" + sep + "pkg", true},
		{"sibling sharing prefix", dir + "-backup", false},
		{"sibling sharing prefix no sep", dir + "x", false},
		{"unrelated", sep + "tmp" + sep + "other", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cwdInDir(tc.cwd, dir); got != tc.want {
				t.Errorf("cwdInDir(%q, %q) = %v, want %v", tc.cwd, dir, got, tc.want)
			}
		})
	}
}

// A program that ends holds its folder for a moment longer on Windows, where the folder cannot
// be deleted until then.
func TestRemoveFolder_WhereAProgramStillWorks(t *testing.T) {
	t.Parallel()
	r := &Runner{worktreesDir: t.TempDir()}
	defer r.backgroundWg.Wait()
	dir := filepath.Join(r.worktreesDir, "task", "shop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	works := exec.Command(self)
	works.Dir, works.Env = dir, append(os.Environ(), "WALLFACER_FAKE_MODE=blocking")
	if err := works.Start(); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { _ = works.Process.Kill() })
	defer func() { _ = works.Wait() }()

	r.removeFolder(filepath.Dir(dir))
	if onDisk(filepath.Dir(dir)) {
		t.Error("the folder is still there")
	}
}
