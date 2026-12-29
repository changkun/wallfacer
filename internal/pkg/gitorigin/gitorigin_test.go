// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitorigin_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestIsSet compares the answers with those of git. For settings as git writes them it is not
// started.
func TestIsSet(t *testing.T) {
	appended := func(text string) func(*testing.T, string) string {
		return func(t *testing.T, repo string) string {
			f, err := os.OpenFile(filepath.Join(repo, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
			if err == nil {
				_, err = f.WriteString(text)
			}
			if err != nil || f.Close() != nil {
				t.Fatal("the settings cannot be written", err)
			}
			return repo
		}
	}
	in := func(name, text string) func(*testing.T, string) string {
		return func(t *testing.T, repo string) string {
			path := filepath.Join(repo, ".git", name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			return repo
		}
	}
	commands := func(all ...[]string) func(*testing.T, string) string {
		return func(t *testing.T, repo string) string {
			for _, args := range all {
				git(t, repo, args...)
			}
			return repo
		}
	}
	const address = "https://example.com/a.git"
	for name, c := range map[string]struct {
		change func(t *testing.T, repo string) (dir string)
		reads  bool // without git
	}{
		"none":               {commands(), true},
		"one":                {commands([]string{"remote", "add", "origin", address}), true},
		"another one":        {commands([]string{"remote", "add", "upstream", address}), true},
		"of a short address": {commands([]string{"remote", "add", "origin", "acme:a.git"}, []string{"config", "url.https://example.com/.insteadOf", "acme:"}), true},
		"of the shorter one of two": {commands([]string{"remote", "add", "origin", "acme:a.git"}, []string{"config", "url.https://example.com/.insteadOf", "acme:"},
			[]string{"config", "url.https://example.com/of/.insteadOf", "acme"}, []string{"config", "url.https://example.com/push/.pushInsteadOf", "acme:a"}), true},
		"with two addresses":                  {commands([]string{"remote", "add", "origin", address}, []string{"config", "--add", "remote.origin.url", "https://example.com/b.git"}), true},
		"after its limits":                    {commands([]string{"config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"}, []string{"config", "remote.origin.url", address}), true},
		"without an address, and another one": {commands([]string{"config", "remote.origin.fetch", "x"}, []string{"remote", "add", "upstream", address}), false},
		"removed":                             {commands([]string{"remote", "add", "origin", address}, []string{"config", "branch.main.remote", "origin"}, []string{"config", "--unset", "remote.origin.url"}), false},
		"by hand":                             {appended("[Remote \"origin\"] URL=" + address + "\n"), false},
		"with a dot":                          {appended("[remote.origin]\n\turl = " + address + "\n"), false},
		"in a remark":                         {appended("# [remote \"origin\"]\n#\turl = " + address + "\n"), false},
		"in a value":                          {appended("[user]\n\temail = a\\\n[remote \"origin\"]\n\turl = b\n"), false},
		"in another file": {func(t *testing.T, repo string) string {
			in("more", "[remote \"origin\"]\n\turl = "+address+"\n")(t, repo)
			return appended("[include]\n\tpath = more\n")(t, repo)
		}, false},
		"of one working copy": {commands([]string{"config", "extensions.worktreeConfig", "true"}, []string{"config", "--worktree", "remote.origin.url", address}), false},
		"in an old file":      {in("remotes/origin", "URL: "+address+"\n"), false},
		"in an older file":    {in("branches/origin", address+"\n"), false},
		"of a working copy": {func(t *testing.T, repo string) string {
			git(t, repo, "remote", "add", "origin", address)
			dir := filepath.Join(t.TempDir(), "other")
			git(t, repo, "worktree", "add", "-q", "--detach", dir)
			return dir
		}, true},
		"of a folder inside": {func(t *testing.T, repo string) string {
			git(t, repo, "remote", "add", "origin", address)
			dir := filepath.Join(repo, "in")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			return dir
		}, false},
		"of no repository": {func(t *testing.T, _ string) string { return t.TempDir() }, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := c.change(t, testrepo.New(t, "a.txt", "a\n"))
			out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "remote", "get-url", "origin").Output()
			want := err == nil
			if got := gitorigin.IsSet(t.Context(), dir); got != want {
				t.Errorf("it has a remote: %t, want %t", got, want)
			}
			if got, want := gitorigin.Address(dir), strings.TrimSpace(string(out)); got != want {
				t.Errorf("the remote is at %q, want %q", got, want)
			}
			if !c.reads {
				return
			}
			t.Setenv("PATH", "")
			if got := gitorigin.IsSet(t.Context(), dir); got != want {
				t.Errorf("without git it has a remote: %t, want %t", got, want)
			}
			if got := gitorigin.Address(dir); name != "with two addresses" && got != strings.TrimSpace(string(out)) {
				t.Errorf("asked again, the remote is at %q, want %q", got, out)
			}
		})
	}
}
