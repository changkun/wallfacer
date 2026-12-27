// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitremote_test

import (
	"errors"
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
	repo, remote = testrepo.New(t, "a.txt", "a\n"), t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	git(t, repo, "remote", "add", "origin", remote)
	if err := gitremote.Push(t.Context(), repo, "HEAD:refs/heads/main"); err != nil {
		t.Fatal(err)
	}
	return repo, remote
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
	if !ok || !refused.Moved || refused.Rule {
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
	if !ok || !refused.Rule || refused.Moved {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(refused.Output, "main takes pull requests only") {
		t.Errorf("the sentence of the remote is missing: %q", refused.Output)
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
