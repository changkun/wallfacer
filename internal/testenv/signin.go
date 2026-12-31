// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"errors"
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
)

// signIn is where the sign-in of the person is, and the home that it belongs to.
type signIn struct {
	home, file string
	err        error
}

func whereSignIn() signIn {
	home, homeErr := os.UserHomeDir()
	file, fileErr := login.Path(os.Getenv)
	return signIn{home, file, errors.Join(homeErr, fileErr)}
}

// startSignIn is the one that the test process started with. It is read before
// TestMain, so it is the one that code under test must not reach.
var startSignIn = whereSignIn()

// CheckSignIn fails the test when the sign-in at Latere, which is one for all programs
// of the person, still resolves to the location the process started with:
// tests that save or clear it would then change the user's own. A package with
// such tests calls it from one of them, because nothing else notices a TestMain
// that is gone or no longer calls [RunIsolated].
func CheckSignIn(t testing.TB) {
	t.Helper()
	start, now := startSignIn, whereSignIn()
	if err := errors.Join(start.err, now.err); err != nil {
		t.Fatalf("resolve the place of the sign-in: %v", err)
	}
	if now.home == start.home {
		t.Errorf("home directory is still %s, the one the test process started with; TestMain must isolate it", now.home)
	}
	if now.file == start.file {
		t.Errorf("token path is still %s, the user's real sign-in; TestMain must isolate the per-user config directory", now.file)
	}
	// A temporary directory may itself lie inside the starting home (TMPDIR
	// under HOME), so a path under the isolated home is accepted.
	if Within(now.file, start.home) && !Within(now.file, now.home) {
		t.Errorf("token path %s lies inside the starting home %s and outside the isolated home %s", now.file, start.home, now.home)
	}
}
