// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitchanges_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o644))
}

// ofGit returns the same files as the commands of git that compare a commit with the files.
func ofGit(t *testing.T, dir, base string) (tracked, untracked string) {
	t.Helper()
	inOrder := func(list string) string {
		names := strings.Fields(strings.ReplaceAll(list, "\x00", "\n"))
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	return inOrder(git(t, dir, "diff", "--name-only", "--no-renames", "-z", base, "--")), inOrder(git(t, dir, "ls-files", "-z", "--others", "--exclude-standard"))
}

func inOrder(names []string) string {
	names = slices.Clone(names)
	slices.Sort(names)
	return strings.Join(names, " ")
}

// The files are those that differ, whether a change is in a commit, staged or neither, and one
// that was undone is none.
func TestSince(t *testing.T) {
	for name, c := range map[string]struct {
		change             func(t *testing.T, dir string)
		tracked, untracked string
	}{
		"nothing": {func(*testing.T, string) {}, "", ""},
		"not committed": {func(t *testing.T, dir string) {
			write(t, dir, "a.txt", "changed\n")
			must(t, os.Remove(filepath.Join(dir, "b.txt")))
			write(t, dir, "staged.txt", "staged\n")
			git(t, dir, "add", "staged.txt")
			write(t, dir, "new/deep.txt", "new\n")
			write(t, dir, "ignored.log", "ignored\n")
		}, "a.txt b.txt staged.txt", "new/deep.txt"},
		"committed, and more after it": {func(t *testing.T, dir string) {
			write(t, dir, "a.txt", "committed\n")
			git(t, dir, "commit", "-qam", "work")
			write(t, dir, "b.txt", "changed\n")
			write(t, dir, "new.txt", "new\n")
		}, "a.txt b.txt", "new.txt"},
		"a commit that was undone in the file": {func(t *testing.T, dir string) {
			write(t, dir, "a.txt", "committed\n")
			write(t, dir, "b.txt", "committed\n")
			git(t, dir, "commit", "-qam", "work")
			write(t, dir, "a.txt", "a\n")
		}, "b.txt", ""},
		"staged, and undone in the file": {func(t *testing.T, dir string) {
			write(t, dir, "a.txt", "staged\n")
			git(t, dir, "add", "a.txt")
			write(t, dir, "a.txt", "a\n")
		}, "", ""},
		"renamed": {func(t *testing.T, dir string) {
			git(t, dir, "mv", "a.txt", "c.txt")
			git(t, dir, "commit", "-qm", "work")
			git(t, dir, "mv", "b.txt", "d.txt")
		}, "a.txt b.txt c.txt d.txt", ""},
		"no longer known to git": {func(t *testing.T, dir string) { git(t, dir, "rm", "-q", "--cached", "a.txt") }, "a.txt", "a.txt"},
		"built in a submodule":   {func(t *testing.T, dir string) { write(t, dir, "module/built.txt", "built\n") }, "", ""},
		"moved in a submodule, in which something was built": {func(t *testing.T, dir string) {
			module := filepath.Join(dir, "module")
			git(t, module, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-q", "--allow-empty", "-m", "moved")
			write(t, module, "built.txt", "built\n")
			git(t, dir, "add", "module")
		}, "module", ""},
		"changed in a submodule": {func(t *testing.T, dir string) { write(t, dir, "module/file.txt", "changed\n") }, "module", ""},
		"both sides of a merge": {func(t *testing.T, dir string) {
			git(t, dir, "checkout", "-q", "-b", "side")
			write(t, dir, "a.txt", "side\n")
			git(t, dir, "commit", "-qam", "side")
			git(t, dir, "checkout", "-q", "main")
			write(t, dir, "a.txt", "main\n")
			git(t, dir, "commit", "-qam", "main")
			if err := exec.CommandContext(t.Context(), "git", "-C", dir, "merge", "side").Run(); err == nil {
				t.Fatal("the merge has no conflict")
			}
		}, "a.txt", ""},
		"a repository inside": {func(t *testing.T, dir string) {
			git(t, dir, "init", "-q", "inside")
			write(t, dir, "inside/file.txt", "file\n")
		}, "", "inside/"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := testrepo.New(t, "a.txt", "a\n")
			write(t, dir, "b.txt", "b\n")
			write(t, dir, ".gitignore", "*.log\n")
			must(t, os.CopyFS(filepath.Join(dir, "module"), os.DirFS(testrepo.New(t, "file.txt", "file\n"))))
			git(t, dir, "add", "-A")
			git(t, dir, "commit", "-qm", "more")
			base := testrepo.Tip(t, dir, "HEAD")
			c.change(t, dir)
			got, err := gitchanges.Since(t.Context(), dir, base)
			must(t, err)
			if tracked, untracked := inOrder(got.Tracked), inOrder(got.Untracked); tracked != c.tracked || untracked != c.untracked {
				t.Errorf("the files are %q and %q, want %q and %q", tracked, untracked, c.tracked, c.untracked)
			}
			if tracked, untracked := ofGit(t, dir, base); tracked != c.tracked || untracked != c.untracked {
				t.Errorf("git has %q and %q", tracked, untracked)
			}
		})
	}
}

// Everybody who looks at a task asks for its files, so that takes one start of git.
func TestSince_AsksGitOnce(t *testing.T) {
	dir := testrepo.New(t, "a.txt", "a\n")
	base := testrepo.Tip(t, dir, "HEAD")
	write(t, dir, "a.txt", "committed\n")
	git(t, dir, "commit", "-qam", "work")
	write(t, dir, "new.txt", "new\n")
	since := func(t *testing.T) {
		t.Helper()
		if got, err := gitchanges.Since(t.Context(), dir, base); err != nil || inOrder(got.Tracked) != "a.txt" || inOrder(got.Untracked) != "new.txt" {
			t.Fatalf("the files are %+v, %v", got, err)
		}
	}
	since(t) // which keeps what is in the commit
	if got := testrepo.Starts(t, since); len(got) != 1 {
		t.Errorf("it took %q", got)
	}
}

func TestBetween(t *testing.T) {
	t.Parallel()
	dir := testrepo.New(t, "a.txt", "a\n")
	from := testrepo.Tip(t, dir, "HEAD")
	write(t, dir, "with a space.txt", "new\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "work")
	to := testrepo.Tip(t, dir, "HEAD")
	write(t, dir, "a.txt", "not committed\n")
	if got, err := gitchanges.Between(t.Context(), dir, from, to); err != nil || !slices.Equal(got, []string{"with a space.txt"}) {
		t.Errorf("the files are %q, %v", got, err)
	}
	if got, err := gitchanges.Between(t.Context(), dir, from, strings.Repeat("1", len(from))); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("without the commit, the files are %q, %v", got, err)
	}
}

// Git would write over each of these when it brings a file of the same name.
func TestUncommitted(t *testing.T) {
	t.Parallel()
	dir := testrepo.New(t, "a.txt", "a\n")
	write(t, dir, ".gitignore", "*.log\nbuilt/\n")
	write(t, dir, "b.txt", "b\n")
	write(t, dir, "with two spaces.txt", "spaces\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "work")
	write(t, dir, "a.txt", "changed\n")
	write(t, dir, "with two spaces.txt", "changed\n")
	write(t, dir, "deep/new.txt", "new\n")
	write(t, dir, "ignored.log", "ignored\n")
	write(t, dir, "built/deep/file.txt", "ignored\n")
	got, err := gitchanges.Uncommitted(t.Context(), dir)
	must(t, err)
	if got := inOrder(got); got != "a.txt built/deep/file.txt deep/new.txt ignored.log with two spaces.txt" {
		t.Errorf("the files are %q", got)
	}
}

func TestAny(t *testing.T) {
	t.Parallel()
	dir := testrepo.New(t, ".gitignore", "*.log\n")
	git(t, dir, "config", "status.showUntrackedFiles", "no")
	are := func(want bool) {
		t.Helper()
		if got, err := gitchanges.Any(t.Context(), dir); err != nil || got != want {
			t.Errorf("there are changes: %v, %v, want %v", got, err, want)
		}
	}
	write(t, dir, "ignored.log", "ignored\n")
	are(false)
	write(t, dir, "new.txt", "new\n")
	are(true)
	git(t, dir, "add", "new.txt")
	are(true)
	git(t, dir, "commit", "-qm", "work")
	are(false)
}

func TestNoRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if got, err := gitchanges.Since(t.Context(), dir, strings.Repeat("1", 40)); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("the files are %+v, %v", got, err)
	}
	if got, err := gitchanges.Uncommitted(t.Context(), dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("the files are %+v, %v", got, err)
	}
	if got, err := gitchanges.Any(t.Context(), dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("there are changes: %v, %v", got, err)
	}
}

// A repository can leave a submodule out of what git shows and adds. The commit that it was moved to is
// staged all the same, and what was only built in one is not a change.
func TestStage(t *testing.T) {
	t.Parallel()
	repo, module := testrepo.New(t, "a.txt", "a\n"), filepath.ToSlash(testrepo.New(t, "m.txt", "m\n"))
	for _, name := range []string{"moved [all]", "moved", "built", "gone"} {
		git(t, repo, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", "--name", name, module, name)
	}
	git(t, repo, "config", "-f", ".gitmodules", "submodule.moved [all].ignore", "all")
	git(t, repo, "config", "-f", ".gitmodules", "submodule.gone.ignore", "all")
	git(t, repo, "commit", "-q", "-a", "-m", "modules")
	if err := os.RemoveAll(filepath.Join(repo, "gone")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"moved [all]", "moved"} {
		testrepo.Commit(t, filepath.Join(repo, name), "moved")
	}
	write(t, filepath.Join(repo, "built"), "m.txt", "built")
	write(t, repo, "new.txt", "new")

	err := gitchanges.Stage(repo, func(args ...string) (string, error) { return git(t, repo, args...), nil })
	if staged := git(t, repo, "diff", "--cached", "--name-only", "-z", "--ignore-submodules=none"); err != nil || staged != "gone\x00moved\x00moved [all]\x00new.txt\x00" {
		t.Errorf("staged are %q, %v", staged, err)
	}
}
