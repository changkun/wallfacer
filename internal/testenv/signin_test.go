// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"latere.ai/x/pkg/authkit/cli"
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
	home, signIn := startHome, startSignIn
	t.Cleanup(func() { startHome, startSignIn = home, signIn })
	var err error
	if startHome, err = os.UserHomeDir(); err != nil {
		t.Fatal(err)
	}
	if startSignIn, err = cli.DefaultFileTokenStorePath(); err != nil {
		t.Fatal(err)
	}
	open := &judge{TB: t}
	CheckSignIn(open)
	if len(open.said) != 2 || !strings.Contains(open.said[0], "home directory is still") || !strings.Contains(open.said[1], "token path is still") {
		t.Errorf("a process that is not isolated is told %q", open.said)
	}
}
