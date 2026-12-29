// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy_test

import (
	"slices"
	"testing"
)

// TestCopy_OnlyHere has files of each kind that git ignores, and some that it does not.
func TestCopy_OnlyHere(t *testing.T) {
	t.Parallel()
	folder := aFolder(t)
	commit(t, folder, ".gitignore", ".env*\n*.pem\n*.sqlite\n*.log\napp\n/data/\n/packages/\n")
	write(t, folder, ".env", "PORT=1\n")
	c := aCopy(t, folder, "a")
	write(t, c.Dir, "new.pem.txt", "not ignored")
	write(t, c.Dir, "app", "built")
	write(t, c.Dir, "server.log", "a line")
	write(t, c.Dir, "packages/one/.env", "of a package")
	write(t, c.Dir, "packages/one.js", "a package")
	write(t, c.Dir, ".env", "PORT=1\n")
	if only, err := c.OnlyHere(t.Context()); err != nil || len(only) != 0 {
		t.Fatalf("what is installed, built or the same as in the folder counts: %v, %v", only, err)
	}

	write(t, c.Dir, ".env", "PORT=2\n")
	write(t, c.Dir, "web/.env.local", "KEY=a\n")
	write(t, c.Dir, "certs/own key.pem", "a key")
	write(t, c.Dir, "data/shop.sqlite", "rows")
	only, err := c.OnlyHere(t.Context())
	if want := []string{".env", "certs/own key.pem", "data/shop.sqlite", "web/.env.local"}; err != nil || !slices.Equal(only, want) {
		t.Errorf("only in the copy are %q, %v, want %q", only, err, want)
	}
}
