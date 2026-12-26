// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package folderlock_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/folderlock"
)

func TestAFolderIsReplacedOnlyWhileNobodyUsesIt(t *testing.T) {
	dir := t.TempDir()
	first, err := folderlock.Use(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := folderlock.Use(dir)
	if err != nil {
		t.Fatalf("a second program cannot use the folder: %v", err)
	}
	first.Close()
	if _, err := folderlock.Replace(dir); !errors.Is(err, folderlock.ErrInUse) {
		t.Errorf("a folder in use can be replaced: %v", err)
	}
	second.Close()

	alone, err := folderlock.Replace(dir)
	if err != nil {
		t.Fatalf("a folder that nobody uses cannot be replaced: %v", err)
	}
	if _, err := folderlock.Use(dir); !errors.Is(err, folderlock.ErrInUse) {
		t.Errorf("a folder that is being replaced can be used: %v", err)
	}
	alone.Close()
	again, err := folderlock.Use(dir)
	if err != nil {
		t.Fatalf("a folder that was replaced cannot be used: %v", err)
	}
	again.Close()
}

func TestAFolderThatIsNotThereHasNoLock(t *testing.T) {
	if _, err := folderlock.Use(filepath.Join(t.TempDir(), "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v", err)
	}
}
