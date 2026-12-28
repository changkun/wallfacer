// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !linux

package testdisk

import "testing"

// WantSynced skips the test: only Linux says what of a file is on the disk.
func WantSynced(t testing.TB, _ string) {
	t.Helper()
	t.Skip("the system does not say what of a file is on the disk")
}
