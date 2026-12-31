// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package generated_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/apicontract/generated"
)

// The files that are generated from the code are those of this code.
func TestFiles_AreUpToDate(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := generated.Files(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Errorf("%d files are generated, want 3", len(files))
	}
	for path, want := range files {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Errorf("%v; make api-contract writes it", err)
			continue
		}
		if string(got) != string(want) {
			t.Errorf("%s is not that of this code; make api-contract writes it", path)
		}
	}
}

// A route of the list that no program answers ends the generation, and is named.
func TestFiles_ARouteWithoutAHandler(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"go.mod": "module example.org/x\n\ngo 1.27\n", "internal/edge/edge.go": "package edge\n", "internal/server/server.go": "package server\n",
	} {
		path = filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := generated.Files(root); err == nil || !strings.Contains(err.Error(), "has no handler on the computer") {
		t.Errorf("the generation ends with %v", err)
	}
}

func TestFiles_OfAnotherFolder(t *testing.T) {
	if _, err := generated.Files(t.TempDir()); err == nil {
		t.Error("files were generated from a folder without code")
	}
}
