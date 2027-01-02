// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package wholefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Windows does not replace a file that is open. Everywhere else this passes by itself.
func TestWrite_WhileSomebodyReads(t *testing.T) {
	for name, write := range map[string]func(*testing.T, string) error{
		"Write":     func(_ *testing.T, file string) error { return Write(file, []byte(`"new"`), 0o600) },
		"WriteJSON": func(_ *testing.T, file string) error { return WriteJSON(file, "new", 0o600) },
		"WriteSync": func(_ *testing.T, file string) error { return WriteSync(file, []byte(`"new"`), 0o600) },

		"WriteJSONSync": func(_ *testing.T, file string) error { return WriteJSONSync(file, "new", 0o600) },
		// Windows removes no folder that is open as a root, so the root goes before the folder of its test.
		"WriteIn": func(t *testing.T, file string) error {
			t.Helper()
			return WriteIn(rootAt(t, filepath.Dir(file)), filepath.Base(file), []byte(`"new"`), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "kept.json")
			if err := os.WriteFile(file, []byte(`"old"`), 0o600); err != nil {
				t.Fatal(err)
			}
			readFor(t, 50*time.Millisecond, file)
			if err := write(t, file); err != nil {
				t.Fatal(err)
			}
			if text, err := os.ReadFile(file); err != nil || string(text) != `"new"` {
				t.Errorf("the file has %q, %v", text, err)
			}
		})
	}
}

// Windows moves no folder in which a file is open.
func TestRename_WhileSomebodyReads(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	if err := os.Mkdir(from, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "a"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	readFor(t, 50*time.Millisecond, filepath.Join(from, "a"))
	if err := Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(filepath.Join(to, "a")); err != nil || string(text) != "a" {
		t.Errorf("the file has %q, %v", text, err)
	}
	if err := Rename(from, to); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder that is not there: %v", err)
	}
}

// rootAt returns a folder that no link leads out of.
func rootAt(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func TestWriteIn(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	root := rootAt(t, dir)
	if err := os.Mkdir(filepath.Join(dir, "in"), 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join("in", "a")
	if err := WriteIn(root, file, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(text) != "a" {
		t.Errorf("the file has %q, %v", text, err)
	}
	if info, err := os.Stat(filepath.Join(dir, file)); err != nil || runtime.GOOS != "windows" && info.Mode() != 0o644 {
		t.Errorf("the file is %v, %v", info, err)
	}
	if err := os.Symlink(out, filepath.Join(dir, "link")); err != nil {
		t.Skip("this computer makes no links: ", err)
	}
	if err := WriteIn(root, filepath.Join("link", "a"), []byte("a"), 0o644); err == nil {
		t.Error("a file was written out of the root")
	}
	if err := WriteIn(root, "in", nil, 0o644); err == nil {
		t.Error("a file is in the place of a folder")
	}
	for _, at := range []string{out, dir} {
		if left, err := filepath.Glob(filepath.Join(at, ".tmp-*")); err != nil || len(left) > 0 {
			t.Errorf("%v, %v is left", left, err)
		}
	}
}

func TestRenameIn_WhileSomebodyReads(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"from", "to"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	readFor(t, 50*time.Millisecond, filepath.Join(dir, "to"))
	if err := RenameIn(rootAt(t, dir), "from", "to"); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(filepath.Join(dir, "to")); err != nil || string(text) != "from" {
		t.Errorf("the file has %q, %v", text, err)
	}
}

// Windows deletes no file that is open.
func TestRemove_WhileSomebodyReads(t *testing.T) {
	file := filepath.Join(t.TempDir(), "kept.json")
	if err := os.WriteFile(file, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	readFor(t, 50*time.Millisecond, file)
	if err := Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still there: %v", err)
	}
	if err := Remove(file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}

// readFor has a file open for some time.
func readFor(t *testing.T, limit time.Duration, file string) {
	t.Helper()
	reading, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	read := time.AfterFunc(limit, func() { _ = reading.Close() })
	t.Cleanup(func() {
		if read.Stop() {
			_ = reading.Close()
		}
	})
}

// Whoever reads a file gets what was in it before or what is in it now, and nothing else.
func TestRead_WhileSomebodyWrites(t *testing.T) {
	file := filepath.Join(t.TempDir(), "kept.json")
	if err := Write(file, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	written := make(chan struct{})
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			for {
				if text, err := Read(file); err != nil || string(text) != "a" && string(text) != "b" {
					t.Errorf("the file has %q, %v", text, err)
					return
				}
				select {
				case <-written:
					return
				default:
				}
			}
		})
	}
	for n := range 200 {
		if err := Write(file, []byte("ab"[n%2:n%2+1]), 0o600); err != nil {
			t.Error(err)
			break
		}
	}
	close(written)
	all.Wait()
	if _, err := Read(file + "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
}

func TestWrite_WhereNoFileCanBe(t *testing.T) {
	if err := Write(filepath.Join(t.TempDir(), "none", "kept.json"), nil, 0o600); err == nil {
		t.Error("a file was written into a folder that is not there")
	}
}

// A file that an earlier version wrote does not change when it is written again, in either way.
func TestWriteJSON_KeepsTheFormOfTheFiles(t *testing.T) {
	value := map[string]any{"b": []int{1, 2}, "a": "<é>", "none": []string(nil), "in": map[string]any{}}
	const want = `{
  "a": "\u003cé\u003e",
  "b": [
    1,
    2
  ],
  "in": {},
  "none": null
}`
	for name, write := range map[string]func(string, any, fs.FileMode) error{"plain": WriteJSON, "synced": WriteJSONSync} {
		file := filepath.Join(t.TempDir(), name)
		if err := write(file, value, 0o600); err != nil {
			t.Fatal(err)
		}
		if text, err := os.ReadFile(file); err != nil || string(text) != want {
			t.Errorf("%s: the file has\n%s\n%v", name, text, err)
		}
		if err := write(file, func() {}, 0o600); err == nil {
			t.Errorf("%s: a function was written as JSON", name)
		}
	}
}
