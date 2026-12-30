// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package filecopy_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/filecopy"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// has checks the content and the mode of a file.
func has(t *testing.T, file, content string, mode fs.FileMode) {
	t.Helper()
	got, err := os.ReadFile(file)
	must(t, err)
	info, err := os.Stat(file)
	must(t, err)
	if string(got) != content || runtime.GOOS != "windows" && info.Mode() != mode {
		t.Errorf("%s has %q, %s, want %q, %s", file, got, info.Mode(), content, mode)
	}
}

func TestFolder(t *testing.T) {
	for name, path := range map[string]string{"with the program of the system": os.Getenv("PATH"), "without": ""} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", path)
			src, dst := t.TempDir(), filepath.Join(t.TempDir(), "in", "a", "copy")
			must(t, os.MkdirAll(filepath.Join(src, "one", ".two"), 0o755))
			must(t, os.Mkdir(filepath.Join(src, "empty"), 0o755))
			must(t, os.WriteFile(filepath.Join(src, "one", ".two", "text"), []byte("text"), 0o644))
			must(t, os.WriteFile(filepath.Join(src, "run"), []byte("run"), 0o755))
			must(t, os.WriteFile(filepath.Join(src, "to read"), nil, 0o444))
			must(t, os.Symlink("nowhere", filepath.Join(src, "link")))
			must(t, os.Symlink("one", filepath.Join(src, "folder")))
			must(t, filecopy.Folder(src, dst))
			has(t, filepath.Join(dst, "one", ".two", "text"), "text", 0o644)
			has(t, filepath.Join(dst, "run"), "run", 0o755)
			has(t, filepath.Join(dst, "to read"), "", 0o444)
			for link, want := range map[string]string{"link": "nowhere", "folder": "one"} {
				if target, err := os.Readlink(filepath.Join(dst, link)); err != nil || target != want {
					t.Errorf("%s leads to %q, %v, want %s", link, target, err, want)
				}
			}
			if entries, err := os.ReadDir(dst); err != nil || len(entries) != 6 {
				t.Errorf("the copy has %v, %v", entries, err)
			}
		})
	}
}

func TestFolder_ThatIsNone(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	must(t, os.WriteFile(file, nil, 0o600))
	for _, src := range []string{file, filepath.Join(dir, "none")} {
		dst := filepath.Join(dir, "copy")
		if err := filecopy.Folder(src, dst); err == nil {
			t.Errorf("%s was copied", src)
		}
		if _, err := os.Stat(dst); err == nil {
			t.Errorf("there is a copy of %s", src)
		}
	}
	if err := filecopy.Folder(dir, file); err == nil {
		t.Error("a folder was copied into a file")
	}
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	must(t, os.WriteFile(src, []byte("new"), 0o600))
	must(t, filecopy.File(src, dst, 0o640))
	has(t, dst, "new", 0o640)
	must(t, os.WriteFile(src, []byte("it"), 0o600))
	must(t, filecopy.File(src, dst, 0o600))
	has(t, dst, "it", 0o640)
	if err := filecopy.File(filepath.Join(dir, "none"), dst, 0o600); err == nil {
		t.Error("a file that is not there was copied")
	}
	has(t, dst, "it", 0o640)
	if err := filecopy.File(src, filepath.Join(dir, "none", "dst"), 0o600); err == nil {
		t.Error("a file was copied into a folder that is not there")
	}
}

// A part that cannot be read is not left out in silence.
func TestFolder_WithAPartThatCannotBeRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("every folder can be read here")
	}
	src := t.TempDir()
	closed := filepath.Join(src, "closed")
	must(t, os.Mkdir(closed, 0o000))
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) }) //nolint:gosec // it is removed next
	if err := filecopy.Folder(src, filepath.Join(t.TempDir(), "copy")); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("the copy ended with %v", err)
	}
}
