// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gittree_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// Git tells by the times of a file and of the index whether it has to read the file. A
// file that was changed in the same second as the index has the time that it had, so
// the time of the index counts, and not that of a copy.
func TestOf_ChangedInTheSameSecond(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "config", "core.trustctime", "false") // a test cannot set that time
	file, second := filepath.Join(dir, "a.txt"), time.Now().Add(-time.Hour).Truncate(time.Second)
	at := func(path string) {
		t.Helper()
		if err := os.Chtimes(path, second, second); err != nil {
			t.Fatal(err)
		}
	}
	write(t, file, "one")
	at(file)
	git(t, dir, "add", "-A")
	at(filepath.Join(dir, ".git", "index"))
	one, err := gittree.Of(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, file, "two")
	at(file)
	if two, err := gittree.Of(t.Context(), dir); err != nil || two == one {
		t.Errorf("tree = %q, error %v, want another one than before the change", two, err)
	}
}

// A tree is written when files have changed, and not each time that somebody asks for it.
func TestOf_WritesATreeOnce(t *testing.T) {
	dir, trace := t.TempDir(), filepath.Join(t.TempDir(), "trace")
	git(t, dir, "init", "-q")
	t.Setenv("GIT_TRACE", trace)
	for _, step := range []struct {
		content string
		writes  int // so far
	}{{"one", 1}, {"one", 1}, {"two", 2}, {"two", 2}, {"one", 3}} {
		file := filepath.Join(dir, "a.txt")
		if was, _ := os.ReadFile(file); string(was) != step.content { // else git would have to read it again
			write(t, file, step.content)
		}
		tree, err := gittree.Of(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		said, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		if writes := strings.Count(string(said), "git write-tree"); writes != step.writes {
			t.Errorf("with %q, %d trees were written so far, want %d", step.content, writes, step.writes)
		}
		if content := git(t, dir, "show", tree+":a.txt"); content != step.content {
			t.Errorf("the tree has %q, want %q", content, step.content)
		}
	}
}

// An agent can tidy the repository between two turns. Git then deletes the tree, to which nothing leads.
func TestOf_AfterGitHasDeletedTheTree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, filepath.Join(dir, "a.txt"), "one")
	for range 2 {
		tree, err := gittree.Of(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		if content := git(t, dir, "show", tree+":a.txt"); content != "one" {
			t.Errorf("the tree has %q", content)
		}
		git(t, dir, "gc", "-q", "--prune=now")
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

// What a command has done to the files is found and taken back, whatever they are called.
func TestRestore(t *testing.T) {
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
	at := func(name string) string { return filepath.Join(dir, name) }
	write(t, at("a.txt"), "a")
	write(t, at("gone [1].txt"), "gone")
	git(t, dir, "add", "a.txt")
	write(t, at("same.txt"), "same") // git does not know it yet
	before := of()
	write(t, at("a.txt"), "other")
	write(t, at("new file.txt"), "new")
	if err := os.Remove(at("gone [1].txt")); err != nil {
		t.Fatal(err)
	}

	changed, added, err := gittree.Changes(t.Context(), dir, before, of())
	if err != nil || strings.Join(changed, "|") != "a.txt|gone [1].txt" || strings.Join(added, "|") != "new file.txt" {
		t.Fatalf("changed %q, added %q, %v", changed, added, err)
	}
	if err := gittree.Restore(t.Context(), dir, before, changed); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(at("new file.txt")); err != nil {
		t.Fatal(err)
	}
	if of() != before {
		t.Error("the files are not as they were")
	}
	if staged := git(t, dir, "diff", "--cached", "--name-only"); staged != "a.txt\n" {
		t.Errorf("%q is staged", staged)
	}
	if changed, added, err := gittree.Changes(t.Context(), dir, before, before); err != nil || changed != nil || added != nil {
		t.Errorf("nothing has changed: %q, %q, %v", changed, added, err)
	}
	if err := gittree.Restore(t.Context(), dir, before, nil); err != nil {
		t.Error(err)
	}
}
