// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitcommit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

func write(t *testing.T, dir, path, content string) {
	t.Helper()
	abs := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// newRepo returns a repository with one commit, in which the user has staged
// staged.txt, edited edited.txt and created new.txt.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testrepo.Init(t, dir)
	write(t, dir, "edited.txt", "one\n")
	write(t, dir, "staged.txt", "one\n")
	write(t, dir, "specs/a.md", "one\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "seed")
	write(t, dir, "staged.txt", "two\n")
	git(t, dir, "add", "staged.txt")
	write(t, dir, "edited.txt", "two\n")
	write(t, dir, "new.txt", "two\n")
	return dir
}

const userWork = " M edited.txt\nM  staged.txt\n?? new.txt"

// wantOnly fails unless HEAD holds exactly the given files and the user's work
// is as newRepo left it.
func wantOnly(t *testing.T, dir string, files ...string) {
	t.Helper()
	got := strings.Split(git(t, dir, "show", "--name-only", "--no-renames", "--format=", "HEAD"), "\n")
	slices.Sort(files)
	if !slices.Equal(got, files) {
		t.Errorf("the commit holds %q, want %q", got, files)
	}
	if status := git(t, dir, "status", "--porcelain"); status != userWork {
		t.Errorf("status after the commit:\n%s\nwant:\n%s", status, userWork)
	}
}

func TestFilesCommitsWhatItIsGiven(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	// A name that git would read as a pattern. Windows does not allow a star in one.
	special := "specs/*.md"
	if runtime.GOOS == "windows" {
		special = "specs/[ag].md"
	}
	write(t, dir, "specs/a.md", "two\n")
	write(t, dir, special, "new\n")
	write(t, dir, "specs/gone.md", "x\n")

	changed, err := Files(t.Context(), dir, "first", []string{"specs/a.md", special, "specs/gone.md", "specs/never.md"})
	if err != nil || len(changed) != 3 {
		t.Fatalf("changed = %q, err = %v", changed, err)
	}
	wantOnly(t, dir, special, "specs/a.md", "specs/gone.md")

	if err := os.Rename(filepath.Join(dir, "specs/gone.md"), filepath.Join(dir, "specs/moved.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Files(t.Context(), dir, "second", []string{"specs/gone.md", "specs/moved.md"}); err != nil {
		t.Fatal(err)
	}
	wantOnly(t, dir, "specs/gone.md", "specs/moved.md")

	head := git(t, dir, "rev-parse", "HEAD")
	if changed, err := Files(t.Context(), dir, "third", []string{"specs/a.md"}); err != nil || changed != nil {
		t.Errorf("without a change: changed = %q, err = %v", changed, err)
	}
	if git(t, dir, "rev-parse", "HEAD") != head {
		t.Error("a commit without a change was made")
	}
}

func TestFilesBelowTheRoot(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	git(t, dir, "config", "diff.relative", "true") // git then shows only what is below a folder
	write(t, dir, "sub/specs/a.md", "x\n")
	changed, err := Files(t.Context(), filepath.Join(dir, "sub"), "first", []string{"specs/a.md"})
	if err != nil || !slices.Equal(changed, []string{"specs/a.md"}) {
		t.Fatalf("changed = %q, err = %v", changed, err)
	}
	wantOnly(t, dir, "sub/specs/a.md")
}

func TestFilesInANewRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if changed, err := Files(t.Context(), dir, "none", []string{"a.md"}); err != nil || changed != nil {
		t.Errorf("outside a repository: changed = %q, err = %v", changed, err)
	}
	testrepo.Init(t, dir)
	write(t, dir, "a.md", "x\n")
	write(t, dir, "b.md", "x\n")
	if _, err := Files(t.Context(), dir, "first", []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "ls-files"); got != "a.md" {
		t.Errorf("tracked files = %q", got)
	}
}

// The name of the repository counts more than that of the account, as it does for git.
func TestFilesAreFromThePersonOfTheRepository(t *testing.T) {
	account := filepath.Join(t.TempDir(), "gitconfig")
	write(t, filepath.Dir(account), "gitconfig", "[user]\n\tname = Of The Account\n\temail = account@example.com\n")
	t.Setenv("GIT_CONFIG_GLOBAL", account)
	dir := newRepo(t)
	git(t, dir, "config", "user.name", "Ada")
	git(t, dir, "config", "--unset", "user.email")
	write(t, dir, "specs/a.md", "two\n")
	if _, err := Files(t.Context(), dir, "first", []string{"specs/a.md"}); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "log", "-1", "--format=%an <%ae>, %cn <%ce>"); got != "Ada <account@example.com>, Ada <account@example.com>" {
		t.Errorf("the commit is from %s", got)
	}
}

// Commits that arrive together, some from a directory below the root, wait for
// each other instead of failing on the lock of the index.
func TestFilesAtTheSameTime(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		name := fmt.Sprintf("c%d.md", i)
		write(t, dir, "specs/"+name, "x\n")
		wg.Go(func() {
			if i%2 == 0 {
				_, errs[i] = Files(t.Context(), dir, name, []string{"specs/" + name})
			} else {
				_, errs[i] = Files(t.Context(), filepath.Join(dir, "specs"), name, []string{name})
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Error(err)
	}
	if got := git(t, dir, "rev-list", "--count", "HEAD"); got != "9" {
		t.Errorf("%s commits, want 9", got)
	}
}

func rejectCommits(t *testing.T, dir string) {
	t.Helper()
	write(t, dir, ".git/hooks/pre-commit", "#!/bin/sh\necho no commits today\nexit 1\n")
	if err := os.Chmod(filepath.Join(dir, ".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestFilesRefusedByAHook(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	rejectCommits(t, dir)
	write(t, dir, "specs/a.md", "two\n")
	write(t, dir, "specs/b.md", "new\n")
	if _, err := Files(t.Context(), dir, "x", []string{"specs/a.md", "specs/b.md"}); err == nil || !strings.Contains(err.Error(), "no commits today") {
		t.Errorf("err = %v, want the words of the hook", err)
	}
	want := " M edited.txt\n M specs/a.md\nM  staged.txt\n?? new.txt\n?? specs/b.md"
	if got := git(t, dir, "status", "--porcelain"); got != want {
		t.Errorf("status:\n%s\nwant:\n%s", got, want)
	}
	if _, err := Files(t.Context(), dir, "x", []string{"specs/a.md", "specs/b.md"}, "--no-verify"); err != nil {
		t.Errorf("past the hook: %v", err)
	}
}

// newConflicts returns a repository on a branch from whose first commit the branches side and
// theirs went, and an entry of the stash. The last two change a.md, like the branch itself.
func newConflicts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testrepo.Init(t, dir)
	commit := func(branch, file, text string) {
		git(t, dir, "checkout", "-q", "-B", branch)
		write(t, dir, file, text)
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-qm", branch)
	}
	commit("base", "a.md", "one\n")
	commit("side", "side.md", "one\n")
	git(t, dir, "checkout", "-q", "base")
	commit("theirs", "a.md", "theirs\n")
	git(t, dir, "checkout", "-q", "base")
	write(t, dir, "a.md", "stashed\n")
	git(t, dir, "stash")
	commit("mine", "a.md", "mine\n")
	return dir
}

// conflicting runs a git command that has to stop at a conflict.
func conflicting(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err == nil {
		t.Fatalf("git %v went through: %s", args, out)
	}
}

// A commit would end a merge or a cherry-pick that the user has begun.
func TestFilesDuringAMerge(t *testing.T) {
	t.Parallel()
	for name, begin := range map[string]func(t *testing.T, dir string){
		"merge":                 func(t *testing.T, dir string) { git(t, dir, "merge", "--no-commit", "--no-ff", "side") },
		"merge with a conflict": func(t *testing.T, dir string) { conflicting(t, dir, "merge", "theirs") },
		"cherry-pick":           func(t *testing.T, dir string) { conflicting(t, dir, "cherry-pick", "theirs") },
	} {
		t.Run(name, func(t *testing.T) {
			dir := newConflicts(t)
			begin(t, dir)
			write(t, dir, "b.md", "new\n")
			head, status := git(t, dir, "rev-parse", "HEAD"), git(t, dir, "status", "--porcelain")
			if _, err := Files(t.Context(), dir, "x", []string{"b.md"}); err == nil {
				t.Error("the commit was made")
			}
			if got := git(t, dir, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD = %s, want it where it was", got)
			}
			if got := git(t, dir, "status", "--porcelain"); got != status {
				t.Errorf("status:\n%s\nwant:\n%s", got, status)
			}
		})
	}
}

// A conflict in another file is left to the user, and so is a file that is staged and edited again.
func TestFilesBesideAConflict(t *testing.T) {
	t.Parallel()
	dir := newConflicts(t)
	conflicting(t, dir, "stash", "pop")
	write(t, dir, "twice.md", "staged\n")
	git(t, dir, "add", "twice.md")
	write(t, dir, "twice.md", "edited\n")
	write(t, dir, "b.md", "new\n")
	if changed, err := Files(t.Context(), dir, "x", []string{"b.md"}); err != nil || !slices.Equal(changed, []string{"b.md"}) {
		t.Errorf("changed = %q, err = %v", changed, err)
	}
	if got := git(t, dir, "status", "--porcelain"); got != "UU a.md\nAM twice.md" {
		t.Errorf("status:\n%s\nwant the conflict and the staged file", got)
	}
}

func TestSnapshotTellsWhatWasWrittenAfterIt(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "specs/a.md", "edited before\n")
	write(t, dir, "specs/b.md", "created before\n")
	write(t, dir, "specs/c.md", "created before\n")
	snap, err := Take(t.Context(), dir, "specs")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "specs/c.md", "and written again\n")
	write(t, dir, "specs/d.md", "created after\n")
	write(t, dir, "other.md", "outside\n")
	written, err := snap.Written(t.Context(), dir)
	if err != nil || !slices.Equal(written, []string{"specs/c.md", "specs/d.md"}) {
		t.Errorf("written = %q, err = %v", written, err)
	}
	if err := os.Remove(filepath.Join(dir, "specs/a.md")); err != nil {
		t.Fatal(err)
	}
	if written, _ := snap.Written(t.Context(), dir); !slices.Contains(written, "specs/a.md") {
		t.Errorf("written = %q, want the deleted file in it", written)
	}

	outside := t.TempDir()
	none, err := Take(t.Context(), outside, "specs")
	if err != nil {
		t.Fatal(err)
	}
	if written, err := none.Written(t.Context(), outside); err != nil || written != nil {
		t.Errorf("outside a repository: written = %q, err = %v", written, err)
	}
}

// long makes a file that git recognizes when it is moved and edited.
var long = strings.Repeat("a line that stays\n", 40)

// commitToRevert commits a change to specs/a.md, a new specs/b.md and a moved
// file beside the user's work, and returns its hash.
func commitToRevert(t *testing.T, dir string) string {
	t.Helper()
	write(t, dir, "specs/a.md", "one\n2\n3\n4\n5\n6\n7\n8\n")
	write(t, dir, "specs/old.md", "status: live\n"+long)
	if _, err := Files(t.Context(), dir, "base", []string{"specs/a.md", "specs/old.md"}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "specs/a.md", "ONE\n2\n3\n4\n5\n6\n7\n8\n")
	write(t, dir, "specs/b.md", "new\n")
	if err := os.Rename(filepath.Join(dir, "specs/old.md"), filepath.Join(dir, "specs/moved.md")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "specs/moved.md", "status: moved\n"+long)
	if _, err := Files(t.Context(), dir, "to revert", []string{"specs/a.md", "specs/b.md", "specs/old.md", "specs/moved.md"}); err != nil {
		t.Fatal(err)
	}
	return git(t, dir, "rev-parse", "HEAD")
}

func TestRevert(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	sha := commitToRevert(t, dir)
	reverted, err := Revert(t.Context(), dir, sha, "undo")
	if err != nil || len(reverted) != 4 {
		t.Fatalf("reverted = %q, err = %v", reverted, err)
	}
	wantOnly(t, dir, "specs/a.md", "specs/b.md", "specs/moved.md", "specs/old.md")
	if got := git(t, dir, "log", "-1", "--format=%s"); got != "undo" {
		t.Errorf("subject = %q", got)
	}
	if got := read(t, dir, "specs/a.md"); !strings.HasPrefix(got, "one\n") {
		t.Errorf("specs/a.md = %q", got)
	}
}

func TestRevertPutsTheEditsBack(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	sha := commitToRevert(t, dir)
	write(t, dir, "specs/a.md", "ONE\n2\n3\n4\n5\n6\n7\nedited\n")
	if _, err := Revert(t.Context(), dir, sha, "undo"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "specs/a.md"); got != "one\n2\n3\n4\n5\n6\n7\nedited\n" {
		t.Errorf("specs/a.md = %q", got)
	}
	if got := git(t, dir, "show", "HEAD:specs/a.md"); strings.Contains(got, "edited") {
		t.Errorf("the edit was committed: %q", got)
	}
	want := " M edited.txt\n M specs/a.md\nM  staged.txt\n?? new.txt"
	if got := git(t, dir, "status", "--porcelain"); got != want {
		t.Errorf("status:\n%s\nwant:\n%s", got, want)
	}
}

func TestRevertKeepsEditsThatDoNotFit(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	sha := commitToRevert(t, dir)
	write(t, dir, "specs/a.md", "ONE and more\n2\n3\n4\n5\n6\n7\n8\n")
	if _, err := Revert(t.Context(), dir, sha, "undo"); !errors.Is(err, ErrEditsStashed) {
		t.Fatalf("err = %v, want ErrEditsStashed", err)
	}
	wantOnly(t, dir, "specs/a.md", "specs/b.md", "specs/moved.md", "specs/old.md")
	if got := git(t, dir, "show", "stash@{0}:specs/a.md"); !strings.HasPrefix(got, "ONE and more\n") {
		t.Errorf("the stash holds %q", got)
	}
}

func TestRevertLeavesEverythingWhenItCannot(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		setup    func(t *testing.T, dir string)
		conflict bool
	}{
		{"changed later", func(t *testing.T, dir string) {
			write(t, dir, "specs/a.md", "another\n2\n3\n4\n5\n6\n7\n8\n")
			if _, err := Files(t.Context(), dir, "later", []string{"specs/a.md"}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"moved file changed later", func(t *testing.T, dir string) {
			write(t, dir, "specs/moved.md", "status: changed\n"+long)
			if _, err := Files(t.Context(), dir, "later", []string{"specs/moved.md"}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"undone by hand", func(t *testing.T, dir string) {
			git(t, dir, "revert", "--no-commit", "HEAD")
			git(t, dir, "commit", "-qm", "by hand", "--", "specs")
		}, true},
		{"refused by a hook", rejectCommits, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := newRepo(t)
			sha := commitToRevert(t, dir)
			tc.setup(t, dir)
			write(t, dir, "specs/b.md", "edited\n")
			head, status := git(t, dir, "rev-parse", "HEAD"), git(t, dir, "status", "--porcelain")
			before := read(t, dir, "specs/a.md")

			_, err := Revert(t.Context(), dir, sha, "undo")
			if err == nil || errors.Is(err, ErrConflict) != tc.conflict {
				t.Fatalf("err = %v, want a conflict: %v", err, tc.conflict)
			}
			if got := git(t, dir, "rev-parse", "HEAD"); got != head {
				t.Error("HEAD moved")
			}
			if got := git(t, dir, "status", "--porcelain"); got != status {
				t.Errorf("status:\n%s\nwant:\n%s", got, status)
			}
			if got := read(t, dir, "specs/a.md"); got != before {
				t.Errorf("specs/a.md = %q, want %q", got, before)
			}
			if got := read(t, dir, "specs/b.md"); got != "edited\n" {
				t.Errorf("specs/b.md = %q", got)
			}
			if got := git(t, dir, "stash", "list"); got != "" {
				t.Errorf("the stash is not empty: %s", got)
			}
		})
	}
}
