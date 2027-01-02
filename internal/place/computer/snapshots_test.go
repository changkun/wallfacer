// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func snapshot(t *testing.T, c place.Copy) string {
	t.Helper()
	files, err := c.Snapshot(t.Context())
	must(t, err)
	return files
}

func TestCopy_LastChange(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	write(t, repo, "sub/b.txt", "b")
	dir := makeCopies(t, here, "t1", repo)[repo]
	copied := here.Copy(repo, dir)
	write(t, dir, "sub/b.txt", "b")
	day := func(n int) time.Time { return time.Date(2026, 5, n, 0, 0, 0, 0, time.UTC) }
	wants := func(want time.Time, files ...string) {
		t.Helper()
		if last, err := copied.LastChange(t.Context(), files...); err != nil || !last.Equal(want) {
			t.Errorf("%v were changed at %s, %v, want %s", files, last, err, want)
		}
	}
	for name, at := range map[string]time.Time{"a.txt": day(1), "sub/b.txt": day(2), "sub": day(3)} {
		must(t, os.Chtimes(filepath.Join(dir, filepath.FromSlash(name)), at, at))
	}
	wants(time.Time{})
	wants(day(1), "a.txt")
	wants(day(2), "a.txt", "sub/b.txt")
	wants(day(2), "sub/b.txt", "a.txt")
	wants(day(3), "sub/gone/c.txt", "a.txt")
	if _, err := copied.LastChange(t.Context(), "\x00"); err == nil {
		t.Error("a file that cannot be looked at has a time")
	}
}

func TestCopy_Snapshot(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, ".gitignore", "*.log\n"), t.TempDir()
	write(t, plain, "a.txt", "a")
	copies := makeCopies(t, here, "t1", repo, plain)
	for folder, dir := range copies {
		copied := here.Copy(folder, dir)
		commit(t, dir, "work.txt", "work")
		write(t, dir, "new.txt", "new")
		before := snapshot(t, copied)
		commit(t, dir, "later.txt", "later")
		write(t, dir, "sub/new.txt", "n")
		write(t, dir, "work.txt", "other")
		must(t, os.Remove(filepath.Join(dir, "new.txt")))
		changed, added, err := copied.Differ(t.Context(), before, snapshot(t, copied))
		if err != nil || !slices.Equal(changed, []string{"new.txt", "work.txt"}) || !slices.Equal(added, []string{"later.txt", "sub/new.txt"}) {
			t.Errorf("changed are %v, and added are %v (%v)", changed, added, err)
		}
	}
	if _, err := here.Copy(repo, t.TempDir()).Snapshot(t.Context()); err == nil {
		t.Error("a folder that git does not know has a snapshot")
	}
}

func TestCopy_TakeBack(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	copied, dir := oneCopy(t, here, testrepo.New(t, "a.txt", "a"))
	before := snapshot(t, copied)
	write(t, dir, "a.txt", "of the hook")
	write(t, dir, "made/b.txt", "b")
	must(t, os.Remove(filepath.Join(dir, "new.txt")))
	changed, added, err := copied.TakeBack(t.Context(), before)
	if err != nil || !slices.Equal(changed, []string{"a.txt", "new.txt"}) || !slices.Equal(added, []string{"made/b.txt"}) {
		t.Errorf("changed were %v, and added are %v (%v)", changed, added, err)
	}
	if a, b := read(t, filepath.Join(dir, "a.txt")), read(t, filepath.Join(dir, "new.txt")); a != "a" || b != "new" || !exists(filepath.Join(dir, "made", "b.txt")) {
		t.Errorf("the files have %q and %q", a, b)
	}
	if _, _, err := copied.TakeBack(t.Context(), "none"); err == nil {
		t.Error("files are taken back to a snapshot that is none")
	}
	if _, _, err := here.Copy(dir, t.TempDir()).TakeBack(t.Context(), before); err == nil {
		t.Error("files are taken back where there is no copy")
	}
}

func TestCopy_PutBack(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	copied, dir := oneCopy(t, here, testrepo.New(t, "a.txt", "a"))
	last, before := testrepo.Tip(t, dir, "HEAD"), snapshot(t, copied)
	change := func() {
		commit(t, dir, "a.txt", "of the reader")
		write(t, dir, "new.txt", "of the reader")
		write(t, dir, "more.txt", "more")
	}
	change()
	must(t, copied.PutBack(t.Context(), last, before))
	if at, status := testrepo.Tip(t, dir, "HEAD"), git(t, dir, "status", "--porcelain"); at != last || status != "?? new.txt" {
		t.Errorf("the last commit is %s, want %s, and the changes are %q", at, last, status)
	}
	if a, b := read(t, filepath.Join(dir, "a.txt")), read(t, filepath.Join(dir, "new.txt")); a != "a" || b != "new" {
		t.Errorf("the files have %q and %q", a, b)
	}
	change()
	must(t, copied.PutBack(t.Context(), "HEAD", ""))
	if status := git(t, dir, "status", "--porcelain"); status != "" || read(t, filepath.Join(dir, "a.txt")) != "of the reader" {
		t.Errorf("the changes are %q", status)
	}
	if err := copied.PutBack(t.Context(), strings.Repeat("1", 40), ""); err == nil || !strings.HasPrefix(err.Error(), "git reset in "+dir+": ") {
		t.Errorf("the error is %v", err)
	}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	if err := copied.PutBack(over, "HEAD", ""); err == nil || err.Error() != "git reset in "+dir+": context canceled" {
		t.Errorf("the error of a git that says nothing is %v", err)
	}
}

func TestCopy_Note(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	copied, dir := oneCopy(t, here, testrepo.New(t, "a.txt", "a"))
	noted := func(want string) {
		t.Helper()
		if note, err := copied.Note(t.Context()); err != nil || string(note) != want {
			t.Errorf("the note is %q (%v), want %q", note, err, want)
		}
	}
	noted("")
	must(t, copied.SetNote(t.Context(), []byte("installed")))
	noted("installed")
	must(t, os.RemoveAll(dir))
	must(t, copied.Open(t.Context(), ofTask))
	noted("")
	if none := here.Copy(dir, t.TempDir()); none.SetNote(t.Context(), nil) == nil {
		t.Error("a folder without a copy has a note")
	}
}

func TestCopy_Ignore(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, plain, "a.txt", "a")
	theirs := filepath.Join(repo, ".git", "info", "exclude")
	write(t, repo, ".git/info/exclude", "*.log") // without an end of the line
	yesterday := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	must(t, os.Chtimes(theirs, yesterday, yesterday))
	copies := makeCopies(t, here, "t1", repo, plain)
	for folder, of := range map[string]string{repo: repositoryOf(copies[repo]), plain: filepath.Join(copies[plain], ".git")} {
		dir, rules := copies[folder], filepath.Join(of, "info", "exclude")
		before, statErr := os.Stat(rules)
		for range 2 {
			must(t, here.Copy(folder, dir).Ignore(t.Context(), "pictures"))
		}
		write(t, dir, "pictures/a.png", "a")
		write(t, dir, "sub/pictures/b.png", "b")
		if got := git(t, dir, "status", "--porcelain"); got != "?? sub/" {
			t.Errorf("the changes are %q", got)
		}
		if got := strings.Count(read(t, rules), "/pictures/\n"); got != 1 {
			t.Errorf("the rule is there %d times", got)
		}
		if after, err := os.Stat(rules); err != nil || statErr == nil && !after.ModTime().Equal(before.ModTime()) {
			t.Errorf("the rules have another time than before (%v)", err)
		}
	}
	if got := read(t, filepath.Join(repositoryOf(copies[repo]), "info", "exclude")); got != "*.log\n/pictures/\n" {
		t.Errorf("the copy has the rules %q", got)
	}

	earlier := filepath.Join(here.Room("t2"), "app")
	git(t, repo, "worktree", "add", "-q", "-b", "task/x", earlier)
	must(t, here.Copy(repo, earlier).Ignore(t.Context(), "pictures"))
	if got := read(t, theirs); got != "*.log" {
		t.Errorf("the repository of the person has the rules %q", got)
	}
	if err := here.Copy(repo, t.TempDir()).Ignore(t.Context(), "pictures"); err == nil {
		t.Error("a folder that git does not know has rules")
	}
}
