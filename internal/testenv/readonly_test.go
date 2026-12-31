// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMakeReadOnly(t *testing.T) {
	dir := t.TempDir()
	write := func() error { return os.WriteFile(filepath.Join(dir, "file"), nil, 0o600) }
	t.Run("until the test ends", func(t *testing.T) {
		MakeReadOnly(t, dir)
		if write() == nil {
			t.Error("a file was written into the folder")
		}
	})
	if err := write(); err != nil {
		t.Errorf("after the test: %v", err)
	}
}
