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

// TestUndo has work with several commits come onto a branch in each of the ways
// that there are, and others go on after it.
func TestUndo(t *testing.T) {
	t.Parallel()
	for name, merge := range map[string][]string{
		"one after the other": {"merge", "-q", "--ff-only", "work"},
		"with a merge commit": {"merge", "-q", "--no-ff", "-m", "Merge work", "work"},
		"as one commit":       {"merge", "-q", "--squash", "work"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			before := everything(t, repo)
			from := git(t, repo, "rev-parse", "HEAD")
			commit(t, work, "a.txt", "changed")
			commit(t, work, "new.txt", "new")
			git(t, repo, merge...)
			if git(t, repo, "diff", "--cached", "--name-only") != "" {
				git(t, repo, "commit", "-q", "-m", "work")
			}
			to := git(t, repo, "rev-parse", "HEAD")
			commit(t, repo, "later.txt", "later")

			did, err := gitbranch.Undo(t.Context(), repo, from, to, "Take it back")
			if err != nil || !did {
				t.Fatalf("undone: %v, %v", did, err)
			}
			want := maps.Clone(before)
			want["later.txt"] = "later"
			if got := everything(t, repo); !maps.Equal(got, want) {
				t.Errorf("the files are %v, want %v", got, want)
			}
			if got := git(t, repo, "log", "-2", "--format=%s"); got != "Take it back\nchange later.txt" {
				t.Errorf("the last commits are %q", got)
			}

			tip := git(t, repo, "rev-parse", "HEAD")
			did, err = gitbranch.Undo(t.Context(), repo, from, to, "Again")
			if err != nil || did || git(t, repo, "rev-parse", "HEAD") != tip {
				t.Errorf("the second time: %v, %v", did, err)
			}
		})
	}
}

func TestUndo_Conflict(t *testing.T) {
	t.Parallel()
	repo, _ := withWork(t)
	from := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "new.txt", "new")
	to := commit(t, repo, "a.txt", "changed")
	tip := commit(t, repo, "a.txt", "changed again")
	before := everything(t, repo)
	did, err := gitbranch.Undo(t.Context(), repo, from, to, "Take it back")
	conflict, ok := errors.AsType[*gitbranch.Conflict](err)
	if did || !ok || !slices.Equal(conflict.Files, []string{"a.txt"}) {
		t.Fatalf("undone: %v, %v", did, err)
	}
	if !maps.Equal(everything(t, repo), before) || git(t, repo, "rev-parse", "HEAD") != tip {
		t.Error("the branch is not as it was")
	}
}
