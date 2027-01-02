// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package foldercopy_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// files is the content of a folder by path. A link is "-> " and its target, and
// a file that can be run begins with "#!".
type files map[string]string

func (f files) write(t *testing.T, dir string) {
	t.Helper()
	for name, content := range f {
		path := filepath.Join(dir, name)
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		if err == nil {
			err = os.RemoveAll(path)
		}
		if err != nil {
			t.Fatal(err)
		}
		if target, ok := strings.CutPrefix(content, "-> "); ok {
			err = os.Symlink(target, path)
		} else {
			mode := os.FileMode(0o644)
			if strings.HasPrefix(content, "#!") {
				mode = 0o755
			}
			err = os.WriteFile(path, []byte(content), mode)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// contents reads a folder, without the repository at its top.
func contents(t *testing.T, dir string) files {
	t.Helper()
	got := files{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		if path == filepath.Join(dir, ".git") {
			return filepath.SkipDir
		}
		name, _ := filepath.Rel(dir, path)
		name = filepath.ToSlash(name)
		switch {
		case d.IsDir():
			return nil
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			got[name] = "-> " + target
			return err
		}
		raw, err := os.ReadFile(path)
		got[name] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func remove(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// git runs git in a folder and returns what it prints.
var git = testrepo.Git

// made returns a folder with the files, and a copy of it.
func made(t *testing.T, f files) (folder, copied string) {
	t.Helper()
	folder, copied = t.TempDir(), filepath.Join(t.TempDir(), "task", "copy")
	f.write(t, folder)
	if err := foldercopy.Make(folder, copied); err != nil {
		t.Fatal(err)
	}
	return folder, copied
}

func compare(t *testing.T, copied, folder string) *foldercopy.Changes {
	t.Helper()
	c, err := foldercopy.Compare(copied, folder)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func want(t *testing.T, what, dir string, want files) {
	t.Helper()
	if got := contents(t, dir); !maps.Equal(got, want) {
		t.Errorf("%s has %q, want %q", what, got, want)
	}
}

func TestMake(t *testing.T) {
	f := files{"a": "1", "sub/b": "2", "run": "#!/bin/sh", "to": "-> a", ".env": "secret"}
	folder, copied := made(t, f)
	want(t, "the copy", copied, f)
	if !foldercopy.Is(copied) || foldercopy.Is(folder) {
		t.Errorf("Is(copy) = %v, Is(folder) = %v", foldercopy.Is(copied), foldercopy.Is(folder))
	}
	if status := git(t, copied, "status", "--porcelain"); status != "" {
		t.Errorf("the copy begins with changes: %s", status)
	}
	first, err := foldercopy.FirstCommit(t.Context(), copied)
	if err != nil || first != git(t, copied, "rev-parse", "HEAD") {
		t.Errorf("FirstCommit = %q, %v", first, err)
	}
	if c := compare(t, copied, folder); len(c.Clash) != 0 || c.Apply() != nil {
		t.Errorf("a copy without changes clashes: %q", c.Clash)
	}
	want(t, "the folder", folder, f)

	missing := filepath.Join(t.TempDir(), "copy")
	if err := foldercopy.Make(filepath.Join(folder, "nowhere"), missing); err == nil {
		t.Error("a folder that is not there was copied")
	}
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Error("half a copy is left")
	}
	files{".git": "gitdir: somewhere that is gone"}.write(t, folder)
	if err := foldercopy.Make(folder, missing); err == nil {
		t.Error("a folder in which git refuses to begin was copied")
	}
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a copy without a repository is left")
	}
}

// What only the work changed comes back, and what only a person changed stays.
func TestBringBack(t *testing.T) {
	folder, copied := made(t, files{
		"edited": "1", "removed": "1", "sub/gone": "1", "run": "1", "link": "-> edited", "was-file": "1", "was-dir/x": "1",
		"person-edits": "1", "person-removes": "1", "both-same": "1", "both-remove": "1",
	})
	remove(t, copied, "removed", "sub", "both-remove", "was-dir", "was-file")
	files{"edited": "2", "new": "2", "deep/er/new": "2", "run": "#!2", "link": "-> new", "was-file/x": "2", "both-same": "2", "was-dir": "2"}.write(t, copied)
	files{"person-edits": "3", "person-new": "3", "sub/person-new": "3", "both-same": "2"}.write(t, folder)
	remove(t, folder, "person-removes", "both-remove")
	git(t, copied, "add", "-A")
	git(t, copied, "commit", "-q", "-m", "work")

	c := compare(t, copied, folder)
	if len(c.Clash) != 0 {
		t.Fatalf("clash = %q", c.Clash)
	}
	for range 2 { // the second time there is nothing left to do
		if err := c.Apply(); err != nil {
			t.Fatal(err)
		}
		want(t, "the folder", folder, files{
			"edited": "2", "new": "2", "deep/er/new": "2", "run": "#!2", "link": "-> new", "was-file/x": "2", "was-dir": "2",
			"person-edits": "3", "person-new": "3", "sub/person-new": "3", "both-same": "2",
		})
		c = compare(t, copied, folder)
	}
	if info, err := os.Stat(filepath.Join(folder, "run")); err != nil || runtime.GOOS != "windows" && info.Mode()&0o100 == 0 {
		t.Errorf("run cannot be run: %v, %v", info, err)
	}
}

// Repositories, submodules and vendored checkouts keep their own .git, and that
// of the copy does not reach the folder.
func TestRepositoriesStay(t *testing.T) {
	folder, copied := made(t, files{"a": "1", ".git/HEAD": "ref: refs/heads/main\n", ".git/config": "[core]\n", "vendor/x/.git": "gitdir: ../..", "vendor/x/y": "1"})
	before, err := os.ReadFile(filepath.Join(folder, ".git", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	files{"vendor/x/y": "2", "vendor/x/.git": "gitdir: elsewhere"}.write(t, copied)
	if err := compare(t, copied, folder).Apply(); err != nil {
		t.Fatal(err)
	}
	want(t, "the folder", folder, files{"a": "1", "vendor/x/.git": "gitdir: ../..", "vendor/x/y": "2"})
	if after, err := os.ReadFile(filepath.Join(folder, ".git", "HEAD")); err != nil || string(after) != string(before) {
		t.Errorf("the repository of the folder has changed: %q, %v", after, err)
	}
	if entries, err := os.ReadDir(filepath.Join(folder, ".git")); err != nil || len(entries) != 2 {
		t.Errorf("the repository of the folder has %v, %v", entries, err)
	}
}

// What comes into the copy after the work was compared is not brought back, and does not clash.
func TestOnly(t *testing.T) {
	folder, copied := made(t, files{"a": "1", "gone": "1", "both": "1"})
	files{"a": "work", "new": "work"}.write(t, copied)
	remove(t, copied, "gone")
	paths := compare(t, copied, folder).Paths()
	if want := []string{"a", "gone", "new"}; !slices.Equal(slices.Sorted(slices.Values(paths)), want) {
		t.Fatalf("the work has changed %q, want %q", paths, want)
	}

	files{"installed": "by a hook", "both": "by a hook"}.write(t, copied)
	files{"both": "person"}.write(t, folder)
	c := compare(t, copied, folder)
	c.Only(paths)
	if len(c.Clash) > 0 {
		t.Errorf("clash = %q", c.Clash)
	}
	if err := c.Apply(); err != nil {
		t.Fatal(err)
	}
	want(t, "the folder", folder, files{"a": "work", "new": "work", "both": "person"})

	files{"a": "person"}.write(t, folder)
	files{"a": "work again"}.write(t, copied)
	c = compare(t, copied, folder)
	if c.Only(paths); !slices.Equal(c.Clash, []string{"a"}) {
		t.Errorf("clash = %q, want the path that is asked for", c.Clash)
	}
}

// A path that both have changed is left as it is in the folder. Its version is
// handed to the copy, and what the copy makes of it is brought back.
func TestClash(t *testing.T) {
	folder, copied := made(t, files{"both": "1", "person-removes": "1", "work-removes": "1", "sub/both": "1", "fine": "1"})
	files{"both": "work", "person-removes": "work", "sub/both": "work", "new": "work", "fine": "work"}.write(t, copied)
	remove(t, copied, "work-removes")
	person := files{"both": "person", "work-removes": "person", "sub/both": "person", "new": "person", "fine": "1"}
	person.write(t, folder)
	remove(t, folder, "person-removes")

	c := compare(t, copied, folder)
	clash := []string{"both", "new", "person-removes", "sub/both", "work-removes"}
	if !slices.Equal(c.Clash, clash) {
		t.Fatalf("clash = %q, want %q", c.Clash, clash)
	}
	theirs, err := c.TakeTheirs()
	if err != nil {
		t.Fatal(err)
	}
	want(t, "the folder", folder, person)
	for i, theirs := range theirs {
		if theirs.Path != clash[i] {
			t.Errorf("version %d is of %q, want %q", i, theirs.Path, clash[i])
		}
		if theirs.Path == "person-removes" {
			if theirs.At != "" {
				t.Errorf("a file that is gone is at %q", theirs.At)
			}
			continue
		}
		if raw, err := os.ReadFile(filepath.Join(copied, theirs.At)); err != nil || string(raw) != "person" {
			t.Errorf("their version of %s is %q, %v", theirs.Path, raw, err)
		}
	}
	if status := git(t, copied, "status", "--porcelain", "-uall"); strings.Contains(status, "theirs") {
		t.Errorf("their versions are part of the work: %s", status)
	}

	files{"both": "together", "new": "together", "sub/both": "person"}.write(t, copied)
	files{"new": "person again"}.write(t, folder)
	c = compare(t, copied, folder)
	if !slices.Equal(c.Clash, []string{"new"}) {
		t.Fatalf("clash = %q, want only the one that has changed again", c.Clash)
	}
	if _, err := c.TakeTheirs(); err != nil {
		t.Fatal(err)
	}
	if err := compare(t, copied, folder).Apply(); err != nil {
		t.Fatal(err)
	}
	want(t, "the folder", folder, files{"both": "together", "new": "together", "person-removes": "work", "sub/both": "person", "fine": "work"})
}

func TestApplyNoticesAChange(t *testing.T) {
	folder, copied := made(t, files{"a": "1", "b": "1"})
	files{"a": "work"}.write(t, copied)
	remove(t, copied, "b")
	for _, name := range []string{"a", "b"} {
		files{"a": "1", "b": "1"}.write(t, folder)
		c := compare(t, copied, folder)
		files{name: "person"}.write(t, folder)
		if err := c.Apply(); !errors.Is(err, foldercopy.ErrChanged) {
			t.Errorf("Apply = %v after a change to %s", err, name)
		}
		if got := contents(t, folder)[name]; got != "person" {
			t.Errorf("%s = %q, want what the person wrote", name, got)
		}
	}
}

// Without its record a copy does not know what its work is, and nothing is brought back.
func TestCopyWithoutARecord(t *testing.T) {
	folder, copied := made(t, files{"a": "1"})
	files{"a": "work"}.write(t, copied)
	if !foldercopy.IsRecorded(copied) {
		t.Error("a new copy does not know what it was made from")
	}
	remove(t, copied, ".git/wallfacer-folder.json")
	if _, err := foldercopy.Compare(copied, folder); !errors.Is(err, fs.ErrNotExist) || foldercopy.IsRecorded(copied) {
		t.Errorf("compared with what nobody has written down: %v", err)
	}
	if err := foldercopy.Record(copied, folder); err != nil {
		t.Fatal(err)
	}
	if err := compare(t, copied, folder).Apply(); err != nil {
		t.Error(err)
	}
	want(t, "the folder", folder, files{"a": "work"})
}

// A folder that cannot be read is an error, and not a folder without files: every
// file would count as removed.
func TestWhatCannotBeRead(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	copied := filepath.Join(t.TempDir(), "copy")
	if err := foldercopy.Make(gone, copied); err == nil {
		t.Error("made a copy of a folder that is gone")
	}
	if _, err := os.Lstat(copied); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("half a copy is left: %v", err)
	}

	files{"a": "1"}.write(t, filepath.Dir(copied))
	if err := foldercopy.Make(t.TempDir(), filepath.Join(filepath.Dir(copied), "a", "copy")); err == nil {
		t.Error("made a copy below a file")
	}

	folder, copied := made(t, files{"a": "1"})
	if _, err := foldercopy.Compare(copied, gone); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("compared with a folder that is gone: %v", err)
	}
	if _, err := foldercopy.Compare(gone, folder); err == nil {
		t.Error("compared a copy that is gone")
	}
	if _, err := foldercopy.FirstCommit(t.Context(), folder); err == nil || !strings.Contains(err.Error(), folder) {
		t.Errorf("the first commit of a folder that is no copy: %v", err)
	}
	files{".git/wallfacer-folder.json": `{"a":`}.write(t, copied)
	if _, err := foldercopy.Compare(copied, folder); err == nil || !strings.Contains(err.Error(), "wallfacer-folder.json") {
		t.Errorf("compared with half a record: %v", err)
	}
	remove(t, copied, ".git/wallfacer-folder.json")
	files{".git/wallfacer-folder.json/x": ""}.write(t, copied)
	if _, err := foldercopy.Compare(copied, folder); err == nil || !strings.Contains(err.Error(), "wallfacer-folder.json") {
		t.Errorf("compared with a record that cannot be read: %v", err)
	}
	remove(t, copied, ".git/wallfacer-folder.json", ".git/HEAD")
	if _, err := foldercopy.Compare(copied, folder); err == nil {
		t.Error("compared a copy without a record and without a repository")
	}
	want(t, "the folder", folder, files{"a": "1"})
}

// Work that cannot be brought back stays in the copy, and the folder keeps whole
// files only.
func TestApplyThatFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(t *testing.T, folder, copied string)
	}{
		{"the file of the copy is gone", func(t *testing.T, _, copied string) { remove(t, copied, "b") }},
		{"something of the person is where the file is prepared", func(t *testing.T, folder, _ string) {
			files{".wallfacer-b/theirs": "person"}.write(t, folder)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder, copied := made(t, files{"a": "1", "b": "1"})
			files{"a": "work", "b": "work"}.write(t, copied)
			c := compare(t, copied, folder)
			tc.spoil(t, folder, copied)
			if err := c.Apply(); err == nil || !strings.Contains(err.Error(), "bring back b") {
				t.Errorf("Apply = %v", err)
			}
			if got := contents(t, folder); got["a"] != "work" || got["b"] != "1" {
				t.Errorf("the folder has %q", got)
			}
		})
	}
}

// The other version of a file is asked for again when the folder is read, and one
// that cannot be copied is no answer.
func TestTakeTheirsThatFails(t *testing.T) {
	folder, copied := made(t, files{"both": "1"})
	files{"both": "work", ".git/theirs": "in the way"}.write(t, copied)
	files{"both": "person"}.write(t, folder)
	c := compare(t, copied, folder)
	if _, err := c.TakeTheirs(); err == nil || !strings.Contains(err.Error(), "both") {
		t.Errorf("TakeTheirs = %v", err)
	}
	if again := compare(t, copied, folder); !slices.Equal(again.Clash, []string{"both"}) {
		t.Errorf("clash = %q after the other version could not be copied", again.Clash)
	}
	remove(t, copied, ".git/theirs")
	const record = ".git/wallfacer-folder.json"
	before, err := os.ReadFile(filepath.Join(copied, record))
	if err != nil {
		t.Fatal(err)
	}
	remove(t, copied, record)
	files{record + "/x": ""}.write(t, copied) // no file takes the place of a folder
	if _, err := c.TakeTheirs(); err == nil || !strings.Contains(err.Error(), "record") {
		t.Errorf("TakeTheirs = %v although it could not record what it took", err)
	}
	remove(t, copied, record)
	files{record: string(before)}.write(t, copied)
	if again := compare(t, copied, folder); !slices.Equal(again.Clash, []string{"both"}) {
		t.Errorf("clash = %q after the other version could not be recorded", again.Clash)
	}
	remove(t, folder, ".")
	if _, err := c.TakeTheirs(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("TakeTheirs of a folder that is gone = %v", err)
	}
}
