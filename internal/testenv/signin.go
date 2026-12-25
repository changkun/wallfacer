// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"os"
	"testing"

	"latere.ai/x/pkg/authkit/cli"
)

// The home and the file of the sign-in that the test process started with. They
// are read before TestMain, so they are the ones that code under test must not
// reach.
var (
	startHome, startHomeErr     = os.UserHomeDir()
	startSignIn, startSignInErr = cli.DefaultFileTokenStorePath()
)

// CheckSignIn fails the test when the sign-in that wallfacer shares with the
// latere command line still resolves to the location the process started with:
// tests that save or clear it would then change the user's own. A package with
// such tests calls it from one of them, because nothing else notices a TestMain
// that is gone or no longer calls [RunIsolated].
func CheckSignIn(t testing.TB) {
	t.Helper()
	if startHomeErr != nil {
		t.Fatalf("resolve the starting home directory: %v", startHomeErr)
	}
	if startSignInErr != nil {
		t.Fatalf("resolve the starting token path: %v", startSignInErr)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("resolve the home directory: %v", err)
	}
	signIn, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		t.Fatalf("resolve the token path: %v", err)
	}
	if home == startHome {
		t.Errorf("home directory is still %s, the one the test process started with; TestMain must isolate it", home)
	}
	if signIn == startSignIn {
		t.Errorf("token path is still %s, the user's real sign-in; TestMain must isolate the per-user config directory", signIn)
	}
	// A temporary directory may itself lie inside the starting home (TMPDIR
	// under HOME), so a path under the isolated home is accepted.
	if Within(signIn, startHome) && !Within(signIn, home) {
		t.Errorf("token path %s lies inside the starting home %s and outside the isolated home %s", signIn, startHome, home)
	}
}
