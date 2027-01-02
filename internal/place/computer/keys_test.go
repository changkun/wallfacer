// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestRepository_Address(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	is := func(when, want string) {
		t.Helper()
		if got := computer.New().Repository(folder).Address(); got != want {
			t.Errorf("%s the address is %q, want %q", when, got, want)
		}
	}
	is("outside of a repository", "")
	testrepo.Init(t, folder)
	is("without a remote", "")
	git(t, folder, "remote", "add", "origin", "git@github.com:acme/widgets.git")
	is("with a remote", "git@github.com:acme/widgets.git")
}
