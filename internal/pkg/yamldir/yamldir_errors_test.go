// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package yamldir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAllReportsWhatItCannotRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "agents")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll("agents", file); err == nil || !strings.Contains(err.Error(), "read agents dir "+file) {
		t.Errorf("a file in place of the directory: err = %v, want one that names the directory", err)
	}

	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.yaml")
	if err := os.Symlink(filepath.Join(dir, "gone"), broken); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	if files, err := ReadAll("agents", dir); err == nil || !strings.Contains(err.Error(), broken) || files != nil {
		t.Errorf("a link to a missing file: files = %v, err = %v; want an error that names %s", files, err, broken)
	}
}

func TestRemoveErrors(t *testing.T) {
	dir := t.TempDir()
	if err := Remove(dir, "../outside"); err == nil || !strings.Contains(err.Error(), "invalid slug") {
		t.Errorf("a slug that leaves the directory: err = %v, want invalid slug", err)
	}
	// A directory with content under the entry's name cannot be removed.
	if err := os.MkdirAll(filepath.Join(dir, "taken.yaml", "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir, "taken"); err == nil {
		t.Error("removing an entry that could not be removed returned no error")
	}
	if _, err := os.Stat(filepath.Join(dir, "taken.yaml", "child")); err != nil {
		t.Errorf("the directory's content is gone: %v", err)
	}
}
