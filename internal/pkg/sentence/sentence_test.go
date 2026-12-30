// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package sentence

import "testing"

func TestList(t *testing.T) {
	t.Parallel()
	for want, names := range map[string][]string{
		"":          nil,
		"a":         {"a"},
		"a or b":    {"a", "b"},
		"a, b or c": {"a", "b", "c"},
	} {
		if got := List(names, "or"); got != want {
			t.Errorf("List(%q) = %q, want %q", names, got, want)
		}
	}
}

func TestAll(t *testing.T) {
	t.Parallel()
	if got := All("One.", "", "Two."); got != "One. Two." {
		t.Errorf("got %q", got)
	}
}
