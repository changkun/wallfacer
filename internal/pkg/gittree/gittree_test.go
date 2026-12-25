// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gittree_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gittree"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	args = append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The tree changes with the files and not with what is staged or committed, and
// reading it leaves the index and the branch alone.
func TestOf(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	of := func() string {
		t.Helper()
		tree, err := gittree.Of(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		return tree
	}
	empty := of()

	write(t, filepath.Join(dir, "a.txt"), "one")
	one := of()
	if one == empty {
		t.Error("a new file does not show")
	}
	if status := git(t, dir, "status", "--porcelain"); strings.TrimSpace(status) != "?? a.txt" {
		t.Errorf("status = %q, want the file untracked as before", status)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "one")
	if of() != one {
		t.Error("the tree changed with a commit of the same files")
	}

	write(t, filepath.Join(dir, "a.txt"), "two")
	if of() == one {
		t.Error("a changed file does not show")
	}
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if of() != empty {
		t.Error("a removed file does not show")
	}
}

func TestOf_NoRepository(t *testing.T) {
	t.Parallel()
	if tree, err := gittree.Of(t.Context(), t.TempDir()); err == nil {
		t.Errorf("tree = %q, want an error for a folder without a repository", tree)
	}
}

// What git says is part of the error, so that a person can repair the repository.
func TestOf_DamagedIndex(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, filepath.Join(dir, ".git", "index"), "this is no index")
	if tree, err := gittree.Of(t.Context(), dir); err == nil || !strings.Contains(err.Error(), "index") {
		t.Errorf("tree = %q, error %v, want what git says about the index", tree, err)
	}
}
