// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitcommit

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/workcopy"
)

// failsWithoutATrace calls everything that reads or changes a repository, and holds that it returns an
// error and leaves the files and the last commit alone. A caller that got none would tell the person
// that nothing had changed, or that a commit was made.
func failsWithoutATrace(t *testing.T, dir string, before Snapshot, calls ...string) {
	t.Helper()
	head := read(t, dir, ".git/refs/heads/main")
	edit := Edit{Paths: []string{"specs/a.md"}, Texts: func(map[string]string) map[string]string {
		return map[string]string{"specs/a.md": "edited\n"}
	}}
	all := map[string]func() error{
		"changed": func() error { _, err := Changed(t.Context(), dir); return err },
		"take":    func() error { _, err := Take(t.Context(), dir, "specs"); return err },
		"written": func() error { _, err := before.Written(t.Context(), dir); return err },
		"files":   func() error { _, err := Files(t.Context(), dir, "no", []string{"edited.txt"}); return err },
		"edit": func() error {
			_, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "no", nil, edit)
			return err
		},
		"revert": func() error { _, err := Revert(t.Context(), dir, "HEAD", "no"); return err },
	}
	for _, name := range calls {
		if err := all[name](); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if got := read(t, dir, ".git/refs/heads/main"); got != head {
		t.Errorf("the branch is at %s, want it where it was, at %s", got, head)
	}
	if got := read(t, dir, "edited.txt") + read(t, dir, "specs/a.md"); got != "two\none\n" {
		t.Errorf("the files have %q now", got)
	}
}

func TestARepositoryThatCannotBeRead(t *testing.T) {
	t.Parallel()
	taken := func(t *testing.T, dir string) Snapshot {
		s, err := Take(t.Context(), dir, "specs")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	t.Run("the index is damaged", func(t *testing.T) {
		t.Parallel()
		dir := newRepo(t)
		before := taken(t, dir)
		write(t, dir, ".git/index", "this is no index of git, and long enough to be read as one")
		failsWithoutATrace(t, dir, before, "changed", "take", "written", "files", "edit", "revert")
	})
	t.Run("another git holds the index", func(t *testing.T) {
		t.Parallel()
		dir := newRepo(t)
		before := taken(t, dir)
		write(t, dir, ".git/index.lock", "")
		failsWithoutATrace(t, dir, before, "files", "edit", "revert")
	})
	t.Run("the text of a file is lost", func(t *testing.T) {
		t.Parallel()
		dir := newRepo(t)
		before := taken(t, dir)
		hash := git(t, dir, "rev-parse", "HEAD:specs/a.md")
		if err := os.Remove(filepath.Join(dir, ".git", "objects", hash[:2], hash[2:])); err != nil {
			t.Fatal(err)
		}
		failsWithoutATrace(t, dir, before, "edit")
	})
}

func TestChanged(t *testing.T) {
	t.Parallel()
	if n, err := Changed(t.Context(), newRepo(t)); err != nil || n != 3 {
		t.Errorf("%d files, %v, want the 3 that the user has changed", n, err)
	}
	if n, err := Changed(t.Context(), t.TempDir()); err != nil || n != 0 {
		t.Errorf("%d files, %v outside of a repository, want none", n, err)
	}
}

func TestRevertOfWhatIsNotThere(t *testing.T) {
	t.Parallel()
	if _, err := Revert(t.Context(), t.TempDir(), "HEAD", "undo"); err == nil {
		t.Error("no error outside of a repository")
	}
	dir := newRepo(t)
	if _, err := Revert(t.Context(), dir, "0123456789", "undo"); err == nil {
		t.Error("no error for a commit that does not exist")
	}
	if status := git(t, dir, "status", "--porcelain"); status != userWork {
		t.Errorf("status:\n%s\nwant:\n%s", status, userWork)
	}
}
