// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package jsonfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
)

func TestKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "count.json")
	k := jsonfile.Kept[int]{Path: path}
	want := func(k *jsonfile.Kept[int], n int) {
		t.Helper()
		if got, err := k.View(); err != nil || got != n {
			t.Errorf("got %d, %v, want %d", got, err, n)
		}
	}
	want(&k, 0)
	if err := k.Change(func(n int) (int, error) { return n + 7, nil }); err != nil {
		t.Fatal(err)
	}
	want(&k, 7)
	want(&jsonfile.Kept[int]{Path: path}, 7)

	refused := errors.New("no")
	if err := k.Change(func(int) (int, error) { return 1, refused }); !errors.Is(err, refused) {
		t.Errorf("got %v", err)
	}
	want(&k, 7)
}

// A file with a mistake is not taken for an empty one, which the next change would
// write over it.
func TestKept_LeavesAFileThatItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "count.json")
	if err := os.WriteFile(path, []byte("seven"), 0o600); err != nil {
		t.Fatal(err)
	}
	k := jsonfile.Kept[int]{Path: path}
	if _, err := k.View(); err == nil {
		t.Error("the file was read")
	}
	if err := k.Change(func(int) (int, error) { return 1, nil }); err == nil {
		t.Error("the value was changed")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "seven" {
		t.Errorf("the file has %q, %v", raw, err)
	}
}
