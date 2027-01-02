// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// rooms returns a computer with a folder for working copies, and that folder.
func rooms(t *testing.T) (place.Place, string) {
	t.Helper()
	dir := t.TempDir()
	return computer.With(nil, dir), dir
}

// read returns the content of a file, and nothing when it is not there.
func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(content)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// makeCopies has a room with a copy of each folder, whose work is on the branch task/x.
func makeCopies(t *testing.T, here place.Place, owner string, folders ...string) map[string]string {
	t.Helper()
	copies, err := here.Plan(owner, folders)
	must(t, err)
	for folder, dir := range copies {
		_, err := here.Copy(folder, dir).Make(t.Context(), place.Origin{Branch: "task/x"}, "")
		must(t, err)
	}
	return copies
}

func TestCopies_Plan(t *testing.T) {
	t.Parallel()
	here, root := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	docs, api := filepath.Join(repo, "docs"), filepath.Join(repo, "api")
	write(t, docs, "a.md", "a")
	write(t, api, "a.go", "a")
	one, two, beside := filepath.Join(t.TempDir(), "app"), filepath.Join(t.TempDir(), "app"), filepath.Join(t.TempDir(), place.Beside)
	for _, c := range []struct {
		what    string
		folders []string
		want    map[string]string
	}{
		{"one folder", []string{docs}, map[string]string{docs: "docs"}},
		{"two of the same name", []string{one, two}, map[string]string{one: "app", two: "app-2"}},
		{"two of one repository", []string{docs, api, one}, map[string]string{docs: "docs", one: "app"}},
		{"the repository and a folder in it", []string{repo, docs}, map[string]string{repo: filepath.Base(repo)}},
		{"a name that is taken", []string{beside}, map[string]string{beside: place.Beside + "-2"}},
	} {
		want := map[string]string{}
		for folder, name := range c.want {
			want[folder] = filepath.Join(root, "t1", name)
		}
		if got, err := here.Plan("t1", c.folders); err != nil || !maps.Equal(got, want) {
			t.Errorf("%s: the places are %v (%v), want %v", c.what, got, err, want)
		}
	}
	if exists(here.Room("t1")) {
		t.Error("a plan has made something")
	}
	if got, err := computer.New().Plan("t1", []string{repo}); err == nil || got != nil || !strings.Contains(err.Error(), "not made here") {
		t.Errorf("a computer without a folder for copies plans %v (%v)", got, err)
	}
}

func TestCopies_Close(t *testing.T) {
	t.Parallel()
	here, root := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, plain, "b.txt", "b")
	copies := makeCopies(t, here, "t1", repo, plain)
	others := makeCopies(t, here, "t2", repo)
	write(t, copies[repo], "new.txt", "not committed")
	if room := here.Room("t1"); room != filepath.Join(root, "t1") || !here.Has("t1", copies) {
		t.Errorf("the room is %s, and it has the copies: %v", room, here.Has("t1", copies))
	}
	// The path in the folder of somebody else does not lead to the copy, and the room has it.
	if !here.Has("t1", map[string]string{repo: filepath.Join(t.TempDir(), filepath.Base(copies[repo]))}) {
		t.Error("a copy counts as gone that only has another path")
	}
	left, err := here.Close(t.Context(), "t1", copies, "task/x")
	must(t, err)
	if exists(here.Room("t1")) || here.Has("t1", copies) || left == "" {
		t.Errorf("the room is there: %v, and %q is left", exists(here.Room("t1")), left)
	}
	if refs := git(t, repo, "for-each-ref", "--format=%(refname)", "refs/wallfacer/t1", "refs/heads/task"); refs != "" {
		t.Errorf("the repository still has %s", refs)
	}
	if !here.Has("t2", others) || here.Copy(repo, others[repo]).Stands(t.Context()) != place.InOrder {
		t.Error("the copy of another owner has changed")
	}
	if all, err := here.Leftovers(t.Context()); err != nil || !slices.Equal(all, []place.Leftover{left}) {
		t.Errorf("%q is to be deleted (%v), want %q", all, err, left)
	}
	must(t, here.Delete(t.Context(), left))
	if exists(string(left)) {
		t.Error("what was left is still there")
	}
	// What is gone can be closed once more.
	if left, err := here.Close(t.Context(), "t1", copies, "task/x"); err != nil || left != "" {
		t.Errorf("a room that is gone leaves %q (%v)", left, err)
	}
}

// What is in the way in one repository does not keep the files there.
func TestCopies_CloseWhereGitRefuses(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	copies := makeCopies(t, here, "t1", repo)
	write(t, repo, ".git/config", "[broken")
	left, err := here.Close(t.Context(), "t1", copies, "task/x")
	if err == nil || !strings.Contains(err.Error(), "keeps a trace of the working copy "+copies[repo]) || left == "" || exists(here.Room("t1")) {
		t.Errorf("%q is left (%v), and the room is there: %v", left, err, exists(here.Room("t1")))
	}
}

// A program that ends holds its folder for a moment longer on Windows, where the folder cannot
// be deleted until then.
func TestCopies_WhereAProgramStillWorks(t *testing.T) {
	t.Parallel()
	here, root := rooms(t)
	dir := filepath.Join(root, "task", "shop")
	must(t, os.MkdirAll(dir, 0o755))
	self, err := os.Executable()
	must(t, err)
	program := exec.Command(self)
	program.Dir, program.Env = dir, append(os.Environ(), works+"=1")
	must(t, program.Start())
	time.AfterFunc(300*time.Millisecond, func() { _ = program.Process.Kill() })
	defer func() { _ = program.Wait() }()

	left, err := here.Close(t.Context(), "task", nil, "")
	must(t, err)
	if exists(filepath.Dir(dir)) {
		t.Error("the folder is still there")
	}
	if left != "" {
		must(t, here.Delete(t.Context(), left))
	}
}

func TestCopies_WhatIsInTheRooms(t *testing.T) {
	t.Parallel()
	here, root := rooms(t)
	if kept, err := computer.With(nil, filepath.Join(root, "none")).Kept(t.Context()); err != nil || len(kept) > 0 {
		t.Errorf("a folder that is not there has %v (%v)", kept, err)
	}
	a, b := uuid.New(), uuid.New()
	write(t, here.Room(a.String()), "app/a.txt", "12345")
	write(t, here.Room(b.String()), "a.txt", "12")
	write(t, root, "after-1/a.txt", "123")
	write(t, root, "a file", "1")
	kept, err := here.Kept(t.Context())
	must(t, err)
	if len(kept) != 2 || !slices.Contains(kept, a) || !slices.Contains(kept, b) {
		t.Errorf("the tasks with a room are %v, want %v and %v", kept, a, b)
	}
	tasks, others, err := here.Sizes(t.Context())
	if err != nil || !maps.Equal(tasks, map[uuid.UUID]int64{a: 5, b: 2}) || others != 4 {
		t.Errorf("the sizes are %v and %d (%v), want 5, 2 and 4", tasks, others, err)
	}
	if left, err := here.Leftovers(t.Context()); err != nil || !slices.Equal(left, []place.Leftover{place.Leftover(filepath.Join(root, "after-1"))}) {
		t.Errorf("%q is to be deleted (%v)", left, err)
	}
	ended, end := context.WithCancel(t.Context())
	end()
	if _, _, err := here.Sizes(ended); !errors.Is(err, context.Canceled) {
		t.Errorf("who has gone gets the sizes: %v", err)
	}
	file := computer.With(nil, filepath.Join(root, "a file"))
	if _, _, err := file.Sizes(t.Context()); err == nil {
		t.Error("a file in the place of the folder has sizes")
	}
	if _, err := file.Kept(t.Context()); err == nil {
		t.Error("a file in the place of the folder has rooms")
	}
}

func TestCopies_DropBranches(t *testing.T) {
	t.Parallel()
	here := computer.New()
	repo := testrepo.New(t, "a.txt", "a")
	git(t, repo, "branch", "task/00000001") // has nothing of its own
	git(t, repo, "checkout", "-q", "-b", "task/00000002")
	commit(t, repo, "b.txt", "b")
	git(t, repo, "checkout", "-q", "main")
	stay, err := here.DropBranches(t.Context(), repo)
	if err != nil || !slices.Equal(stay, []string{"task/00000002"}) {
		t.Errorf("%q stay (%v), want the one with work", stay, err)
	}
	if got := git(t, repo, "branch", "--list", "task/*", "--format=%(refname:short)"); got != "task/00000002" {
		t.Errorf("the branches are %q", got)
	}
	if stay, err := here.DropBranches(t.Context(), t.TempDir()); err != nil || stay != nil {
		t.Errorf("a folder without a repository keeps %q (%v)", stay, err)
	}
}
