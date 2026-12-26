// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package diskfull_test

import (
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/diskfull"
)

func TestIs(t *testing.T) {
	full := syscall.ENOSPC
	if runtime.GOOS == "windows" {
		full = syscall.Errno(112) // ERROR_DISK_FULL
	}
	for err, want := range map[error]bool{
		full: true,
		fmt.Errorf("save the note: %w", &fs.PathError{Op: "write", Path: "note.md", Err: full}): true,
		fs.ErrPermission: false,
		nil:              false,
	} {
		if got := diskfull.Is(err); got != want {
			t.Errorf("Is(%v) = %v, want %v", err, got, want)
		}
	}
}

// A device of Linux on which nothing fits says what a full disk says.
func TestIs_AWriteThatDoesNotFit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has /dev/full")
	}
	if err := os.WriteFile("/dev/full", []byte("a"), 0o600); !diskfull.Is(err) {
		t.Errorf("the write ended with %v, which is not taken for a full disk", err)
	}
}
