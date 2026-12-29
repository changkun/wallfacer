// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testrepo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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

// A copy is a repository of its own, and git starts nothing in it that outlives
// the command.
func TestNew(t *testing.T) {
	first, second := testrepo.New(t, "a.txt", "one\n"), testrepo.New(t, "a.txt", "one\n")
	if err := os.WriteFile(filepath.Join(first, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, first, "commit", "-qam", "second")

	for dir, want := range map[string]string{first: "second\ninit", second: "init"} {
		if got := git(t, dir, "log", "--format=%s", "main"); got != want {
			t.Errorf("commits = %q, want %q", got, want)
		}
		if got := git(t, dir, "status", "--porcelain"); got != "" {
			t.Errorf("status = %q, want a clean repository", got)
		}
		if got := git(t, dir, "config", "--local", "maintenance.auto"); got != "false" {
			t.Errorf("maintenance.auto = %q, want false", got)
		}
	}
}

func TestInit_KeepsTheFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	testrepo.Init(t, dir)
	if got := git(t, dir, "status", "--porcelain"); got != "?? a.txt" {
		t.Errorf("status = %q, want the file as a new one", got)
	}
}

func TestAtHost(t *testing.T) {
	for _, readable := range []bool{true, false} {
		dir := testrepo.New(t, "a.txt", "one\n")
		testrepo.AtHost(t, dir, "git@example.com:acme/app.git", readable)
		if got := git(t, dir, "remote", "get-url", "origin"); got != "git@example.com:acme/app.git" {
			t.Errorf("the address is %s", got)
		}
		out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "ls-remote", "origin", "HEAD").CombinedOutput()
		if want := git(t, dir, "rev-parse", "HEAD"); (err == nil) != readable || strings.Contains(string(out), want) != readable {
			t.Errorf("readable %v: the host answers %q, %v", readable, out, err)
		}
	}
}

// The remote is one of its own, which takes what is pushed.
func TestPublish(t *testing.T) {
	for _, branch := range []string{"main", "team/work"} {
		dir := testrepo.New(t, "a.txt", "one\n")
		git(t, dir, "checkout", "-q", "-B", branch)
		origin := testrepo.Publish(t, dir)
		if got, want := git(t, dir, "rev-parse", "--symbolic-full-name", "@{upstream}"), "refs/remotes/origin/"+branch; got != want {
			t.Errorf("the branch follows %s, want %s", got, want)
		}
		git(t, dir, "commit", "-q", "--allow-empty", "-m", "second")
		if got := git(t, dir, "status", "-sb"); got != "## "+branch+"...origin/"+branch+" [ahead 1]" {
			t.Errorf("status = %q", got)
		}
		if want := git(t, dir, "rev-parse", "HEAD"); testrepo.Tip(t, dir, "HEAD") != want || testrepo.Tip(t, dir, branch) != want || testrepo.Tip(t, origin, branch) == want {
			t.Errorf("the branch here is not at %s, or the one of the remote is", want)
		}
		git(t, dir, "push", "-q", "origin", "HEAD")
		if got := git(t, origin, "log", "--format=%s", branch); got != "second\ninit" {
			t.Errorf("the remote has %q", got)
		}
		git(t, origin, "fsck", "--strict")
	}
}

// Git reads the settings as they were given, and the last value of each only.
// A server that reads the settings while a test changes them has to find a remote in them, or
// it asks the host again only an hour later. A file that is written into is empty for a moment.
func TestConfigure_PutsAWholeFileInPlace(t *testing.T) {
	dir := testrepo.New(t, "a.txt", "a")
	settings := func() os.FileInfo {
		info, err := os.Stat(filepath.Join(dir, ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	before := settings()
	// Windows looks up which file it is only when it is asked, and by then another one has its name.
	if !os.SameFile(before, before) {
		t.Fatal("the settings are not the same file as themselves")
	}
	testrepo.Configure(t, dir, "remote.origin.url", "https://example.com/a.git")
	if os.SameFile(before, settings()) {
		t.Error("the settings were written into the file that is there")
	}
}

func TestConfigure(t *testing.T) {
	dir := testrepo.New(t, "a.txt", "one\n")
	path, script := `C:\work\a.git`, "f() { echo \"$1\"; # not a remark\n}; f"
	testrepo.Configure(t, dir, "remote.origin.url", "first", "core.sshCommand", script, "remote.other.url", "stays")
	testrepo.Configure(t, dir, "remote.origin.url", path, "url."+path+".pushInsteadOf", "https://example.com/a.git")
	for name, want := range map[string]string{
		"remote.origin.url": path, "core.sshCommand": script, "remote.other.url": "stays",
		"url." + path + ".pushInsteadOf": "https://example.com/a.git", "core.autocrlf": "false",
	} {
		if got := git(t, dir, "config", "--get-all", name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
