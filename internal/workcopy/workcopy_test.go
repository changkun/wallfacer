// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// git runs in the folder itself. With -C it would not see a folder that settings name by a link.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitFails runs a command that has to fail.
func gitFails(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err == nil {
		t.Errorf("git %v in %s succeeded: %s", args, dir, out)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o644))
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	must(t, err)
	return string(content)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func same(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\ngot  %q\nwant %q", what, got, want)
	}
}

// commit changes a file and commits it.
func commit(t *testing.T, dir, name, content string) string {
	t.Helper()
	write(t, dir, name, content)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", name)
	return git(t, dir, "rev-parse", "HEAD")
}

// aFolder returns a repository of a person with one commit.
func aFolder(t *testing.T) string { return testrepo.New(t, "a.txt", "a\n") }

// aCopy returns a copy of the folder on the branch task/<name>.
func aCopy(t *testing.T, folder, name string) workcopy.Copy {
	t.Helper()
	c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), name, "app")}
	must(t, c.Make(t.Context(), "task/"+name, git(t, folder, "rev-parse", "HEAD")))
	return c
}

// all returns every ref of a repository, with the commit it is at.
func all(t *testing.T, dir string) string {
	t.Helper()
	return git(t, dir, "for-each-ref", "--format=%(refname) %(objectname)")
}

func TestCopy_SharesNothingWithTheFolder(t *testing.T) {
	folder := aFolder(t)
	branches, worktrees := git(t, folder, "for-each-ref", "refs/heads"), git(t, folder, "worktree", "list")
	one, two := aCopy(t, folder, "one"), aCopy(t, folder, "two")

	same(t, "the files", read(t, one.Dir, "a.txt"), "a\n")
	same(t, "the changes", git(t, one.Dir, "status", "--porcelain"), "")
	same(t, "the branch", git(t, one.Dir, "symbolic-ref", "HEAD"), "refs/heads/task/one")

	write(t, one.Dir, "a.txt", "changed\n")
	git(t, one.Dir, "stash")
	git(t, one.Dir, "config", "user.name", "Agent")
	commit(t, one.Dir, "b.txt", "b\n")
	for _, dir := range []string{two.Dir, folder} {
		same(t, "the stash of "+dir, git(t, dir, "stash", "list"), "")
		same(t, "the name in "+dir, git(t, dir, "config", "user.name"), "Test")
	}
	same(t, "the name in the copy", git(t, one.Dir, "config", "user.name"), "Agent")
	same(t, "the branches of the person", git(t, folder, "for-each-ref", "refs/heads"), branches)
	same(t, "the worktrees of the person", git(t, folder, "worktree", "list"), worktrees)

	// A branch is only checked out in one worktree. An agent takes none from the person.
	git(t, two.Dir, "checkout", "-q", "main")
	git(t, folder, "checkout", "-q", "-b", "other")
	git(t, folder, "checkout", "-q", "main")
}

// A new repository is on the branch that the settings of the person name, which is one of theirs.
func TestCopy_HasTheBranchThatNewRepositoriesBeginOn(t *testing.T) {
	folder := aFolder(t)
	settings := t.TempDir()
	write(t, settings, "config", "[init]\n\tdefaultBranch = main\n")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(settings, "config"))
	c := aCopy(t, folder, "one")
	same(t, "main", git(t, c.Dir, "rev-parse", "main"), git(t, folder, "rev-parse", "main"))
	same(t, "the branch", git(t, c.Dir, "symbolic-ref", "HEAD"), "refs/heads/task/one")
}

func TestCopy_KeepsItsWorkWhenThePersonRemovesWhatItBuildsOn(t *testing.T) {
	folder := aFolder(t)
	base := commit(t, folder, "b.txt", "b\n")
	c := aCopy(t, folder, "one")
	commit(t, c.Dir, "work.txt", "work\n")
	git(t, folder, "checkout", "-q", "-b", "side")
	side := commit(t, folder, "side.txt", "side\n")
	must(t, c.Refresh(t.Context()))
	git(t, c.Dir, "merge", "-q", "--no-edit", "side")
	commit(t, c.Dir, "more.txt", "more\n")
	must(t, c.Refresh(t.Context()))

	git(t, folder, "checkout", "-q", "main")
	git(t, folder, "reset", "-q", "--hard", "HEAD~1")
	git(t, folder, "branch", "-D", "side")
	git(t, folder, "reflog", "expire", "--expire=now", "--all")
	git(t, folder, "gc", "-q", "--prune=now")

	git(t, c.Dir, "fsck", "--connectivity-only")
	for _, want := range []string{base, side} {
		same(t, "a commit under the work", git(t, c.Dir, "merge-base", "HEAD", want), want)
	}

	must(t, c.Forget(t.Context(), "task/one"))
	same(t, "the refs that stay", all(t, folder), "refs/heads/main "+git(t, folder, "rev-parse", "main"))
}

// The work can be a commit of the person without anything on top, and the agent be elsewhere.
func TestCopy_KeepsItsWorkWhileTheAgentIsOnAnotherBranch(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	git(t, folder, "checkout", "-q", "-b", "side")
	side := commit(t, folder, "side.txt", "side\n")
	must(t, c.Refresh(t.Context()))
	git(t, c.Dir, "merge", "-q", "--ff-only", "side")
	git(t, c.Dir, "checkout", "-q", "-b", "elsewhere", "main")
	must(t, c.Refresh(t.Context()))

	git(t, folder, "checkout", "-q", "main")
	git(t, folder, "branch", "-D", "side")
	git(t, folder, "reflog", "expire", "--expire=now", "--all")
	git(t, folder, "gc", "-q", "--prune=now")
	same(t, "the work", git(t, c.Dir, "log", "-1", "--format=%H", "task/one"), side)
}

func TestCopy_HasTheSettingsOfTheFolder(t *testing.T) {
	// Git compares a condition with the full path. The temporary folder of Windows has a short one.
	folder, err := filepath.EvalSymlinks(aFolder(t))
	must(t, err)
	home := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "config"))
	write(t, home, "config", "[user]\n\tname = Of The Account\n\temail = account@example.com\n[core]\n\tautocrlf = false\n"+
		"[includeIf \"gitdir:"+filepath.ToSlash(folder)+"/\"]\n\tpath = work\n")
	write(t, home, "work", "[user]\n\temail = work@example.com\n[alias]\n\tsay = \"!echo \\\"it's; \\\\\\\\ #1\\\"\"\n[url \"git@example.com:a.b/\"]\n\tinsteadOf = ab:\n[push]\n\tfollowTags\n")
	git(t, folder, "config", "--unset", "user.name")
	git(t, folder, "config", "--unset", "user.email")
	git(t, folder, "remote", "add", "origin", "ab:app.git")
	write(t, folder, ".git/info/exclude", "ignored.txt\n")
	write(t, folder, ".git/hooks/pre-commit", "#!/bin/sh\necho ran >> hook.txt\n")
	must(t, os.Chmod(filepath.Join(folder, ".git", "hooks", "pre-commit"), 0o755))

	c := aCopy(t, folder, "one")
	same(t, "the address", git(t, c.Dir, "config", "user.email"), "work@example.com")
	same(t, "an alias", git(t, c.Dir, "say"), git(t, folder, "say"))
	same(t, "the remote", git(t, c.Dir, "remote", "get-url", "origin"), "git@example.com:a.b/app.git")
	same(t, "a setting without a value", git(t, c.Dir, "config", "--type=bool", "push.followTags"), "true")
	write(t, c.Dir, "ignored.txt", "")
	same(t, "what is ignored", git(t, c.Dir, "status", "--porcelain"), "")
	commit(t, c.Dir, "b.txt", "b\n")
	same(t, "the hook", read(t, c.Dir, "hook.txt"), "ran\n")

	// An agent sets a name of its own. What Wallfacer commits has that of the person.
	git(t, c.Dir, "config", "user.name", "Agent")
	git(t, c.Dir, "config", "user.email", "agent@example.com")
	same(t, "the identity", strings.Join(workcopy.Identity(t.Context(), c.Dir), " "), "-c user.name=Of The Account -c user.email=work@example.com")
	git(t, folder, "config", "user.email", "here@example.com")
	must(t, c.Refresh(t.Context()))
	same(t, "the address of the repository", strings.Join(workcopy.Identity(t.Context(), c.Dir), " "), "-c user.name=Of The Account -c user.email=here@example.com")
	same(t, "the identity in the folder", strings.Join(workcopy.Identity(t.Context(), folder), " "), "-c user.name=Of The Account -c user.email=here@example.com")
}

// A git that works in the copy can be reading its settings, and Windows replaces no file that is open.
func TestRefresh_LeavesSettingsThatHaveNotChanged(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	settings := filepath.Join(filepath.FromSlash(git(t, c.Dir, "rev-parse", "--absolute-git-dir")), "wallfacer-config")
	written := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	must(t, os.Chtimes(settings, written, written))
	isAsWritten := func() bool {
		info, err := os.Stat(settings)
		must(t, err)
		return info.ModTime().Equal(written)
	}
	must(t, c.Refresh(t.Context()))
	if !isAsWritten() {
		t.Error("the same settings were written again")
	}
	git(t, folder, "config", "core.hooksPath", ".husky")
	must(t, c.Refresh(t.Context()))
	if isAsWritten() {
		t.Error("the settings do not follow those of the folder")
	}
	same(t, "a setting that has changed", git(t, c.Dir, "config", "core.hooksPath"), ".husky")
}

// A task can install hooks, for example, which are then named in the configuration.
func TestCopy_SettingsThatAreMadeInItCount(t *testing.T) {
	folder := aFolder(t)
	for _, name := range []string{"core.fileMode", "core.ignoreCase", "core.autocrlf"} {
		git(t, folder, "config", name, "false")
	}
	c := aCopy(t, folder, "one")
	for _, name := range []string{"core.fileMode", "core.ignoreCase", "core.autocrlf"} {
		same(t, name+" of the folder", git(t, c.Dir, "config", name), "false")
	}
	for name, value := range map[string]string{"core.hooksPath": ".husky", "core.fileMode": "true", "core.autocrlf": "input", "user.name": "Agent"} {
		git(t, c.Dir, "config", name, value)
		must(t, c.Refresh(t.Context()))
		same(t, name, git(t, c.Dir, "config", name), value)
	}
}

func TestCopy_OfUnusualRepositories(t *testing.T) {
	t.Run("a part of the history", func(t *testing.T) {
		whole := aFolder(t)
		for _, name := range []string{"b", "c", "d"} {
			commit(t, whole, name, name)
		}
		folder := filepath.Join(t.TempDir(), "app")
		git(t, whole, "clone", "-q", "--depth=1", "file://"+filepath.ToSlash(whole), folder)
		c := aCopy(t, folder, "one")
		same(t, "the commits", git(t, c.Dir, "rev-list", "--count", "HEAD"), "1")
		git(t, folder, "fetch", "-q", "--deepen=1")
		must(t, c.Refresh(t.Context()))
		same(t, "the commits after there are more", git(t, c.Dir, "rev-list", "--count", "HEAD"), "2")
		git(t, folder, "fetch", "-q", "--unshallow")
		must(t, c.Refresh(t.Context()))
		same(t, "all commits", git(t, c.Dir, "rev-list", "--count", "HEAD"), "4")
		same(t, "whether some are left out", git(t, c.Dir, "rev-parse", "--is-shallow-repository"), "false")
	})
	t.Run("a history that the copy has cut itself", func(t *testing.T) {
		folder := aFolder(t)
		commit(t, folder, "b", "b")
		far := aFolder(t)
		commit(t, far, "c", "c")
		c := aCopy(t, folder, "one")
		git(t, c.Dir, "fetch", "-q", "--depth=1", "file://"+filepath.ToSlash(far), "main:far")
		must(t, c.Refresh(t.Context()))
		same(t, "the commits of the other", git(t, c.Dir, "rev-list", "--count", "far"), "1")
	})
	t.Run("other names of objects", func(t *testing.T) {
		folder := t.TempDir()
		git(t, folder, "init", "-q", "-b", "main", "--object-format=sha256")
		git(t, folder, "config", "user.name", "Test")
		git(t, folder, "config", "user.email", "test@example.com")
		commit(t, folder, "a.txt", "a")
		c := aCopy(t, folder, "one")
		work := commit(t, c.Dir, "b.txt", "b")
		head, err := c.Deliver(t.Context())
		must(t, err)
		same(t, "the work", head, work)
	})
	t.Run("a worktree with settings of its own", func(t *testing.T) {
		folder := aFolder(t)
		git(t, folder, "config", "extensions.worktreeConfig", "true")
		tree := filepath.Join(t.TempDir(), "tree")
		git(t, folder, "worktree", "add", "-q", "-b", "release", tree)
		git(t, tree, "config", "--worktree", "user.name", "Of The Worktree")
		commit(t, tree, "b.txt", "b\n")
		c := aCopy(t, tree, "one")
		same(t, "the name", git(t, c.Dir, "config", "user.name"), "Of The Worktree")
		same(t, "the files", read(t, c.Dir, "b.txt"), "b\n")
		same(t, "what is ignored", git(t, c.Dir, "status", "--porcelain"), "")
	})
	t.Run("a repository inside another", func(t *testing.T) {
		inner, outer := aFolder(t), aFolder(t)
		git(t, outer, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", filepath.ToSlash(inner), "inner")
		folder := filepath.Join(outer, "inner")
		git(t, folder, "config", "user.name", "Test")
		git(t, folder, "config", "user.email", "test@example.com")
		c := aCopy(t, folder, "one")
		commit(t, c.Dir, "b.txt", "b\n")
		same(t, "the changes of the person", git(t, folder, "status", "--porcelain"), "")
		must(t, c.PutAway(t.Context(), t.TempDir()))
		must(t, c.Open(t.Context()))
		same(t, "the files", read(t, c.Dir, "b.txt"), "b\n")
	})
	t.Run("only some files", func(t *testing.T) {
		folder := aFolder(t)
		commit(t, folder, "in/b.txt", "b")
		commit(t, folder, "out/c.txt", "c")
		git(t, folder, "sparse-checkout", "set", "in")
		c := aCopy(t, folder, "one")
		if _, err := os.Stat(filepath.Join(c.Dir, "out")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a file that the person leaves out is in the copy: %v", err)
		}
		same(t, "the changes", git(t, c.Dir, "status", "--porcelain"), "")
	})
	t.Run("only some objects", func(t *testing.T) {
		whole := aFolder(t)
		commit(t, whole, "a.txt", "b\n")
		git(t, whole, "config", "uploadpack.allowFilter", "true")
		git(t, whole, "config", "uploadpack.allowAnySHA1InWant", "true")
		folder := filepath.Join(t.TempDir(), "app")
		git(t, whole, "clone", "-q", "--filter=blob:none", "file://"+filepath.ToSlash(whole), folder)
		c := aCopy(t, folder, "one")
		same(t, "the older file", git(t, c.Dir, "show", "HEAD~1:a.txt"), "a")

		// An older git has another setting for it.
		git(t, folder, "config", "--unset", "remote.origin.promisor")
		git(t, folder, "config", "--unset", "remote.origin.partialCloneFilter")
		git(t, folder, "config", "extensions.partialClone", "origin")
		c = aCopy(t, folder, "two")
		same(t, "the older file of a repository of an older git", git(t, c.Dir, "show", "HEAD~1:a.txt"), "a")
	})
}

func TestRefresh_BringsTheRefsAndKeepsTheWork(t *testing.T) {
	folder := aFolder(t)
	git(t, folder, "branch", "old")
	git(t, folder, "tag", "v1")
	git(t, folder, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, folder, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	c := aCopy(t, folder, "one")
	at := func(ref string) string { t.Helper(); return git(t, c.Dir, "rev-parse", ref) }
	start := at("HEAD")
	same(t, "a branch of the person", at("old"), start)
	same(t, "a tag", at("v1"), start)
	same(t, "the first branch of the remote", git(t, c.Dir, "symbolic-ref", "refs/remotes/origin/HEAD"), "refs/remotes/origin/main")

	work := commit(t, c.Dir, "work.txt", "work\n")
	git(t, c.Dir, "branch", "try", work)
	git(t, c.Dir, "branch", "-f", "old", work)
	git(t, c.Dir, "branch", "empty", start) // on a commit that the person has

	moved := commit(t, folder, "b.txt", "b\n")
	git(t, folder, "update-ref", "refs/remotes/origin/main", moved)
	git(t, folder, "tag", "-d", "v1")
	git(t, folder, "branch", "try/deeper") // which cannot be beside "try"
	git(t, folder, "branch", "task/one", moved)
	must(t, c.Refresh(t.Context()))
	same(t, "main", at("main"), moved)
	same(t, "main of the remote", at("origin/HEAD"), moved)
	gitFails(t, c.Dir, "rev-parse", "--verify", "v1")
	gitFails(t, c.Dir, "rev-parse", "--verify", "empty")
	for _, own := range []string{"HEAD", "task/one", "try", "old"} {
		same(t, own, at(own), work)
	}

	// A name can be a branch first and a folder of branches later.
	git(t, folder, "branch", "x")
	must(t, c.Refresh(t.Context()))
	git(t, folder, "branch", "-m", "x", "x/y")
	must(t, c.Refresh(t.Context()))
	same(t, "x/y", at("x/y"), moved)
}

// Git lists neither a name of a branch that came later nor a branch without a commit as it does
// the others.
func TestRefresh_NamesWithoutACommitOfTheirOwn(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	git(t, folder, "update-ref", "refs/remotes/origin/release", "HEAD")
	git(t, folder, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/release")
	git(t, c.Dir, "checkout", "-q", "--orphan", "fresh")
	git(t, folder, "branch", "fresh")
	must(t, c.Refresh(t.Context()))
	same(t, "the first branch of the remote", git(t, c.Dir, "symbolic-ref", "refs/remotes/origin/HEAD"), "refs/remotes/origin/release")
	gitFails(t, c.Dir, "rev-parse", "--verify", "HEAD") // the agent is still at its beginning
}

// Git gives a new repository a first branch, whose name the person can use as well.
func TestMake_BringsEveryBranch(t *testing.T) {
	fresh := t.TempDir()
	git(t, fresh, "init", "-q")
	folder := aFolder(t)
	git(t, folder, "branch", git(t, fresh, "symbolic-ref", "--short", "HEAD"))
	c := aCopy(t, folder, "one")
	for branch := range strings.Lines(all(t, folder)) {
		if ref := strings.TrimSpace(branch); strings.HasPrefix(ref, "refs/heads/") && !strings.Contains(all(t, c.Dir), ref) {
			t.Errorf("the copy does not have %s", ref)
		}
	}
}

func TestDeliver_LeavesNoRef(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	before := all(t, folder)
	work := commit(t, c.Dir, "b.txt", "b\n")
	git(t, c.Dir, "tag", "of-an-agent")
	head, err := c.Deliver(t.Context())
	must(t, err)
	same(t, "the work", head, work)
	git(t, folder, "merge", "-q", "--ff-only", head)
	same(t, "the file", read(t, folder, "b.txt"), "b\n")
	git(t, folder, "reset", "-q", "--hard", "HEAD~1")
	same(t, "the refs", all(t, folder), before)
	if _, err := os.Stat(filepath.Join(folder, ".git", "FETCH_HEAD")); err == nil {
		t.Error("the person has a FETCH_HEAD that they did not fetch")
	}
}

// The settings are read, what the copy borrows is kept, and the files are written. A repository is made
// without git, with what git itself would put into it.
func TestMake_WithFewStartsOfGit(t *testing.T) {
	folder := aFolder(t)
	git(t, folder, "config", "test.name", t.Name()) // else the settings are known from another test
	git(t, folder, "tag", "-a", "-m", "with a text", "v1")
	git(t, folder, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, folder, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	c, start := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "app")}, git(t, folder, "rev-parse", "HEAD")
	if got := testrepo.Starts(t, func(t *testing.T) { must(t, c.Make(t.Context(), "task/one", start)) }); !slices.Equal(got, []string{"config", "update-ref", "checkout"}) {
		t.Errorf("it took %q", got)
	}
	git(t, c.Dir, "fsck", "--strict")
	same(t, "the refs", git(t, c.Dir, "for-each-ref", "--format=%(refname) %(*objecttype) %(symref)", "refs/heads", "refs/remotes", "refs/tags"),
		"refs/heads/main  \nrefs/heads/task/one  \nrefs/remotes/origin/HEAD  refs/remotes/origin/main\nrefs/remotes/origin/main  \nrefs/tags/v1 commit")
	git(t, c.Dir, "pack-refs", "--all")
	same(t, "the tag", git(t, c.Dir, "describe"), "v1")
	same(t, "what has changed", git(t, c.Dir, "status", "--porcelain"), "")
}

// The work comes with what an agent has merged, however much it is, and nothing is brought twice.
func TestDeliver_WithFewStartsOfGit(t *testing.T) {
	for name, files := range map[string]int{"a file": 1, "many files": 150} {
		t.Run(name, func(t *testing.T) {
			folder := aFolder(t)
			c := aCopy(t, folder, "one")
			git(t, c.Dir, "checkout", "-q", "-b", "side")
			for n := range files {
				write(t, c.Dir, fmt.Sprintf("dir/%d.txt", n), fmt.Sprintf("%d\n", n))
			}
			git(t, c.Dir, "add", "-A")
			git(t, c.Dir, "commit", "-q", "-m", "side")
			git(t, c.Dir, "checkout", "-q", "task/one")
			commit(t, c.Dir, "a.txt", "changed by the work\n")
			git(t, c.Dir, "merge", "-q", "-m", "merge", "side")
			commit(t, folder, "theirs.txt", "theirs\n") // which the copy has not heard of

			var head string
			deliver := func(t *testing.T) {
				var err error
				head, err = c.Deliver(t.Context())
				must(t, err)
			}
			if got := testrepo.Starts(t, deliver); len(got) != 2 {
				t.Errorf("it took %q, want two commands", got)
			}
			git(t, folder, "fsck", "--full", "--strict", "--no-dangling", head)
			git(t, folder, "update-ref", "refs/heads/task/one", head)
			same(t, "the files", git(t, folder, "ls-tree", "-r", "--name-only", head, "dir"), git(t, c.Dir, "ls-files", "dir"))
			if got := testrepo.Starts(t, deliver); len(got) != 0 {
				t.Errorf("a branch has the work already, and it took %q", got)
			}
			if left, err := filepath.Glob(filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories, "*", "wallfacer-pack-*")); err != nil || len(left) != 0 {
				t.Errorf("there is still %q, %v", left, err)
			}
		})
	}
}

// What an agent has fetched with a limit has no beginning. It can be in a copy, but work that is
// made on it cannot be brought.
func TestDeliver_WorkWithoutItsBeginning(t *testing.T) {
	folder, far := aFolder(t), aFolder(t)
	commit(t, far, "before.txt", "before\n")
	commit(t, far, "far.txt", "far\n")
	c := aCopy(t, folder, "one")
	git(t, c.Dir, "fetch", "-q", "--depth=1", "file://"+filepath.ToSlash(far), "main:far")
	work := commit(t, c.Dir, "b.txt", "b\n")
	head, err := c.Deliver(t.Context())
	must(t, err)
	same(t, "the work", git(t, folder, "rev-parse", head+"^{commit}"), work)

	git(t, c.Dir, "merge", "-q", "--allow-unrelated-histories", "-m", "merge", "far")
	if _, err := c.Deliver(t.Context()); err == nil || !strings.Contains(err.Error(), "--unshallow") {
		t.Errorf("the error is %v, want what helps", err)
	}
	git(t, c.Dir, "fetch", "-q", "--unshallow", "file://"+filepath.ToSlash(far), "main")
	must(t, c.Refresh(t.Context()))
	head, err = c.Deliver(t.Context())
	must(t, err)
	same(t, "the commits", git(t, folder, "rev-list", "--count", head), git(t, c.Dir, "rev-list", "--count", "HEAD"))
}

// The folder can have the last commits only. An agent that has fetched the others can merge one of
// them, which is then in the history of what the folder has, and not in the folder.
func TestDeliver_WorkOnWhatTheFolderWasClonedWithout(t *testing.T) {
	whole := aFolder(t)
	for _, name := range []string{"b.txt", "c.txt", "d.txt"} {
		commit(t, whole, name, name)
	}
	folder := filepath.Join(t.TempDir(), "app")
	git(t, whole, "clone", "-q", "--depth=2", "file://"+filepath.ToSlash(whole), folder)
	c := aCopy(t, folder, "one")
	git(t, c.Dir, "config", "user.name", "Agent")
	git(t, c.Dir, "config", "user.email", "agent@example.com")
	git(t, c.Dir, "fetch", "-q", "--unshallow")
	git(t, c.Dir, "checkout", "-q", "-b", "side", "HEAD~3")
	commit(t, c.Dir, "side.txt", "side\n")
	git(t, c.Dir, "checkout", "-q", "task/one")
	git(t, c.Dir, "merge", "-q", "-m", "merge", "side")

	head, err := c.Deliver(t.Context())
	must(t, err)
	git(t, folder, "log", head)
	git(t, folder, "fsck", "--full", "--strict", "--no-dangling", head)
}

// When git cannot write one of the files, as on a full disk, the next time brings all of them.
func TestDeliver_AfterOneThatGotHalfWay(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	inTheWay := ""
	for i := 0; inTheWay == ""; i++ {
		write(t, c.Dir, "b.txt", strconv.Itoa(i))
		of := filepath.Join(folder, ".git", "objects", git(t, c.Dir, "hash-object", "b.txt")[:2])
		if _, err := os.Stat(of); err != nil {
			inTheWay = of
		}
	}
	must(t, os.WriteFile(inTheWay, nil, 0o600))
	head := commit(t, c.Dir, "c.txt", "c\n")
	if _, err := c.Deliver(t.Context()); err != nil {
		t.Log(err)
	}
	must(t, os.Remove(inTheWay))
	must(t, c.Refresh(t.Context()))
	_, err := c.Deliver(t.Context())
	must(t, err)
	git(t, folder, "rev-list", "--objects", head)
}

// A workspace can have a folder inside a repository.
func TestDeliver_IntoAFolderInsideARepository(t *testing.T) {
	repo := aFolder(t)
	commit(t, repo, "in/a.txt", "a\n")
	c := aCopy(t, filepath.Join(repo, "in"), "one")
	for i := range 100 { // some commands of git do the same in another way for many
		write(t, c.Dir, fmt.Sprintf("in/%d.txt", i), strconv.Itoa(i))
	}
	want := commit(t, c.Dir, "a.txt", "changed\n")
	head, err := c.Deliver(t.Context())
	must(t, err)
	same(t, "the work", head, want)
	git(t, repo, "rev-list", "--objects", head)
	same(t, "the folder", git(t, repo, "status", "--porcelain", "--ignored"), "")
	if entries, err := os.ReadDir(c.Folder); err != nil || len(entries) != 1 {
		t.Errorf("the folder has %v, %v", entries, err)
	}
}

// A partial clone gets a file from its remote when somebody asks for it. The work itself needs nothing
// from there, also when it changes a file that only the copy has got.
func TestDeliver_IntoAPartialCloneWithoutItsRemote(t *testing.T) {
	far := aFolder(t)
	commit(t, far, "out/b.txt", strings.Repeat("a line\n", 1000))
	git(t, far, "config", "uploadpack.allowFilter", "true")
	git(t, far, "config", "uploadpack.allowAnySHA1InWant", "true")
	folder := filepath.Join(t.TempDir(), "app")
	git(t, far, "clone", "-q", "--filter=blob:none", "--sparse", "file://"+filepath.ToSlash(far), folder)
	c := aCopy(t, folder, "one")
	git(t, c.Dir, "config", "user.name", "Agent")
	git(t, c.Dir, "config", "user.email", "agent@example.com")
	git(t, c.Dir, "sparse-checkout", "disable")
	want := commit(t, c.Dir, "out/b.txt", read(t, c.Dir, "out/b.txt")+"the last line\n")
	must(t, os.Rename(far, far+"-gone"))
	head, err := c.Deliver(t.Context())
	must(t, err)
	same(t, "the work", head, want)
	same(t, "the end of the file", git(t, folder, "show", head+":out/b.txt")[7*1000:], "the last line")
}

// Forward takes the work of another copy into one, which has all of it when the other is gone and
// git has tidied the repository of the person.
func TestForward_ToTheWorkOfAnotherCopy(t *testing.T) {
	folder := aFolder(t)
	before := all(t, folder)
	c := aCopy(t, folder, "one")
	first := commit(t, c.Dir, "b.txt", "b\n")
	_, err := c.Deliver(t.Context())
	must(t, err)
	other := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "two", "app")}
	must(t, other.Make(t.Context(), "task/two", first))
	commit(t, other.Dir, "c.txt", "c\n")
	work, err := other.Deliver(t.Context())
	must(t, err)

	write(t, c.Dir, "c.txt", "mine")
	if err := c.Forward(t.Context(), work); err == nil || read(t, c.Dir, "c.txt") != "mine" {
		t.Errorf("a file that was not committed is overwritten: %v", err)
	}
	must(t, os.Remove(filepath.Join(c.Dir, "c.txt")))
	hooksIn := t.TempDir()
	must(t, os.WriteFile(filepath.Join(hooksIn, "reference-transaction"), []byte("#!/bin/sh\n! grep -q refs/heads/\n"), 0o755))
	git(t, c.Dir, "config", "core.hooksPath", filepath.ToSlash(hooksIn))
	if err := c.Forward(t.Context(), work); err == nil || git(t, c.Dir, "status", "--porcelain") != "" || git(t, c.Dir, "rev-parse", "HEAD") != first {
		t.Errorf("half of the work stays when the branch cannot be moved: %v, %q", err, git(t, c.Dir, "status", "--porcelain"))
	}
	git(t, c.Dir, "config", "--unset", "core.hooksPath")
	must(t, c.Forward(t.Context(), work))
	must(t, c.Forward(t.Context(), work))
	must(t, other.Forget(t.Context(), "task/two"))
	must(t, workcopy.Remove(other.Dir))
	git(t, folder, "gc", "-q", "--prune=now")
	same(t, "the last commit", git(t, c.Dir, "rev-parse", "task/one"), work)
	same(t, "the commits", git(t, c.Dir, "rev-list", "--count", "HEAD"), "3")
	git(t, c.Dir, "fsck", "--connectivity-only")
	must(t, c.Forget(t.Context(), "task/one"))
	same(t, "the refs of the person", all(t, folder), before)

	apart := commit(t, folder, "d.txt", "d\n")
	if err := c.Forward(t.Context(), apart); err == nil || !strings.Contains(err.Error(), apart) {
		t.Errorf("the copy goes to a commit that does not build on its own: %v", err)
	}
}

func TestStart_MovesWithTheWork(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	start, err := workcopy.Start(t.Context(), c.Dir)
	must(t, err)
	same(t, "the start", start, git(t, folder, "rev-parse", "HEAD"))
	next := commit(t, folder, "b.txt", "b\n")
	must(t, c.Rebased(t.Context(), next))
	start, err = workcopy.Start(t.Context(), c.Dir)
	must(t, err)
	same(t, "the start after a rebase", start, next)
	same(t, "the commit that is held", git(t, folder, "for-each-ref", "--format=%(objectname)", "refs/wallfacer/one"), next)
	if start, err := workcopy.Start(t.Context(), t.TempDir()); start != "" || err != nil {
		t.Errorf("a folder that is no copy starts at %q, %v", start, err)
	}
}

func TestOpen_WhatIsLeftOfACopy(t *testing.T) {
	repository := func(c workcopy.Copy) string {
		return filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories, "app.git")
	}
	folder := aFolder(t)
	for name, test := range map[string]struct {
		cut   func(t *testing.T, c workcopy.Copy)
		state workcopy.State
		has   string // the file with changes
	}{
		"all of it":         {func(*testing.T, workcopy.Copy) {}, workcopy.Here, "changed\n"},
		"no link":           {func(t *testing.T, c workcopy.Copy) { must(t, os.Remove(filepath.Join(c.Dir, ".git"))) }, workcopy.Unlinked, "changed\n"},
		"a link to nowhere": {func(t *testing.T, c workcopy.Copy) { write(t, c.Dir, ".git", "gitdir: /nowhere\n") }, workcopy.Unlinked, "changed\n"},
		"another repository": {func(t *testing.T, c workcopy.Copy) {
			must(t, os.Remove(filepath.Join(c.Dir, ".git")))
			git(t, c.Dir, "init", "-q")
		}, workcopy.Unlinked, "changed\n"},
		"no files": {func(t *testing.T, c workcopy.Copy) { must(t, os.RemoveAll(c.Dir)) }, workcopy.Away, "work\n"},
		"no files, a lock": {func(t *testing.T, c workcopy.Copy) {
			must(t, os.RemoveAll(c.Dir))
			write(t, repository(c), "index.lock", "")
		}, workcopy.Away, "work\n"},
		"a part of the files": {func(t *testing.T, c workcopy.Copy) {
			must(t, os.Remove(filepath.Join(c.Dir, "a.txt")))
			write(t, repository(c), "wallfacer-unfinished", "")
		}, workcopy.Away, "work\n"},
	} {
		t.Run(name, func(t *testing.T) {
			c := aCopy(t, folder, "one")
			work := commit(t, c.Dir, "work.txt", "work\n")
			write(t, c.Dir, "work.txt", "changed\n")
			test.cut(t, c)
			if got := c.State(); got != test.state {
				t.Errorf("the state is %d, want %d", got, test.state)
			}
			must(t, c.Open(t.Context()))
			if got := c.State(); got != workcopy.Here {
				t.Errorf("the state after opening is %d", got)
			}
			same(t, "the work", git(t, c.Dir, "rev-parse", "HEAD"), work)
			same(t, "the file", read(t, c.Dir, "work.txt"), test.has)
			same(t, "an untouched file", read(t, c.Dir, "a.txt"), "a\n")
		})
	}

	c := aCopy(t, folder, "elsewhere")
	other := filepath.Join(t.TempDir(), "other")
	if err := os.Symlink(filepath.Dir(c.Dir), other); err != nil {
		t.Logf("this system makes no links here: %v", err)
	} else if got := (workcopy.Copy{Folder: folder, Dir: filepath.Join(other, "app")}).State(); got != workcopy.Here {
		t.Errorf("by another path to it, the state is %d", got)
	}

	c = aCopy(t, folder, "lost")
	must(t, os.RemoveAll(filepath.Dir(c.Dir)))
	if err := c.Open(t.Context()); c.State() != workcopy.Lost || !errors.Is(err, workcopy.ErrLost) {
		t.Errorf("a copy that is gone has the state %d and opens with %v", c.State(), err)
	}
}

func TestMake_AfterAStartThatWasCutOff(t *testing.T) {
	folder := aFolder(t)
	c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "one", "app")}
	head := git(t, folder, "rev-parse", "HEAD")
	write(t, filepath.Dir(c.Dir), workcopy.Repositories+"/app.git.new/HEAD", "ref: refs/heads/nothing\n")
	write(t, c.Dir, "left.txt", "")
	must(t, c.Make(t.Context(), "task/one", head))
	same(t, "the changes", git(t, c.Dir, "status", "--porcelain"), "")

	// One that fails leaves the files out, so that nobody takes a part for all of them.
	hook := filepath.Join(folder, ".git", "hooks", "post-checkout")
	write(t, folder, ".git/hooks/post-checkout", "#!/bin/sh\nexit 1\n")
	must(t, os.Chmod(hook, 0o755))
	two := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "two", "app")}
	if err := two.Make(t.Context(), "task/two", head); err == nil {
		t.Fatal("a copy was made although the hook of the person refused")
	}
	if got := two.State(); got != workcopy.Away {
		t.Errorf("the state is %d", got)
	}
	must(t, os.Remove(hook))
	must(t, two.Open(t.Context()))
	same(t, "the files", read(t, two.Dir, "a.txt"), "a\n")
}

func TestPutAway_AndBack(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	for _, name := range []string{"changed", "staged", "deleted", "kept"} {
		write(t, c.Dir, name, name+"\n")
	}
	write(t, c.Dir, ".gitignore", "ignored\n")
	work := commit(t, c.Dir, "x", "x\n")
	write(t, c.Dir, "changed", "2\n")
	write(t, c.Dir, "staged", "2\n")
	git(t, c.Dir, "add", "staged")
	must(t, os.Remove(filepath.Join(c.Dir, "deleted")))
	write(t, c.Dir, "new/file", "new\n")
	write(t, c.Dir, "ignored", "")
	write(t, c.Dir, "run", "#!/bin/sh\n")
	must(t, os.Chmod(filepath.Join(c.Dir, "run"), 0o755))
	git(t, c.Dir, "reset", "-q")
	before := git(t, c.Dir, "status", "--porcelain", "-uall")

	aside := t.TempDir()
	must(t, c.PutAway(t.Context(), aside))
	if got := c.State(); got != workcopy.Away {
		t.Errorf("the state is %d", got)
	}
	content, err := c.Content(t.Context())
	must(t, err)
	at := workcopy.At(c.Dir)
	same(t, "the last commit, while the files are away", git(t, at, "rev-parse", "HEAD"), work)
	same(t, "what is changed, while the files are away", git(t, at, "diff", "--name-only", "HEAD", content), "changed\ndeleted\nnew/file\nrun\nstaged")
	// It is the same after a start that was cut off, more than once. What was written until then is a
	// part of the files, and does not count when they are put away again.
	must(t, os.MkdirAll(c.Dir, 0o755))
	write(t, filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories), "app.git/wallfacer-unfinished", "")
	must(t, c.PutAway(t.Context(), t.TempDir()))
	must(t, c.Open(t.Context()))
	same(t, "what is changed", git(t, c.Dir, "status", "--porcelain", "-uall"), before)
	same(t, "a new file", read(t, c.Dir, "new/file"), "new\n")
	same(t, "the last commit", git(t, c.Dir, "rev-parse", "HEAD"), work)
	if info, err := os.Stat(filepath.Join(c.Dir, "run")); err != nil || runtime.GOOS != "windows" && info.Mode()&0o100 == 0 {
		t.Errorf("a program cannot be run any more: %v, %v", info, err)
	}
	if left, err := os.ReadDir(aside); err != nil || len(left) != 1 {
		t.Errorf("aside is %v, %v", left, err)
	}

	// What was saved once does not come back over later work.
	git(t, c.Dir, "checkout", "-q", "-f")
	git(t, c.Dir, "clean", "-qfd")
	must(t, c.PutAway(t.Context(), t.TempDir()))
	content, err = c.Content(t.Context())
	must(t, err)
	same(t, "the content without a change", content, work)
	must(t, c.Open(t.Context()))
	same(t, "where the commits are read", workcopy.At(c.Dir), c.Dir)
	same(t, "what is changed after nothing was", git(t, c.Dir, "status", "--porcelain"), "")
}

// What was noted about the files does not hold for those that are written in their place.
func TestNote_GoesWithTheFiles(t *testing.T) {
	c := aCopy(t, aFolder(t), "one")
	is := func(when, want string) {
		t.Helper()
		note, err := workcopy.Note(t.Context(), c.Dir)
		must(t, err)
		same(t, when, string(note), want)
	}
	is("a new copy", "")
	must(t, workcopy.SetNote(t.Context(), c.Dir, []byte("first")))
	must(t, workcopy.SetNote(t.Context(), c.Dir, []byte("second")))
	must(t, os.Remove(filepath.Join(c.Dir, ".git")))
	must(t, c.Open(t.Context()))
	is("linked again", "second")
	same(t, "what is changed", git(t, c.Dir, "status", "--porcelain"), "")

	must(t, c.PutAway(t.Context(), t.TempDir()))
	must(t, c.Open(t.Context()))
	is("written again", "")
	must(t, workcopy.SetNote(t.Context(), c.Dir, []byte("third")))
	must(t, os.RemoveAll(c.Dir)) // by hand
	must(t, c.Open(t.Context()))
	is("written again after somebody deleted them", "")
}

func TestOpen_UsesWhatWasSavedOnce(t *testing.T) {
	c := aCopy(t, aFolder(t), "one")
	write(t, c.Dir, "a.txt", "saved\n")
	must(t, c.PutAway(t.Context(), t.TempDir()))
	must(t, c.Open(t.Context()))
	commit(t, c.Dir, "a.txt", "later\n")
	must(t, os.RemoveAll(c.Dir)) // by somebody else, so that nothing was saved
	must(t, c.Open(t.Context()))
	same(t, "the file", read(t, c.Dir, "a.txt"), "later\n")
}

func TestRemove_LeavesTheOtherCopies(t *testing.T) {
	folder := aFolder(t)
	one := aCopy(t, folder, "one")
	two := workcopy.Copy{Folder: folder, Dir: filepath.Join(filepath.Dir(one.Dir), "docs")}
	must(t, two.Make(t.Context(), "task/one", git(t, folder, "rev-parse", "HEAD")))
	must(t, workcopy.Remove(one.Dir))
	if one.State() != workcopy.Lost || two.State() != workcopy.Here {
		t.Errorf("the states are %d and %d", one.State(), two.State())
	}
	must(t, workcopy.Remove(two.Dir))
	if left, err := os.ReadDir(filepath.Dir(two.Dir)); err != nil || len(left) != 0 {
		t.Errorf("there is still %v, %v", left, err)
	}
}

// The person can delete their repository, or move it, while a task has a copy of it.
func TestCopy_WhenTheFolderIsGone(t *testing.T) {
	folder := aFolder(t)
	c := aCopy(t, folder, "one")
	write(t, c.Dir, "work.txt", "work\n")
	must(t, os.Rename(folder, folder+"-moved"))
	t.Cleanup(func() { _ = os.Rename(folder+"-moved", folder) })
	for name, do := range map[string]func() error{
		"make": func() error {
			return (workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "app")}).Make(t.Context(), "task/two", "main")
		},
		"adopt":   func() error { return c.Adopt(t.Context(), "task/one", "main") },
		"rebuild": func() error { return c.Rebuild(t.Context(), "task/one") },
		"refresh": func() error { return c.Refresh(t.Context()) },
		"deliver": func() error { _, err := c.Deliver(t.Context()); return err },
		"rebased": func() error { return c.Rebased(t.Context(), "main") },
		"forget":  func() error { return c.Forget(t.Context(), "task/one") },
		"away":    func() error { return c.PutAway(t.Context(), t.TempDir()) },
	} {
		if err := do(); err == nil {
			t.Errorf("%s says nothing", name)
		}
	}
	same(t, "the work", read(t, c.Dir, "work.txt"), "work\n")
	if got := c.State(); got != workcopy.Here {
		t.Errorf("the state is %d", got)
	}
}

func TestForget_LeavesTheRepositoryAsItWas(t *testing.T) {
	folder := aFolder(t)
	before := all(t, folder)
	one := aCopy(t, folder, "one")
	must(t, one.Forget(t.Context(), "task/one"))
	same(t, "the refs after a copy", all(t, folder), before)

	worktree := aWorktree(t, folder)
	must(t, worktree.Forget(t.Context(), "task/one"))
	same(t, "the refs after a worktree", all(t, folder), before)
	same(t, "the worktrees", git(t, folder, "worktree", "list", "--porcelain"), "worktree "+resolved(t, folder)+"\nHEAD "+git(t, folder, "rev-parse", "main")+"\nbranch refs/heads/main")

	// The person can have a branch with the name of one that a copy has.
	two := aCopy(t, folder, "two")
	git(t, folder, "branch", "task/two")
	must(t, two.Forget(t.Context(), "task/two"))
	same(t, "the branch of the person", git(t, folder, "rev-parse", "task/two"), git(t, folder, "rev-parse", "main"))
}

func TestUnlock_RemovesWhatAKilledGitHasLeft(t *testing.T) {
	c := aCopy(t, aFolder(t), "one")
	repository := filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories, "app.git")
	for _, name := range []string{"index.lock", "HEAD.lock", "config.lock", "packed-refs.lock", "refs/heads/task/one.lock"} {
		write(t, repository, name, "")
	}
	write(t, c.Dir, "b.txt.lock", "b\n") // which is work
	must(t, workcopy.Unlock(t.Context(), c.Dir))
	git(t, c.Dir, "config", "user.name", "Agent")
	commit(t, c.Dir, "c.txt", "c\n")
	git(t, c.Dir, "pack-refs", "--all")
	same(t, "the work", read(t, c.Dir, "b.txt.lock"), "b\n")
}
