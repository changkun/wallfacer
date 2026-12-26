// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package pty_test

import (
	"os"

	"golang.org/x/sys/unix"
)

// windowSize returns the size of the terminal that this program runs in.
func windowSize() (cols, rows int, err error) {
	size, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0, err
	}
	return int(size.Col), int(size.Row), nil
}
