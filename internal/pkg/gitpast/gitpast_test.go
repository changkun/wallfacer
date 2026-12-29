// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitpast_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitpast"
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

// ask is what git answers, or what went wrong, with a git or without one.
func ask(t *testing.T, withGit bool, dir string, args ...string) (answer string, err error) {
	t.Helper()
	t.Run("asked", func(t *testing.T) {
		if !withGit {
			t.Setenv("PATH", "")
		}
		answer, err = gitpast.Ask(t.Context(), dir, args...)
	})
	return answer, err
}

func TestAsk(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	first := testrepo.Tip(t, repo, "HEAD")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", strings.Repeat("many words ", 10_000))
	second := testrepo.Tip(t, repo, "HEAD")
	git(t, repo, "checkout", "-q", "--orphan", "other")
	git(t, repo, "commit", "-q", "-m", "of another history")
	other := testrepo.Tip(t, repo, "HEAD")

	for name, c := range map[string]struct {
		args  []string
		want  string
		stays bool
	}{
		"an answer":        {[]string{"merge-base", first, second}, first + "\n", true},
		"that there is no": {[]string{"merge-base", first, other}, "", true},
		"with spaces":      {[]string{"log", "--format= %s ", first}, " init \n", true},
		"a long one":       {[]string{"log", "-1", "--format=%s", second}, strings.Repeat("many words ", 10_000)[:109_999] + "\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := ask(t, true, repo, c.args...); err != nil || got != c.want {
				t.Fatalf("git answers %.100q, %v, want %.100q", got, err, c.want)
			}
			got, err := ask(t, false, repo, c.args...)
			if stays := err == nil && got == c.want; stays != c.stays {
				t.Errorf("without git the answer is %.100q, %v", got, err)
			}
		})
	}
}

// What is wrong now can be right the next time.
func TestAsk_AfterAnError(t *testing.T) {
	repo, other := testrepo.New(t, "a.txt", "a\n"), testrepo.New(t, "b.txt", "b\n")
	commit := testrepo.Tip(t, other, "HEAD")
	if got, err := ask(t, true, repo, "rev-list", "--count", commit); err == nil {
		t.Errorf("git knows a commit that is not there: %q", got)
	}
	git(t, repo, "fetch", "-q", other)
	if got, err := ask(t, true, repo, "rev-list", "--count", commit); err != nil || got != "1\n" {
		t.Errorf("git answers %q, %v", got, err)
	}
}

// In a repository that was cloned with a limit a commit gets its parents later.
func TestAsk_WithoutAllOfTheHistory(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "second")
	short := filepath.Join(t.TempDir(), "short")
	git(t, repo, "clone", "-q", "--depth=1", "file://"+filepath.ToSlash(repo), short)
	last := testrepo.Tip(t, short, "HEAD")
	if got, err := ask(t, true, short, "rev-list", "--count", last); err != nil || got != "1\n" {
		t.Errorf("git counts %q, %v", got, err)
	}
	git(t, short, "fetch", "-q", "--unshallow")
	if got, err := ask(t, true, short, "rev-list", "--count", last); err != nil || got != "2\n" {
		t.Errorf("git counts %q, %v", got, err)
	}
}

// A person can have git read another commit in the place of one, such as to join two histories.
func TestAsk_AfterACommitWasReplaced(t *testing.T) {
	for _, refs := range []string{"files", "reftable"} {
		t.Run(refs, func(t *testing.T) {
			repo := testrepo.New(t, "a.txt", "a\n")
			first := testrepo.Tip(t, repo, "HEAD")
			testrepo.Commit(t, repo, "second", "third")
			last := testrepo.Tip(t, repo, "HEAD")
			if refs != "files" && exec.CommandContext(t.Context(), "git", "-C", repo, "refs", "migrate", "--ref-format="+refs).Run() != nil {
				t.Skip("this git has no tables")
			}
			if got, err := ask(t, true, repo, "rev-list", "--count", last); err != nil || got != "3\n" {
				t.Errorf("git counts %q, %v", got, err)
			}
			git(t, repo, "replace", "--graft", last, first)
			if got, err := ask(t, true, repo, "rev-list", "--count", last); err != nil || got != "2\n" {
				t.Errorf("git counts %q, %v", got, err)
			}
		})
	}
}

// ended is a context that ends while git runs.
type ended struct{ context.Context }

func (ended) Err() error { return context.Canceled }

// On Windows, a git that was killed because nobody waits any more ends with 1, as one that says no.
func TestAsk_WhenNobodyWaitsAnyMore(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	git(t, repo, "config", "alias.killed", "!exit 1")
	if got, err := gitpast.Ask(ended{t.Context()}, repo, "killed"); err == nil {
		t.Errorf("a git that was killed answers %q", got)
	}
	git(t, repo, "config", "alias.killed", "!echo yes")
	if got, err := ask(t, true, repo, "killed"); err != nil || got != "yes\n" {
		t.Errorf("git answers %q, %v", got, err)
	}
}

// Nothing is kept for a folder below the top one, whose repository is not looked for.
func TestAsk_InAFolderOfARepository(t *testing.T) {
	repo := testrepo.New(t, filepath.Join("sub", "a.txt"), "a\n")
	commit := testrepo.Tip(t, repo, "HEAD")
	if got, err := ask(t, true, filepath.Join(repo, "sub"), "rev-list", "--count", commit); err != nil || got != "1\n" {
		t.Errorf("git counts %q, %v", got, err)
	}
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	if got, err := ask(t, true, filepath.Join(repo, "sub"), "rev-list", "--count", commit); err == nil {
		t.Errorf("without a repository the answer is %q", got)
	}
}

// Git is asked again when one of the refs has changed, and not for any other.
func TestAskWith(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	git(t, repo, "tag", "v1")
	tags := func(t *testing.T) (string, error) {
		return gitpast.AskWith(t.Context(), repo, "refs/tags", "for-each-ref", "--format=%(refname:short)", "refs/tags")
	}
	want := func(when, want string, withGit bool) {
		t.Helper()
		t.Run(when, func(t *testing.T) {
			if !withGit {
				t.Setenv("PATH", "")
			}
			if got, err := tags(t); err != nil || got != want {
				t.Errorf("the tags are %q, %v, want %q", got, err, want)
			}
		})
	}
	want("asked", "v1\n", true)
	git(t, repo, "branch", "other")
	want("asked again", "v1\n", false)
	git(t, repo, "tag", "-a", "-m", "with a text", "v2")
	want("with one more", "v1\nv2\n", true)
	git(t, repo, "tag", "-d", "v1")
	want("with one less", "v2\n", true)
	want("asked at the end", "v2\n", false)

	if got, err := gitpast.AskWith(t.Context(), t.TempDir(), "refs/tags", "for-each-ref"); err == nil {
		t.Errorf("in no repository the answer is %q", got)
	}
}

// What git says while a ref changes can be about the refs before or after it.
func TestAskWith_WhileARefChanges(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	first := testrepo.Tip(t, repo, "HEAD")
	git(t, repo, "config", "alias.late", "!git update-ref refs/tags/v1 "+first+" && git for-each-ref refs/tags --format='%(refname:short)' && :")
	late := func() string {
		out, err := gitpast.AskWith(t.Context(), repo, "refs/tags", "late")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := late(); got != "v1\n" {
		t.Fatalf("git answers %q", got)
	}
	git(t, repo, "tag", "-d", "v1")
	git(t, repo, "config", "alias.late", "!echo none")
	if got := late(); got != "none\n" {
		t.Errorf("without the tag again, the answer is %q", got)
	}
}
