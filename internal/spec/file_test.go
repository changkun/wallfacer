// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
)

// inFolders are the places of folders that have their specs where most do.
func inFolders(folders ...string) []Place {
	places := make([]Place, len(folders))
	for i, folder := range folders {
		places[i] = In(computer.New(), folder, Usual)
	}
	return places
}

// TestFind looks for specs in two folders. The first folder that has the path
// wins, an archived spec is found at its old path, and a path that leads out of
// a folder is not followed.
func TestFind(t *testing.T) {
	root := t.TempDir()
	first, second := filepath.Join(root, "first"), filepath.Join(root, "second")
	for _, path := range []string{
		"secret.md",
		"first/specs/local/both.md", "second/specs/local/both.md",
		"second/specs/local/other.md", "second/specs/local/folder.md/x.md",
		"first/specs/.archive/local/old.md",
	} {
		abs := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]File{
		"specs/local/both.md":   {Place: In(computer.New(), first, Usual), Path: "specs/local/both.md", Abs: filepath.Join(first, "specs/local/both.md")},
		"specs/local/other.md":  {Place: In(computer.New(), second, Usual), Path: "specs/local/other.md", Abs: filepath.Join(second, "specs/local/other.md")},
		"specs/local/old.md":    {Place: In(computer.New(), first, Usual), Path: "specs/local/old.md", Abs: filepath.Join(first, "specs/.archive/local/old.md")},
		"specs/local/folder.md": {},
		"specs/local/none.md":   {},
		"../secret.md":          {},
		"specs/../../secret.md": {},
	} {
		if got, found := Find(inFolders(first, second), path); got != want || found != (want != File{}) {
			t.Errorf("Find(%q) = %+v, %v; want %+v", path, got, found, want)
		}
	}
}
