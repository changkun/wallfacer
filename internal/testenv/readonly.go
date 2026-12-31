// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"os"
	"runtime"
	"testing"
)

// MakeReadOnly keeps everybody from writing into a folder until the test ends. It skips the test
// where that is not possible.
func MakeReadOnly(t testing.TB, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("os.Chmod cannot enforce read-only directories on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes into read-only directories")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}
