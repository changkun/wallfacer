// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package generated_test

import (
	"os"
	"path/filepath"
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

func TestFiles_OfAnotherFolder(t *testing.T) {
	if _, err := generated.Files(t.TempDir()); err == nil {
		t.Error("files were generated from a folder without code")
	}
}
