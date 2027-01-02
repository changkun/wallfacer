// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build unix

package computer_test

import (
	"path/filepath"
	"syscall"
	"testing"
)

// To open a pipe would wait for its other end, which an agent can leave out.
func TestTaskFolder_APipeIsNoFile(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, map[string]string{"outbox/a.md": "a"})
	must(t, syscall.Mkfifo(filepath.Join(at, "outbox", "b.md"), 0o600))
	if files, err := folder.List("outbox"); err != nil || len(files) != 1 || files[0].Name != "a.md" {
		t.Errorf("the files are %+v, %v", files, err)
	}
	if _, err := folder.Read("outbox/b.md", 9); err == nil || err.Error() != "b.md is no file" {
		t.Errorf("a pipe that is read: %v", err)
	}
}
