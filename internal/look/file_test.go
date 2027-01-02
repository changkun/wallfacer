// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package look_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/look"
)

func TestMissing(t *testing.T) {
	t.Parallel()
	a, b := look.File{Folder: "/f", Path: "a", Print: "1"}, look.File{Folder: "/f", Path: "b", Print: "1"}
	changed := b
	changed.Print = "2"
	if got := look.Missing([]look.File{a, changed}, []look.File{a, b}); len(got) != 1 || got[0] != changed {
		t.Errorf("to be looked at is %+v", got)
	}
}
