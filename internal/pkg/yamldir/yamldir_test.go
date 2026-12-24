// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package yamldir

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// notes is a kind whose files hold "slug: text".
var notes = Kind[string]{
	Label: "notes",
	Parse: func(body []byte) (string, string, error) {
		slug, text, ok := strings.Cut(strings.TrimSpace(string(body)), ": ")
		if !ok {
			return "", "", errors.New("no colon")
		}
		return slug, text, nil
	},
	Reserved: func(slug string) bool { return slug == "built-in" },
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestLoadLeavesOutBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.yaml": "first: 1", "b.YML": "second: 2", "README.md": "not a definition",
		"c.yaml": "no", "d.yaml": "Bad_Slug: 3", "e.yaml": "built-in: 4", "f.yaml": "first: 5", "g.yaml": ": 6",
	})
	if err := os.Mkdir(filepath.Join(dir, "sub.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"c.yaml": "no colon", "d.yaml": "not kebab-case", "e.yaml": "built in",
		"f.yaml": "already defined in a.yaml", "g.yaml": "slug is required",
	}
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "h.yaml")); err == nil {
		want["h.yaml"] = "h.yaml"
	}

	got, problems, err := notes.Load(dir)
	if err != nil || !slices.Equal(got, []string{"1", "2"}) {
		t.Errorf("Load = %q, %v; want the two sound definitions", got, err)
	}
	if len(problems) != len(want) {
		t.Errorf("problems = %v, want one for each of %v", problems, want)
	}
	for _, p := range problems {
		if reason := want[filepath.Base(p.Path)]; reason == "" || !strings.Contains(p.Err.Error(), reason) {
			t.Errorf("%s: %v, want %q", p.Path, p.Err, reason)
		}
	}
}

func TestLoadDirectory(t *testing.T) {
	for _, dir := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		if got, problems, err := notes.Load(dir); err != nil || len(got) != 0 || len(problems) != 0 {
			t.Errorf("Load(%q) = %v, %v, %v; want nothing", dir, got, problems, err)
		}
	}
	file := filepath.Join(t.TempDir(), "file")
	writeFiles(t, filepath.Dir(file), map[string]string{"file": ""})
	if _, _, err := notes.Load(file); err == nil || !strings.Contains(err.Error(), "read notes dir "+file) {
		t.Errorf("a file in place of the directory: err = %v, want one that names it", err)
	}
	if err := notes.Write(file, "x-1", []byte("x-1: 1")); err == nil {
		t.Error("Write into a file succeeded")
	}
	if err := notes.Remove(file, "x-1"); err == nil {
		t.Error("Remove from a file succeeded")
	}
}

func TestWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	if err := notes.Write(dir, "first", []byte("first: 1")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"broken.yaml": "no", "other.yaml": "renamed: 2"})

	// A definition keeps its file, whatever its name is.
	if err := notes.Write(dir, "renamed", []byte("renamed: 3")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "other.yaml")); got != "renamed: 3" {
		t.Errorf("other.yaml = %q, want the new text", got)
	}
	if got, _, err := notes.Load(dir); err != nil || !slices.Equal(got, []string{"1", "3"}) {
		t.Errorf("Load = %q, %v", got, err)
	}

	// What must not be written leaves every file as it was.
	for name, tc := range map[string]struct{ slug, body string }{
		"unsound":      {"first", "no"},
		"other slug":   {"first", "second: 1"},
		"reserved":     {"built-in", "built-in: 1"},
		"outside":      {"../out", "../out: 1"},
		"broken file":  {"broken", "broken: 1"},
		"foreign file": {"other", "other: 1"},
	} {
		err := notes.Write(dir, tc.slug, []byte(tc.body))
		if err == nil || errors.Is(err, ErrFileTaken) != strings.HasSuffix(name, "file") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for name, want := range map[string]string{"first.yaml": "first: 1", "broken.yaml": "no", "other.yaml": "renamed: 3"} {
		if got := readFile(t, filepath.Join(dir, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestWriteIntoAReadOnlyDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the directory cannot be made read-only")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if err := notes.Write(dir, "first", []byte("first: 1")); err == nil || !strings.Contains(err.Error(), "write ") {
		t.Errorf("err = %v, want the write failure", err)
	}
	if err := notes.Write(filepath.Join(dir, "sub"), "first", []byte("first: 1")); err == nil || !strings.Contains(err.Error(), "mkdir ") {
		t.Errorf("err = %v, want the mkdir failure", err)
	}
}

func TestRemove(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"first.yaml": "first: 1", "file.yaml": "second: 2", "broken.yaml": "no"})
	for _, slug := range []string{"second", "broken", "file", "missing"} {
		if err := notes.Remove(dir, slug); err != nil {
			t.Errorf("Remove(%s): %v", slug, err)
		}
	}
	if got, problems, err := notes.Load(dir); err != nil || !slices.Equal(got, []string{"1"}) || len(problems) != 0 {
		t.Errorf("Load = %q, %v, %v; want the first alone", got, problems, err)
	}

	// file.yaml defines third, so it is not the file of "file".
	writeFiles(t, dir, map[string]string{"file.yaml": "third: 3"})
	if err := notes.Remove(dir, "file"); err != nil {
		t.Error(err)
	}
	readFile(t, filepath.Join(dir, "file.yaml"))

	if err := notes.Remove(dir, "../outside"); err == nil || !strings.Contains(err.Error(), "invalid slug") {
		t.Errorf("a slug that leaves the directory: err = %v, want invalid slug", err)
	}
	// A directory with content under the entry's name cannot be removed.
	kept := filepath.Join(dir, "taken.yaml", "child")
	if err := os.MkdirAll(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := notes.Remove(dir, "taken"); err == nil {
		t.Error("removing an entry that could not be removed returned no error")
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("the directory's content is gone: %v", err)
	}
}
