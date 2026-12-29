// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitfolder_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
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

// place returns a path without links, to compare one of git with one of ours.
func place(t *testing.T, path string) string {
	t.Helper()
	at, err := filepath.EvalSymlinks(path)
	must(t, err)
	return at
}

// The answers are those of git, and where the entry .git is in the folder itself git is not
// started for them.
func TestTheAnswersOfGit(t *testing.T) {
	repo := testrepo.New(t, filepath.Join("sub", "a.txt"), "a\n")
	worktree, module := filepath.Join(t.TempDir(), "worktree"), filepath.Join(t.TempDir(), "module")
	git(t, repo, "worktree", "add", "-q", "--detach", worktree)
	git(t, repo, "clone", "-q", "--separate-git-dir="+filepath.Join(t.TempDir(), "elsewhere"), repo, module)
	detached := testrepo.New(t, "a.txt", "a\n")
	git(t, detached, "checkout", "-q", "--detach")
	linked := filepath.Join(t.TempDir(), "link")
	links := os.Symlink(repo, linked) == nil // not everybody may make one on Windows
	bare := filepath.Join(t.TempDir(), "bare")
	git(t, repo, "clone", "-q", "--bare", repo, bare)
	inside := testrepo.New(t, "a.txt", "a\n")
	must(t, os.MkdirAll(filepath.Join(inside, "broken", ".git"), 0o755)) // git looks further up
	relative := testrepo.New(t, "a.txt", "a\n")
	must(t, os.Rename(filepath.Join(relative, ".git"), filepath.Join(relative, "kept")))
	must(t, os.WriteFile(filepath.Join(relative, ".git"), []byte("gitdir: kept\n"), 0o644))

	for name, c := range map[string]struct {
		dir     string
		isAsked bool
	}{
		"a repository":            {repo, false},
		"a worktree":              {worktree, false},
		"a repository elsewhere":  {module, false},
		"one at a relative place": {relative, false},
		"no branch":               {detached, false},
		"a folder inside":         {filepath.Join(repo, "sub"), true},
		"a repository of no use":  {filepath.Join(inside, "broken"), true},
		"one without files":       {bare, false},
		"a link":                  {linked, false},
	} {
		t.Run(name, func(t *testing.T) {
			if c.dir == linked && !links {
				t.Skip("this account can make no links")
			}
			own, common := git(t, c.dir, "rev-parse", "--absolute-git-dir"), git(t, c.dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
			isTop := false
			if c.dir != bare {
				isTop = git(t, c.dir, "rev-parse", "--show-cdup") == ""
			}
			if gitfolder.InNone(c.dir) {
				t.Error("it counts as in no repository")
			}
			if !gitfolder.IsIn(c.dir) {
				t.Error("it is not known that it is in a repository")
			}
			if !c.isAsked {
				t.Setenv("PATH", "")
			}
			if !c.isAsked && c.dir != bare && !gitfolder.IsIn(c.dir) {
				t.Error("without git, it is not known that it is in a repository")
			}
			got, err := gitfolder.Of(t.Context(), c.dir)
			must(t, err)
			for path, want := range map[string]string{got.Own: own, got.Common: common} {
				if place(t, path) != place(t, want) || !filepath.IsAbs(path) {
					t.Errorf("it is at %+v, want %q and %q", got, own, common)
				}
			}
			if got := gitfolder.IsTop(t.Context(), c.dir); c.dir != bare && got != isTop {
				t.Errorf("IsTop is %v, want %v", got, isTop)
			}
		})
	}
}

// A setting can have another folder for the files. Git finds the repository from the folder with
// the entry .git all the same.
func TestFilesInAnotherFolder(t *testing.T) {
	repo, files := testrepo.New(t, "a.txt", "a\n"), t.TempDir()
	if _, ok := gitfolder.Top(repo); !ok {
		t.Error("the top of a repository is not known without git")
	}
	git(t, repo, "config", "core.worktree", files)
	if gitfolder.IsTop(t.Context(), repo) {
		t.Error("the folder counts as the one with the files")
	}
}

func TestInNone(t *testing.T) {
	plain := t.TempDir()
	if gitfolder.IsIn(plain) {
		t.Error("it counts as in a repository")
	}
	if !gitfolder.InNone(plain) {
		t.Error("a folder without a repository above it counts as in one")
	}
	if _, err := gitfolder.Of(t.Context(), plain); err == nil || !strings.Contains(err.Error(), plain) {
		t.Errorf("the error is %v", err)
	}
	if gitfolder.IsTop(t.Context(), plain) {
		t.Error("it counts as the top of a working copy")
	}
	if gitfolder.InNone(filepath.Join(plain, "gone")) {
		t.Error("it is known of a folder that is not there")
	}
	// A link to a folder in a repository is in that one, wherever the link is.
	repo := testrepo.New(t, filepath.Join("sub", "a.txt"), "a\n")
	link := filepath.Join(plain, "link")
	if err := os.Symlink(filepath.Join(repo, "sub"), link); err != nil {
		t.Skip("this account can make no links")
	}
	if gitfolder.InNone(link) {
		t.Error("a link into a repository counts as in none")
	}
}

// Git refuses the repository of another account, and so does this package.
func TestIsIn_OfAnotherAccount(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("only root can give a folder away")
	}
	for _, theirs := range []string{".", ".git"} {
		repo := testrepo.New(t, "a.txt", "a\n")
		must(t, os.Chown(filepath.Join(repo, theirs), 12345, -1))
		if err := exec.CommandContext(t.Context(), "git", "-C", repo, "status").Run(); err == nil {
			t.Skip("this git asks for no owner")
		}
		if gitfolder.IsIn(repo) {
			t.Errorf("git works with a repository whose %s belongs to somebody else", theirs)
		}
		git(t, repo, "config", "--global", "--add", "safe.directory", place(t, repo))
		if !gitfolder.IsIn(repo) {
			t.Error("it refuses one that the person has allowed")
		}
	}
}
