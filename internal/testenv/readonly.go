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
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("neither Windows nor root is kept from writing by the mode of a folder")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) // else the folder of the test cannot be removed
}
