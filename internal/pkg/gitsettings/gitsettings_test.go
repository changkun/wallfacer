// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitsettings_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitsettings"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func of(t *testing.T, dir string) gitsettings.List {
	t.Helper()
	list, err := gitsettings.Of(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// aRepository returns a repository and the file with the settings of the person.
func aRepository(t *testing.T) (repo, account string) {
	t.Helper()
	account = filepath.Join(t.TempDir(), "account")
	write(t, account, "[test]\n\tname = "+filepath.ToSlash(account)+"\n") // unlike those of all other tests
	t.Setenv("GIT_CONFIG_GLOBAL", account)
	return testrepo.New(t, "a.txt", "a\n"), account
}

func TestOf(t *testing.T) {
	repo, account := aRepository(t)
	write(t, account, "[Person]\n\tName = Ada\n[flag \"With.Dots\"]\n\ton\n\toff = no\n")
	git(t, repo, "config", "person.email", "ada@example.com")
	git(t, repo, "config", "flag.With.Dots.off", "Yes")
	git(t, repo, "config", "test.lines", "one\ntwo")
	list := of(t, repo)
	for name, want := range map[string]string{"person.name": "Ada", "person.email": "ada@example.com", "Test.LINES": "one\ntwo", "flag.with.dots.off": "", "none.at.all": "", "none": ""} {
		if got := list.Value(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]bool{"flag.With.Dots.on": true, "flag.With.Dots.off": true, "person.name": false, "none.at.all": false} {
		if got := list.IsOn(name); got != want {
			t.Errorf("%s is on: %v", name, got)
		}
	}
	if got := list.All("flag.With.Dots.off"); !slices.Equal(got, []string{"no", "Yes"}) {
		t.Errorf("the values are %q", got)
	}
	if name, _ := list.Last("person.name"); name.Scope != "global" || name.Origin != account {
		t.Errorf("the name is of %+v", name)
	}
	if email, _ := list.Last("person.email"); email.Scope != "local" {
		t.Errorf("the address is of %+v", email)
	}
}

// Git is asked once, also for another repository with the same settings.
func TestOf_AsksGitOnce(t *testing.T) {
	repo, _ := aRepository(t)
	other := testrepo.New(t, "a.txt", "a\n")
	want := of(t, repo)
	t.Setenv("PATH", "")
	for _, dir := range []string{repo, other} {
		if got := of(t, dir); !slices.Equal(got, want) {
			t.Errorf("without git the settings are %v, want %v", got, want)
		}
	}
}

// A change is there at once, in whichever of the files it is.
func TestOf_AfterAChange(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, repo, account string){
		"of the repository": func(t *testing.T, repo, _ string) { git(t, repo, "config", "person.name", "Bob") },
		"of the account":    func(t *testing.T, _, account string) { write(t, account, "[person]\n\tname = Bob\n") },
		"of one working copy": func(t *testing.T, repo, _ string) {
			git(t, repo, "config", "extensions.worktreeConfig", "true")
			of(t, repo)
			git(t, repo, "config", "--worktree", "person.name", "Bob")
		},
		"of a file that the repository names": func(t *testing.T, repo, _ string) {
			more := filepath.Join(repo, ".git", "more")
			write(t, more, "[person]\n\tname = Eve\n")
			git(t, repo, "config", "include.path", "more")
			of(t, repo)
			write(t, more, "[person]\n\tname = Bob\n")
		},
		"of a file that the account names": func(t *testing.T, repo, account string) {
			more := account + ".more"
			write(t, more, "[person]\n\tname = Eve\n")
			write(t, account, "[include]\n\tpath = "+filepath.ToSlash(more)+"\n")
			of(t, repo)
			write(t, more, "[person]\n\tname = Bob\n")
		},
		"of the computer": func(t *testing.T, repo, account string) {
			all := account + ".all"
			write(t, all, "[person]\n\tname = Eve\n")
			t.Setenv("GIT_CONFIG_NOSYSTEM", "0")
			t.Setenv("GIT_CONFIG_SYSTEM", all)
			of(t, repo)
			write(t, all, "[person]\n\tname = Bob\n")
		},
		"of the environment": func(t *testing.T, _, _ string) {
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "person.name")
			t.Setenv("GIT_CONFIG_VALUE_0", "Bob")
		},
		"of the branch": func(t *testing.T, repo, account string) {
			write(t, account+".work", "[person]\n\tname = Bob\n")
			write(t, account, "[includeIf \"onbranch:work\"]\n\tpath = "+filepath.ToSlash(account)+".work\n")
			of(t, repo)
			git(t, repo, "checkout", "-q", "-b", "work")
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo, account := aRepository(t)
			if got := of(t, repo).Value("person.name"); got == "Bob" {
				t.Fatal("the name is there before the change")
			}
			change(t, repo, account)
			if got := of(t, repo).Value("person.name"); got != "Bob" {
				t.Errorf("the name is %q", got)
			}
		})
	}
}

// Two repositories can name a file in the same words, which is another one for each.
func TestOf_FilesBesideTheRepository(t *testing.T) {
	one, _ := aRepository(t)
	two := testrepo.New(t, "a.txt", "a\n")
	for repo, name := range map[string]string{one: "Ada", two: "Bob"} {
		write(t, filepath.Join(repo, ".git", "more"), "[person]\n\tname = "+name+"\n")
		git(t, repo, "config", "include.path", "more")
	}
	if got := of(t, one).Value("person.name") + " " + of(t, two).Value("person.name"); got != "Ada Bob" {
		t.Errorf("the names are %s", got)
	}
}

func TestOf_OutsideARepository(t *testing.T) {
	repo, _ := aRepository(t)
	in := filepath.Join(repo, "in")
	if err := os.Mkdir(in, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "config", "person.name", "Ada")
	if got := of(t, in).Value("person.name"); got != "Ada" {
		t.Errorf("in a folder of the repository the name is %q", got)
	}
	if got := of(t, t.TempDir()).Value("test.name"); got == "" {
		t.Error("outside a repository there are no settings of the person")
	}
	write(t, filepath.Join(repo, ".git", "config"), "[person\n")
	if list, err := gitsettings.Of(t.Context(), repo); err == nil {
		t.Errorf("of a damaged file the settings are %v", list)
	}
}
