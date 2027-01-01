// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
	"latere.ai/x/wallfacer/internal/testenv"
)

// TestMain points HOME and the per-user config, data and cache directories at
// a temporary directory: tests must never touch the user's real sign-in or
// configuration, and this package saves and clears the shared latere token.
// TestSignInIsIsolated fails without it.
func TestMain(m *testing.M) {
	atlateretest.RunAsProgram()
	if dir := os.Getenv(processVar); dir != "" { // started by a test, whose directories it has
		os.Exit(serveAsProcess(dir))
	}
	os.Exit(testenv.RunIsolated(m))
}

func TestSignInIsIsolated(t *testing.T) { testenv.CheckSignIn(t) }
