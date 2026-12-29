// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// answers are what this package says of the work in dir and the branch main.
func answers(t *testing.T, dir string) string {
	t.Helper()
	main := gitbranch.Local("main")
	fork, err := gitbranch.Fork(t.Context(), dir, "HEAD", main)
	if err != nil {
		t.Fatal(err)
	}
	has, err := gitbranch.Has(t.Context(), dir, "HEAD", main)
	if err != nil {
		t.Fatal(err)
	}
	mine, theirs, err := gitbranch.Apart(t.Context(), dir, "HEAD", main)
	if err != nil {
		t.Fatal(err)
	}
	missing, err := gitbranch.Missing(t.Context(), dir, main)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s %v %d %d %d", fork, has, mine, theirs, missing)
}

// Git is not started again for what it has said of the same commits, and it is for others.
func TestHistory_IsAskedOnce(t *testing.T) {
	repo, work := withWork(t)
	start := git(t, repo, "rev-parse", "HEAD")
	withoutGit := func(name, want string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", "")
			if got := answers(t, work); got != want {
				t.Errorf("without git the answers are %q, want %q", got, want)
			}
		})
	}
	withoutGit("nothing is committed", start+" true 0 0 0")
	commit(t, repo, "b.txt", "of the person\n")
	commit(t, work, "mine.txt", "mine\n")
	want := start + " false 1 1 1"
	if got := answers(t, work); got != want {
		t.Errorf("the answers are %q, want %q", got, want)
	}
	withoutGit("both have a commit", want)
	git(t, work, "merge", "-q", "-m", "merge", "main")
	want = git(t, repo, "rev-parse", "main") + " true 2 0 0"
	if got := answers(t, work); got != want {
		t.Errorf("after a merge, the answers are %q, want %q", got, want)
	}
}

// A repository that was cloned with a limit can get the rest later, and then two branches have a
// commit in common that they did not have before.
func TestHistory_ThatBecomesLonger(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	start := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "b.txt", "of the person\n")
	commit(t, work, "mine.txt", "mine\n")
	short := filepath.Join(t.TempDir(), "short")
	git(t, repo, "clone", "-q", "--depth=1", "--no-single-branch", "file://"+filepath.ToSlash(repo), short)
	main, its := gitbranch.Remote("main"), gitbranch.Remote("work")
	if fork, err := gitbranch.Fork(t.Context(), short, its, main); err == nil {
		t.Errorf("without the first commit they have %s in common", fork)
	}
	git(t, short, "fetch", "-q", "--unshallow")
	if fork, err := gitbranch.Fork(t.Context(), short, its, main); err != nil || fork != start {
		t.Errorf("they have %q in common, %v, want %s", fork, err, start)
	}
}

// A name of nothing is an error, and not an answer.
func TestHistory_OfNothing(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "a.txt", "a")
	const none = "refs/heads/none"
	if _, err := gitbranch.Fork(t.Context(), repo, "HEAD", none); err == nil {
		t.Error("the branch leaves one that is not there")
	}
	if _, err := gitbranch.Has(t.Context(), repo, none, "HEAD"); err == nil {
		t.Error("a branch that is not there has a commit or not")
	}
	if _, _, err := gitbranch.Apart(t.Context(), repo, none, "HEAD"); err == nil {
		t.Error("a branch that is not there is apart from another one")
	}
	if _, err := gitbranch.Missing(t.Context(), repo, none); err == nil {
		t.Error("a branch that is not there has commits or not")
	}
}
