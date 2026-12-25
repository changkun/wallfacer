// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A judge is a test that keeps what it is told and goes on.
type judge struct {
	testing.TB
	said []string
}

func (j *judge) Helper()                      {}
func (j *judge) Errorf(form string, a ...any) { j.said = append(j.said, fmt.Sprintf(form, a...)) }

func TestCheckSignIn(t *testing.T) {
	isolated := &judge{TB: t}
	CheckSignIn(isolated)
	if len(isolated.said) > 0 {
		t.Errorf("an isolated process fails: %q", isolated.said)
	}

	// The same process as if nothing had moved its home.
	start := startSignIn
	t.Cleanup(func() { startSignIn = start })
	startSignIn = whereSignIn()
	open := &judge{TB: t}
	CheckSignIn(open)
	if len(open.said) != 2 || !strings.Contains(open.said[0], "home directory is still") || !strings.Contains(open.said[1], "token path is still") {
		t.Errorf("a process that is not isolated is told %q", open.said)
	}

	if runtime.GOOS == "darwin" {
		return // the sign-in moves with the home
	}
	// Only the home was moved, and the sign-in is still in the first one.
	startSignIn.home, startSignIn.file = filepath.Dir(startSignIn.file), "elsewhere"
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	half := &judge{TB: t}
	CheckSignIn(half)
	if len(half.said) != 1 || !strings.Contains(half.said[0], "lies inside the starting home") {
		t.Errorf("a process that is half isolated is told %q", half.said)
	}
}
