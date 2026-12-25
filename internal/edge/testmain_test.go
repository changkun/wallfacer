// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"os"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/testenv"
)

// TestMain points HOME and the per-user config, data and cache directories at
// a temporary directory: tests must never touch the user's real sign-in or
// configuration, and this package saves and clears the shared latere token.
// TestSignInIsIsolated fails without it.
func TestMain(m *testing.M) {
	keyring.MockInit() // the keyring of the system belongs to no home
	os.Exit(testenv.RunIsolated(m))
}

func TestSignInIsIsolated(t *testing.T) { testenv.CheckSignIn(t) }
