// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The list of files has one that was made a moment ago, however deep it is. The folder of the
// workspace can have any name, also one that is passed over inside of it.
func TestFiles_HaveWhatWasJustMade(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"app", "build", ".dotfiles"} {
		folder := filepath.Join(t.TempDir(), name)
		must(t, os.MkdirAll(filepath.Join(folder, "docs", "plans"), 0o755))
		must(t, os.MkdirAll(filepath.Join(folder, "build"), 0o755))
		must(t, os.WriteFile(filepath.Join(folder, "build", "out.js"), nil, 0o600))
		a := newManagedAPI(t, folder)
		wantFiles := func(when string, want ...string) {
			t.Helper()
			got := decode[struct{ Files []string }](t, a.do(http.MethodGet, "/files", "")).Files
			if !slices.Equal(got, want) {
				t.Errorf("%s: the files of %s are %v %s, want %v", name, folder, got, when, want)
			}
		}
		file := filepath.Join(folder, "docs", "plans", "Closing.md")
		wantFiles("at first")
		must(t, os.WriteFile(file, nil, 0o600))
		wantFiles("after one was made", name+"/docs/plans/Closing.md")
		must(t, os.Remove(file))
		wantFiles("after it was deleted")
	}
}
