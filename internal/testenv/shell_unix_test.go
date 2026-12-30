// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestShowPrintsAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "said.txt")
	if err := os.WriteFile(file, []byte("what the file says\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	said, err := exec.CommandContext(t.Context(), "sh", "-c", Show(file)).CombinedOutput()
	if err != nil || string(said) != "what the file says\n" {
		t.Errorf("the shell printed %q, %v", said, err)
	}
}
