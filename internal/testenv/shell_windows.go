// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import "os"

// shell returns the one that a terminal opens in a test. PowerShell, the first choice
// otherwise, reads the profile of the person and writes into the temporary directory when
// it starts.
func shell() string { return os.Getenv("ComSpec") }

// Show returns the line for the shell of the system that prints a file without another process.
func Show(file string) string { return "type " + file }
