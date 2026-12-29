// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package gitfolder

import (
	"os"
	"syscall"
)

// isOurs reports whether something belongs to the account of this process. Of a link it tells it
// about what is there.
func isOurs(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	is, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(is.Uid) == os.Geteuid()
}
