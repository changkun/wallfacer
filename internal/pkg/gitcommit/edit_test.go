// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitcommit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// shout writes the word "say" in capitals in every file below specs, and moves a file.
var shout = Edit{
	Paths: []string{"specs"},
	Moved: map[string]string{"specs/old.md": "specs/there/new.md"},
	Texts: func(texts map[string]string) map[string]string {
		after := map[string]string{}
		for path, text := range texts {
			if path == "specs/old.md" {
				path = "specs/there/new.md"
			}
			if next := strings.ReplaceAll(text, "say", "SAY"); next != text {
				after[path] = next
			}
		}
		return after
	},
}

// onDisk makes the edit to the files in dir, as a caller does before the commit.
func (e Edit) onDisk(t *testing.T, dir string) {
	t.Helper()
	texts := map[string]string{}
	err := filepath.WalkDir(filepath.Join(dir, "specs"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		texts[filepath.ToSlash(rel)] = read(t, dir, rel)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for from, to := range e.Moved {
		write(t, dir, to, read(t, dir, from))
		if err := os.Remove(filepath.Join(dir, from)); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range e.Texts(texts) {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// The commit has the edit and not what the user has changed in the same files, which stays staged
// or edited as it was. That holds for a directory below the root of the repository as well.
func TestEditLeavesOutTheWorkOfTheUser(t *testing.T) {
	t.Parallel()
	for _, below := range []string{"", "sub"} {
		t.Run("in "+below, func(t *testing.T) {
			root := t.TempDir()
			testrepo.Init(t, root)
			dir := filepath.Join(root, below)
			write(t, dir, "specs/a.md", "say\r\n1\n2\n")
			write(t, dir, "specs/old.md", "say\n1\n2\n")
			write(t, dir, "specs/clean.md", "say\n")
			write(t, dir, "specs/not.md", "nothing\n")
			write(t, dir, "specs/gone.md", "say\n")
			git(t, root, "add", ".")
			git(t, root, "update-index", "--chmod=+x", filepath.ToSlash(filepath.Join(below, "specs/old.md")))
			git(t, root, "commit", "-qm", "seed")

			for _, path := range []string{"specs/a.md", "specs/old.md"} {
				write(t, dir, path, strings.Replace(read(t, dir, path), "1\n", "staged\n", 1))
				git(t, dir, "add", path)
				write(t, dir, path, strings.Replace(read(t, dir, path), "2\n", "edited\n", 1))
			}
			write(t, dir, "specs/not.md", "edited, and nothing\n")
			write(t, dir, "specs/new.md", "say\n")
			write(t, dir, "specs/added.md", "say\n")
			git(t, dir, "add", "specs/added.md")
			if err := os.Remove(filepath.Join(dir, "specs/gone.md")); err != nil {
				t.Fatal(err)
			}

			shout.onDisk(t, dir)
			changed, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "shout", nil, shout)
			slices.Sort(changed)
			if want := []string{"specs/a.md", "specs/clean.md", "specs/gone.md", "specs/old.md", "specs/there/new.md"}; err != nil || !slices.Equal(changed, want) {
				t.Errorf("changed = %q, err = %v, want %q", changed, err, want)
			}
			for spec, want := range map[string]string{
				"HEAD:./specs/a.md":         "SAY\r\n1\n2",
				"HEAD:./specs/there/new.md": "SAY\n1\n2",
				"HEAD:./specs/gone.md":      "SAY",
				":./specs/a.md":             "SAY\r\nstaged\n2",
				":./specs/there/new.md":     "SAY\nstaged\n2",
				":./specs/added.md":         "SAY",
			} {
				if got := git(t, dir, "show", spec); got != want {
					t.Errorf("%s = %q, want %q", spec, got, want)
				}
			}
			for path, want := range map[string]string{"specs/a.md": "SAY\r\nstaged\nedited\n", "specs/there/new.md": "SAY\nstaged\nedited\n", "specs/new.md": "SAY\n"} {
				if got := read(t, dir, path); got != want {
					t.Errorf("%s = %q, want %q", path, got, want)
				}
			}
			status := strings.ReplaceAll(git(t, root, "-c", "core.fileMode=false", "status", "--porcelain", "--no-renames"), " "+below+"/", " ")
			if want := "MM specs/a.md\nA  specs/added.md\n D specs/gone.md\n M specs/not.md\nMM specs/there/new.md\n?? specs/new.md"; status != want {
				t.Errorf("status:\n%s\nwant:\n%s", status, want)
			}
			if mode := git(t, dir, "ls-tree", "HEAD", "specs/there/new.md"); !strings.HasPrefix(mode, "100755 ") {
				t.Errorf("the file that moved is %q, want it to be a program as before", mode)
			}
		})
	}
}

// An edit to files that are in no commit yet makes none. What is staged has it.
func TestEditOfNewFiles(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "specs/old.md", "say\n")
	write(t, dir, "specs/staged.md", "say\n")
	git(t, dir, "add", "specs/staged.md")
	head := git(t, dir, "rev-parse", "HEAD")

	shout.onDisk(t, dir)
	if changed, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "shout", nil, shout); err != nil || changed != nil {
		t.Errorf("changed = %q, err = %v, want nothing", changed, err)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != head {
		t.Error("a commit was made")
	}
	want := " M edited.txt\nA  specs/staged.md\nM  staged.txt\n?? new.txt\n?? specs/there/"
	if got := git(t, dir, "status", "--porcelain"); got != want {
		t.Errorf("status:\n%s\nwant:\n%s", got, want)
	}

	empty := t.TempDir()
	testrepo.Init(t, empty)
	write(t, empty, "specs/a.md", "SAY\n")
	if _, err := FilesAndEdit(t.Context(), empty, workcopy.PersonOf(t.Context(), empty), "shout", nil, shout); err != nil {
		t.Errorf("in a repository without a commit: %v", err)
	}
	if got := git(t, empty, "status", "--porcelain"); got != "?? specs/" {
		t.Errorf("status:\n%s\nwant the new file", got)
	}
}

// Files that are taken as they are on disk and an edit to others are one commit.
func TestFilesAndEdit(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "specs/b.md", "say\n1\n")
	if _, err := commitFiles(t.Context(), dir, "b", []string{"specs/b.md"}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "specs/a.md", "written by the caller\n")
	write(t, dir, "specs/b.md", "SAY\nedited\n")
	changed, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "both", []string{"specs/a.md"}, shout)
	if err != nil || !slices.Equal(changed, []string{"specs/a.md", "specs/b.md"}) {
		t.Errorf("changed = %q, err = %v", changed, err)
	}
	if got := git(t, dir, "show", "HEAD:specs/b.md"); got != "SAY\n1" {
		t.Errorf("specs/b.md is committed as %q", got)
	}
	if got := git(t, dir, "status", "--porcelain"); got != " M edited.txt\n M specs/b.md\nM  staged.txt\n?? new.txt" {
		t.Errorf("status:\n%s", got)
	}
}

// TestNothingIsStaged has a user who has changed files and staged none of them, which is the usual
// case: the index of the user then is that of the last commit.
func TestNothingIsStaged(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "specs/b.md", "say\n")
	if _, err := commitFiles(t.Context(), dir, "b", []string{"specs/b.md"}); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "commit", "-qm", "what was staged")
	write(t, dir, "later.txt", "of the user\n")
	git(t, dir, "add", "--intent-to-add", "later.txt")
	write(t, dir, "specs/a.md", "written by the caller\n")
	write(t, dir, "specs/b.md", "SAY\n")
	changed, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "both", []string{"specs/a.md"}, shout)
	if err != nil || !slices.Equal(changed, []string{"specs/a.md", "specs/b.md"}) {
		t.Errorf("changed = %q, err = %v", changed, err)
	}
	// Unlike git status, this does not read a file whose time the index does not know.
	if got := git(t, dir, "diff-files", "--name-only"); got != "edited.txt\nlater.txt" {
		t.Errorf("the index is not that of the files:\n%s", got)
	}
	if got := git(t, dir, "show", "--name-only", "--format=", "HEAD"); got != "specs/a.md\nspecs/b.md" {
		t.Errorf("the commit holds %q", got)
	}
	if got := git(t, dir, "status", "--porcelain"); got != " M edited.txt\n A later.txt\n?? new.txt" {
		t.Errorf("status:\n%s", got)
	}
}

// TestAHookThatChangesAFile has one that formats what is committed, as many do. What it has added
// to the commit is not there as a change of the user afterwards.
func TestAHookThatChangesAFile(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	git(t, dir, "commit", "-qm", "what was staged")
	write(t, dir, ".git/hooks/pre-commit", "#!/bin/sh\necho formatted >> specs/a.md\ngit add specs/a.md\n")
	if err := os.Chmod(filepath.Join(dir, ".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "specs/a.md", "two\n")
	if _, err := commitFiles(t.Context(), dir, "x", []string{"specs/a.md"}); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "show", "HEAD:specs/a.md"); got != "two\nformatted" {
		t.Errorf("it is committed as %q", got)
	}
	if got := git(t, dir, "status", "--porcelain"); got != " M edited.txt\n?? new.txt" {
		t.Errorf("status:\n%s", got)
	}
}

// What an edit writes can follow from what it changes in a file that is taken from the disk, where
// the change is made already.
func TestEditOfATakenFile(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "door.md", "open\n")
	write(t, dir, "list.md", "the door is open\n")
	if _, err := commitFiles(t.Context(), dir, "seed", []string{"door.md", "list.md"}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "door.md", "shut\nwritten by the caller\n")
	write(t, dir, "list.md", "the door is shut\nedited\n")
	shut := Edit{Paths: []string{"door.md", "list.md"}, Texts: func(texts map[string]string) map[string]string {
		if texts["door.md"] != "open\n" {
			return nil // nothing to change
		}
		return map[string]string{"door.md": "shut\n", "list.md": "the door is shut\n"}
	}}
	if _, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "shut", []string{"door.md"}, shut); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"door.md": "shut\nwritten by the caller", "list.md": "the door is shut"} {
		if got := git(t, dir, "show", "HEAD:"+file); got != want {
			t.Errorf("%s is committed as %q, want %q", file, got, want)
		}
	}
}

// A commit that is refused changes nothing: not the index, and no file.
func TestEditRefusedByAHook(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "specs/a.md", "say\n")
	if _, err := commitFiles(t.Context(), dir, "say", []string{"specs/a.md"}); err != nil {
		t.Fatal(err)
	}
	rejectCommits(t, dir)
	write(t, dir, "specs/a.md", "SAY\n")
	if _, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "shout", nil, shout); err == nil || errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "no commits today") {
		t.Errorf("err = %v, want the words of the hook", err)
	}
	if got := git(t, dir, "status", "--porcelain"); got != " M edited.txt\n M specs/a.md\nM  staged.txt\n?? new.txt" {
		t.Errorf("status:\n%s", got)
	}
}

// An edit keeps the line breaks that are committed, whatever git is told to do with those on disk.
func TestEditKeepsLineBreaks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	write(t, dir, "specs/a.md", "say\r\n")
	if _, err := commitFiles(t.Context(), dir, "say", []string{"specs/a.md"}); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "core.autocrlf", "true")
	write(t, dir, "specs/a.md", "SAY\r\n")
	if _, err := FilesAndEdit(t.Context(), dir, workcopy.PersonOf(t.Context(), dir), "shout", nil, shout); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "show", "HEAD:specs/a.md"); got != "SAY\r" {
		t.Errorf("specs/a.md is committed as %q", got)
	}
	wantOnly(t, dir, "specs/a.md")
}

// An edit of a spec is committed at once while the person waits, so no step is taken that has
// nothing to do.
func TestEdit_WithFewStartsOfGit(t *testing.T) {
	dir := testrepo.New(t, "specs/old.md", "nothing\n")
	git(t, dir, "config", "gc.auto", "0") // else the commit starts some more
	git(t, dir, "config", "maintenance.auto", "false")
	by := workcopy.PersonOf(t.Context(), dir)
	for _, c := range []struct {
		name string
		want []string
	}{
		{"a file is moved", []string{"diff", "ls-files", "cat-file", "update-index", "diff", "commit"}},
		{"nothing changes", []string{"diff", "ls-files", "cat-file", "diff", "update-index"}},
	} {
		got := testrepo.Starts(t, func(t *testing.T) {
			if _, err := FilesAndEdit(t.Context(), dir, by, c.name, nil, shout); err != nil {
				t.Fatal(err)
			}
		})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: it took %q, want %q", c.name, got, c.want)
		}
	}
	if got := git(t, dir, "show", "--name-status", "--format=%s", "HEAD"); got != "a file is moved\n\nR100\tspecs/old.md\tspecs/there/new.md" {
		t.Errorf("the commit is %q", got)
	}
}
