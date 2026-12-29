// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
)

// wantIn checks that every commit is in the history of a working copy.
func wantIn(t *testing.T, dir string, commits ...string) {
	t.Helper()
	for _, c := range commits {
		if has, err := gitbranch.Has(t.Context(), dir, "HEAD", c); err != nil || !has {
			t.Errorf("%s (%s) is not on the branch (%v)", c, git(t, dir, "log", "-1", "--format=%s", c), err)
		}
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	git(t, repo, "config", "merge.ff", "only")
	mine := commit(t, work, "mine.txt", "mine")
	theirs := commit(t, repo, "theirs.txt", "theirs")
	for range 2 { // the second time there is nothing to do
		if err := gitbranch.Merge(t.Context(), work, theirs, "Merge main"); err != nil {
			t.Fatal(err)
		}
	}
	wantIn(t, work, mine, theirs)
	if got := git(t, work, "log", "-1", "--format=%s %p"); got != "Merge main "+git(t, work, "rev-parse", "--short", mine)+" "+git(t, work, "rev-parse", "--short", theirs) {
		t.Errorf("the last commit is %q", got)
	}
	git(t, repo, "merge", "-q", "--ff-only", "work")
	last := commit(t, repo, "more.txt", "more")
	if err := gitbranch.Merge(t.Context(), work, last, "Merge main"); err != nil || git(t, work, "rev-parse", "HEAD") != last {
		t.Errorf("a branch without commits of its own is not simply moved forward (%v)", err)
	}
}

// TestOnlyMerged compares the files of work before and after what others have done came in.
func TestOnlyMerged(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		theirs string   // the file that they change
		then   []string // what is done in the working copy
		change bool     // the files are changed as well
		only   bool
	}{
		"a rebase":             {"theirs.txt", []string{"rebase", "-q", "main"}, false, true},
		"a merge":              {"theirs.txt", []string{"merge", "-q", "--no-edit", "main"}, false, true},
		"a change besides":     {"theirs.txt", []string{"rebase", "-q", "main"}, true, false},
		"a conflict, resolved": {"mine.txt", []string{"rebase", "-q", "-X", "theirs", "main"}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			head := commit(t, work, "mine.txt", "mine")
			theirs := commit(t, repo, tt.theirs, "theirs")
			git(t, work, tt.then...)
			if tt.change {
				commit(t, work, "mine.txt", "mine again")
			}
			only, err := gitbranch.OnlyMerged(t.Context(), work, head, git(t, work, "rev-parse", head+"^{tree}"), theirs, git(t, work, "rev-parse", "HEAD^{tree}"))
			if err != nil || only != tt.only {
				t.Errorf("only merged: %v (%v), want %v", only, err, tt.only)
			}
		})
	}
}

func TestMerge_Conflict(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, work, "a.txt", "mine")
	theirs := commit(t, repo, "a.txt", "theirs")
	before, tip := everything(t, work), git(t, work, "rev-parse", "HEAD")
	err := gitbranch.Merge(t.Context(), work, theirs, "Merge main")
	conflict, ok := errors.AsType[*gitbranch.Conflict](err)
	if !ok || !slices.Equal(conflict.Files, []string{"a.txt"}) {
		t.Fatalf("the error is %v", err)
	}
	if !maps.Equal(everything(t, work), before) || git(t, work, "rev-parse", "HEAD") != tip {
		t.Error("the branch is not as it was")
	}
	if left, err := gitbranch.Unfinished(t.Context(), work); left != "" || err != nil {
		t.Errorf("%q is unfinished (%v)", left, err)
	}
}

func TestSupersede(t *testing.T) {
	t.Parallel()
	_, work := withWork(t)
	old := commit(t, work, "a.txt", "first try")
	git(t, work, "reset", "-q", "--hard", "HEAD~1")
	mine := commit(t, work, "a.txt", "second try")
	if err := gitbranch.Supersede(t.Context(), work, old, "Replace the first try"); err != nil {
		t.Fatal(err)
	}
	wantIn(t, work, old, mine)
	if got := read(t, work, "a.txt"); got != "second try" {
		t.Errorf("the file has %q", got)
	}
}

// Work was squashed onto main while its branch got one more commit in the same
// lines, and somebody else has changed main since.
func TestContinue(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, work, "a.txt", "one\nmine\nthree\n")
	done := commit(t, work, "b.txt", "mine")
	git(t, repo, "merge", "-q", "--squash", "work")
	git(t, repo, "commit", "-q", "-m", "squashed")
	onto := commit(t, repo, "theirs.txt", "theirs")
	commit(t, work, "a.txt", "one\nmine, better\nthree\n")
	if err := gitbranch.Continue(t.Context(), work, done, onto); err != nil {
		t.Fatal(err)
	}
	wantIn(t, work, done, onto)
	if got := git(t, work, "diff", "--name-only", onto, "HEAD"); got != "a.txt" {
		t.Errorf("the branch changes %q, want only a.txt", got)
	}
	if got := read(t, work, "a.txt"); got != "one\nmine, better\nthree\n" {
		t.Errorf("the file has %q", got)
	}
}

// Before is asked after each of the three ways in which a host merges.
func TestBefore(t *testing.T) {
	t.Parallel()
	for name, merge := range map[string]func(t *testing.T, repo string){
		"a merge commit": func(t *testing.T, repo string) { git(t, repo, "merge", "-q", "--no-ff", "-m", "merged", "work") },
		"one commit for all": func(t *testing.T, repo string) {
			git(t, repo, "merge", "-q", "--squash", "work")
			git(t, repo, "commit", "-q", "-m", "squashed")
		},
		"each commit again": func(t *testing.T, repo string) { git(t, repo, "cherry-pick", "main..work") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			commit(t, work, "mine.txt", "mine")
			head := commit(t, work, "a.txt", "mine")
			want := commit(t, repo, "theirs.txt", "theirs")
			merge(t, repo)
			merged := git(t, repo, "rev-parse", "HEAD")
			commit(t, repo, "later.txt", "later")
			if got, err := gitbranch.Before(t.Context(), repo, merged, head); err != nil || got != want {
				t.Errorf("main was at %s, want %s (%v)", got, want, err)
			}
		})
	}
}
