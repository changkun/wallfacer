// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitremote_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitremote"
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

// withRemote returns a repository and the bare one that it pushes to.
func withRemote(t *testing.T) (repo, remote string) {
	t.Helper()
	repo = testrepo.New(t, "a.txt", "a\n")
	return repo, testrepo.Publish(t, repo)
}

func TestRefs(t *testing.T) {
	repo, remote := withRemote(t)
	refs, err := gitremote.Refs(t.Context(), repo, "refs/heads/")
	if want := map[string]string{"main": git(t, repo, "rev-parse", "HEAD")}; err != nil || !maps.Equal(refs, want) {
		t.Errorf("refs = %v, %v, want %v", refs, err, want)
	}
	empty := t.TempDir()
	git(t, empty, "init", "-q", "--bare")
	git(t, repo, "remote", "set-url", "origin", empty)
	if refs, err := gitremote.Refs(t.Context(), repo, "refs/heads/"); err != nil || len(refs) > 0 {
		t.Errorf("of one without a commit: %v, %v", refs, err)
	}
	git(t, repo, "remote", "set-url", "origin", remote+"-of-others")
	if _, err := gitremote.Refs(t.Context(), repo, "refs/heads/"); err == nil {
		t.Error("one that is not there can be read")
	}
	git(t, repo, "remote", "remove", "origin")
	if _, err := gitremote.Refs(t.Context(), repo, "refs/heads/"); err == nil {
		t.Error("a repository without a remote can be read")
	}
}

// TestFetchUnseen has a branch that follows one of a remote that is not called origin.
func TestFetchUnseen(t *testing.T) {
	repo, remote := withRemote(t)
	git(t, repo, "remote", "rename", "origin", "company")
	git(t, repo, "checkout", "-q", "-b", "topic", "--no-track")
	git(t, repo, "push", "-q", "-u", "company", "topic")
	other := t.TempDir()
	git(t, other, "clone", "-q", "-b", "topic", remote, ".")
	git(t, other, "-c", "user.name=Other", "-c", "user.email=other@example.com", "commit", "-q", "--allow-empty", "-m", "theirs")
	git(t, other, "push", "-q", "origin", "topic")

	if err := gitremote.FetchUnseen(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	if got := git(t, repo, "rev-list", "--count", "HEAD..@{u}"); got != "1" {
		t.Errorf("the branch is %s commits behind, want 1", got)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "FETCH_HEAD")); err == nil {
		t.Error("the last fetch of the person is forgotten")
	}
	git(t, repo, "remote", "set-url", "company", remote+"-is-gone")
	if err := gitremote.FetchUnseen(t.Context(), repo); err == nil {
		t.Error("no error for a remote that is not there")
	}
}

func TestReplace(t *testing.T) {
	repo, _ := withRemote(t)
	const ref = "refs/of-the-program/a"
	first := git(t, repo, "rev-parse", "HEAD")
	second := git(t, repo, "commit-tree", first+"^{tree}", "-m", "no child of the first")
	is := func(want string) {
		t.Helper()
		if refs, err := gitremote.Refs(t.Context(), repo, "refs/of-the-program/"); err != nil || refs["a"] != want {
			t.Fatalf("the ref names %q, %v, want %q", refs["a"], err, want)
		}
	}
	for _, step := range []struct{ was, commit string }{{"", first}, {first, second}, {second, ""}} {
		if err := gitremote.Replace(t.Context(), repo, ref, step.was, step.commit); err != nil {
			t.Fatal(err)
		}
		is(step.commit)
	}
	if err := gitremote.Replace(t.Context(), repo, ref, "", second); err != nil {
		t.Fatal(err)
	}
	for _, was := range []string{"", first} {
		err := gitremote.Replace(t.Context(), repo, ref, was, first)
		if refused, ok := errors.AsType[*gitremote.Refused](err); !ok || !refused.Moved {
			t.Errorf("a ref that is another one than %q was replaced: %v", was, err)
		}
	}
	is(second)
}

// A hook of a repository can run all its tests, or refuse what is not made as the team does it.
func TestReplaceWithoutTheHooksOfThePerson(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is written for sh")
	}
	repo, _ := withRemote(t)
	hooks := filepath.Join(repo, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-push"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := gitremote.Push(t.Context(), repo, "HEAD:refs/heads/other"); err == nil {
		t.Error("a push of the person goes past their hook")
	}
	if err := gitremote.Replace(t.Context(), repo, "refs/of-the-program/a", "", git(t, repo, "rev-parse", "HEAD")); err != nil {
		t.Errorf("a ref of the program meets the hook: %v", err)
	}
}

func TestPushOntoAMovedBranch(t *testing.T) {
	repo, remote := withRemote(t)
	other := t.TempDir()
	git(t, other, "clone", "-q", remote, ".")
	git(t, other, "-c", "user.name=Other", "-c", "user.email=other@example.com", "commit", "-q", "--allow-empty", "-m", "theirs")
	git(t, other, "push", "-q", "origin", "HEAD:main")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "ours")
	theirs := git(t, other, "rev-parse", "HEAD")

	err := gitremote.Push(t.Context(), repo, "HEAD:refs/heads/main")
	refused, ok := errors.AsType[*gitremote.Refused](err)
	if !ok || !refused.Moved {
		t.Fatalf("err = %#v", err)
	}
	if got := git(t, remote, "rev-parse", "main"); got != theirs {
		t.Errorf("the remote is at %s, want the commit of the other person", got)
	}
}

func TestPushAgainstARuleOfTheRemote(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is written for sh")
	}
	repo, remote := withRemote(t)
	hook := "#!/bin/sh\necho 'main takes pull requests only' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "ours")

	err := gitremote.Push(t.Context(), repo, "HEAD:refs/heads/main")
	refused, ok := errors.AsType[*gitremote.Refused](err)
	if !ok || refused.Moved {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(refused.Output, "main takes pull requests only") {
		t.Errorf("the sentence of the remote is missing: %q", refused.Output)
	}
}

// TestTheBranchThatIsFollowed fetches from and pushes to the remote that the settings of the person
// name, whatever it is called, and the branch there, whatever that is called.
func TestTheBranchThatIsFollowed(t *testing.T) {
	repo, remote := withRemote(t)
	git(t, repo, "remote", "rename", "origin", "company")
	git(t, repo, "config", "push.default", "upstream")
	git(t, repo, "branch", "-m", "main", "mine")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "ours")
	if err := gitremote.PushFollowed(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	if git(t, remote, "rev-parse", "main") != git(t, repo, "rev-parse", "mine") {
		t.Error("the remote does not have the commit")
	}
	other := filepath.Join(t.TempDir(), "other")
	git(t, remote, "clone", "-q", "-c", "user.name=Other", "-c", "user.email=other@example.com", remote, other)
	git(t, other, "commit", "-q", "--allow-empty", "-m", "theirs")
	git(t, other, "push", "-q")
	if err := gitremote.FetchFollowed(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	if got := git(t, repo, "log", "-1", "--format=%s", "company/main"); got != "theirs" {
		t.Errorf("the newest commit of the remote is %q here", got)
	}
}

// Two that write the same ref at the same time come to this. How git says it depends on its
// version, so a program in its place says what the versions do.
func TestReplaceAtTheSameTime(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program in place of git is written for sh")
	}
	for _, reason := range []string{"cannot lock ref 'refs/x': reference already exists", "failed to update ref", "reference already exists", "reference does not exist", "incorrect old value provided"} {
		t.Run(reason, func(t *testing.T) {
			dir := t.TempDir()
			program := "#!/bin/sh\ncat <<'END'\nTo host\n!\tHEAD:refs/x\t[remote rejected] (" + reason + ")\nDone\nEND\nexit 1\n"
			if err := os.WriteFile(filepath.Join(dir, "git"), []byte(program), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			err := gitremote.Replace(t.Context(), dir, "refs/x", "", "HEAD")
			if refused, ok := errors.AsType[*gitremote.Refused](err); !ok || !refused.Moved {
				t.Errorf("err = %#v, want that the ref has moved", err)
			}
		})
	}
}

func TestPushWithoutARemoteIsNoRefusal(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	err := gitremote.Push(t.Context(), repo, "HEAD:refs/heads/main")
	if _, ok := errors.AsType[*gitremote.Refused](err); ok || err == nil {
		t.Errorf("err = %v", err)
	}
}

func TestFetchAndHasTag(t *testing.T) {
	repo, remote := withRemote(t)
	other := t.TempDir()
	git(t, other, "clone", "-q", remote, ".")
	git(t, other, "-c", "user.name=Other", "-c", "user.email=other@example.com", "commit", "-q", "--allow-empty", "-m", "theirs")
	git(t, other, "tag", "v1.0.0")
	git(t, other, "push", "-q", "origin", "HEAD:main", "v1.0.0")

	if err := gitremote.Fetch(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	if got, want := git(t, repo, "rev-parse", "origin/main", "v1.0.0"), git(t, other, "rev-parse", "HEAD", "HEAD"); got != want {
		t.Errorf("after the fetch: %s, want %s", got, want)
	}
	for tag, want := range map[string]bool{"v1.0.0": true, "v1.0": false, "v2.0.0": false} {
		if got, err := gitremote.HasTag(t.Context(), repo, tag); err != nil || got != want {
			t.Errorf("HasTag(%s) = %v, %v", tag, got, err)
		}
	}
}

// What the program fetches for itself is not what the person has fetched.
// TestFetchWhileAnotherMovesTheBranch has the remote move the branch in the repository while it packs
// the commits for the first command, as another fetch does that began a moment before.
func TestFetchWhileAnotherMovesTheBranch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the remote runs a script of the shell")
	}
	for name, fetch := range map[string]func(repo string) error{
		"Fetch":         func(repo string) error { return gitremote.Fetch(t.Context(), repo) },
		"FetchFollowed": func(repo string) error { return gitremote.FetchFollowed(t.Context(), repo) },
		"FetchUnseen":   func(repo string) error { return gitremote.FetchUnseen(t.Context(), repo) },
	} {
		t.Run(name, func(t *testing.T) {
			repo, remote := withRemote(t)
			other := filepath.Join(t.TempDir(), "other")
			git(t, repo, "clone", "-q", remote, other)
			testrepo.Commit(t, other, "pushed by somebody")
			git(t, other, "push", "-q", "origin", "main")
			testrepo.Commit(t, repo, "brought by the other command")

			dir := t.TempDir()
			script := fmt.Sprintf("#!/bin/sh\nif mkdir %[1]q 2>/dev/null; then\n  env -u GIT_DIR git -C %[2]q update-ref refs/remotes/origin/main main\nfi\nexec \"$@\"\n", filepath.Join(dir, "moved"), repo)
			hook := filepath.Join(dir, "packs")
			if err := os.WriteFile(hook, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			settings := filepath.Join(dir, "gitconfig")
			git(t, repo, "config", "--file", settings, "uploadpack.packObjectsHook", hook)
			t.Setenv("GIT_CONFIG_GLOBAL", settings)

			if err := fetch(repo); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "moved")); err != nil {
				t.Fatal("nothing moved the branch:", err)
			}
			if got, want := git(t, repo, "rev-parse", "origin/main"), git(t, other, "rev-parse", "main"); got != want {
				t.Errorf("the branch of the remote is at %s, want %s", got, want)
			}
		})
	}
}

func TestFetchCommits(t *testing.T) {
	repo, remote := withRemote(t)
	if err := gitremote.Fetch(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	fetched := func() string {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(repo, ".git", "FETCH_HEAD"))
		if err != nil {
			t.Fatal(err)
		}
		return git(t, repo, "for-each-ref") + "\n" + string(text)
	}
	before := fetched()
	git(t, repo, "config", "remote.origin.tagOpt", "--tags") // which is for the fetches of the person
	const ref = "refs/of-the-program/a"
	commit := git(t, remote, "-c", "user.name=Other", "-c", "user.email=other@example.com", "commit-tree", "main^{tree}", "-m", "theirs")
	git(t, remote, "update-ref", ref, commit)
	git(t, remote, "tag", "v1.0.0", commit)
	if err := gitremote.FetchCommits(t.Context(), repo, ref); err != nil {
		t.Fatal(err)
	}
	if got := git(t, repo, "cat-file", "-t", commit); got != "commit" {
		t.Errorf("the commit is a %q", got)
	}
	if got := fetched(); got != before {
		t.Errorf("the repository shows\n%s\nand has shown\n%s", got, before)
	}
	// Several at once, by their own names.
	named := make([]string, 2)
	for i := range named {
		named[i] = git(t, remote, "-c", "user.name=Other", "-c", "user.email=other@example.com", "commit-tree", "main^{tree}", "-m", fmt.Sprint(i))
		git(t, remote, "update-ref", fmt.Sprintf("refs/pull/%d/head", i), named[i])
	}
	if err := gitremote.FetchCommits(t.Context(), repo, named...); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "diff", "--quiet", named[0], named[1])
	if err := gitremote.FetchCommits(t.Context(), repo, "refs/of-the-program/b"); err == nil {
		t.Error("a ref that is not there was fetched")
	}
}
