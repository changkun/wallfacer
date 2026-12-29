// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package testenv

import "os"

// shell returns the one that a terminal opens in a test, which is that of the person: it
// reads its settings in the home directory of the test.
func shell() string { return os.Getenv("SHELL") }

// Show returns the line for the shell of the system that prints a file without another process.
func Show(file string) string { return "exec cat " + file }
