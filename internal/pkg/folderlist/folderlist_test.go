// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package folderlist_test

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/folderlist"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	if entries, err := folderlist.Read(filepath.Join(dir, "later")); err != nil || len(entries) != 0 {
		t.Errorf("a folder that is not there has %v, %v", entries, err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if entries, err := folderlist.Read(dir); err != nil || len(entries) != 1 || entries[0].Name() != "file" {
		t.Errorf("the folder has %v, %v", entries, err)
	}
	for _, dir := range []string{file, filepath.Join(file, "pages"), filepath.Join(file, "pages", "later")} {
		if entries, err := folderlist.Read(dir); err == nil || err.Error() != file+" is not a folder" {
			t.Errorf("%s has %v, %v; want that the file is not a folder", dir, entries, err)
		}
	}
}
