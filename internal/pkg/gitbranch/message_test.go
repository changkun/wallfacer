// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
)

func messages(t *testing.T, dir string, revs ...string) string {
	t.Helper()
	return git(t, dir, append([]string{"log", "--topo-order", "--format=%B%x7c"}, revs...)...)
}

// reword has the messages of the commits that none of others has changed in place.
func reword(t *testing.T, worktree string, others []string, change func(messages []string)) error {
	t.Helper()
	messages, err := gitbranch.Messages(t.Context(), worktree, others)
	if err != nil {
		t.Fatal(err)
	}
	change(messages)
	return gitbranch.Reword(t.Context(), worktree, others, messages)
}

// Reword changes what the commits say, and nothing else of them or of the working copy.
func TestReword(t *testing.T) {
	repo, worktree := withWork(t)
	base := git(t, repo, "rev-parse", "main")
	commit(t, worktree, "b.txt", "b")
	git(t, worktree, "-c", "user.name=Kim Lee", "-c", "user.email=kim@example.com", "commit", "-q", "--allow-empty", "--date=2020-02-03T04:05:06+0100", "-m", "by somebody else")
	write(t, worktree, "a.txt", "not committed")
	write(t, worktree, "c.txt", "staged")
	git(t, worktree, "add", "c.txt")
	before, tree := everything(t, worktree), git(t, worktree, "rev-parse", "HEAD^{tree}")

	mark := func(messages []string) {
		for i, end := range []string{"\n\nearlier", "\n\nlast"} {
			messages[i] = strings.TrimSuffix(messages[i], end) + end
		}
	}
	if err := reword(t, worktree, []string{base}, mark); err != nil {
		t.Fatal(err)
	}
	if got, want := messages(t, worktree, base+"..HEAD"), "by somebody else\n\nlast\n|\nchange b.txt\n\nearlier\n|"; got != want {
		t.Errorf("the commits say %q, want %q", got, want)
	}
	if got, want := git(t, worktree, "log", "-1", "--format=%an <%ae> %aI"), "Kim Lee <kim@example.com> 2020-02-03T04:05:06+01:00"; got != want {
		t.Errorf("the author is %s, want %s", got, want)
	}
	if git(t, worktree, "rev-parse", "HEAD^{tree}") != tree || git(t, worktree, "rev-parse", "work") != git(t, worktree, "rev-parse", "HEAD") {
		t.Error("the files of the commit are others, or the branch did not move along")
	}
	if after := everything(t, worktree); !maps.Equal(after, before) {
		t.Errorf("the working copy has changed: %v, was %v", after, before)
	}

	// What says it already stays the commit that it is.
	tip := git(t, worktree, "rev-parse", "HEAD")
	if err := reword(t, worktree, []string{base}, mark); err != nil {
		t.Fatal(err)
	}
	if err := gitbranch.Reword(t.Context(), worktree, []string{base}, []string{"only one"}); err == nil || !strings.Contains(err.Error(), "1 messages for the 2 commits") {
		t.Errorf("a message is missing, and the error is %v", err)
	}
	if now := git(t, worktree, "rev-parse", "HEAD"); now != tip {
		t.Errorf("the commits were made again without a reason: %s, was %s", now, tip)
	}
}

// What others have stays as it is, on each side of a merge.
func TestReword_LeavesWhatOthersHave(t *testing.T) {
	repo, worktree := withWork(t)
	commit(t, worktree, "b.txt", "b")
	published := git(t, worktree, "rev-parse", "HEAD")
	commit(t, worktree, "c.txt", "c")
	theirs := commit(t, repo, "d.txt", "d")
	git(t, worktree, "merge", "-q", "-m", "Merge main", "main")
	if err := reword(t, worktree, []string{theirs, published}, func(messages []string) {
		messages[0] += "?"
		messages[1] += "!"
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := messages(t, worktree, "HEAD", "--not", theirs, published), "Merge main!\n|\nchange c.txt?\n|"; got != want {
		t.Errorf("the commits say %q, want %q", got, want)
	}
	for _, commit := range []string{theirs, published} {
		if has, err := gitbranch.Has(t.Context(), worktree, "HEAD", commit); err != nil || !has {
			t.Errorf("the branch has lost %s: %v", commit, err)
		}
	}
	if got := strings.Fields(git(t, worktree, "log", "-1", "--format=%P")); len(got) != 2 {
		t.Errorf("the merge has the parents %v", got)
	}
}

// A person who signs their commits signs these as well.
func TestReword_SignsAsThePersonDoes(t *testing.T) {
	repo, worktree := withWork(t)
	commit(t, worktree, "b.txt", "b")
	git(t, worktree, "config", "commit.gpgsign", "true")
	git(t, worktree, "config", "gpg.program", filepath.Join(t.TempDir(), "no-such-program"))
	tip := git(t, worktree, "rev-parse", "HEAD")
	err := reword(t, worktree, []string{git(t, repo, "rev-parse", "main")}, func(messages []string) { messages[0] += "!" })
	if err == nil || git(t, worktree, "rev-parse", "HEAD") != tip {
		t.Errorf("the commit was made without a signature: %v", err)
	}
}

func TestPerson(t *testing.T) {
	repo, _ := withWork(t)
	if got, want := gitbranch.Person(t.Context(), repo), git(t, repo, "log", "-1", "--format=%cn"); got != want {
		t.Errorf("the person is %q, want %q", got, want)
	}
	if got := gitbranch.Person(t.Context(), filepath.Join(repo, "nothing")); got != "" {
		t.Errorf("a folder that is not there has %q", got)
	}
}
