// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package dagscorer

import "testing"

func TestScore(t *testing.T) {
	for name, tt := range map[string]struct {
		children map[string][]string
		want     int
	}{
		"a node that nobody knows":    {nil, 1},
		"a chain":                     {map[string][]string{"a": {"b"}, "b": {"c"}}, 3},
		"two ways to the same node":   {map[string][]string{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}}, 3},
		"branches of another length":  {map[string][]string{"a": {"b", "c"}, "b": {"d"}}, 3},
		"a cycle ends where it began": {map[string][]string{"a": {"b"}, "b": {"a"}}, 3},
	} {
		if got := Score("a", func(n string) []string { return tt.children[n] }); got != tt.want {
			t.Errorf("%s: score = %d, want %d", name, got, tt.want)
		}
	}
}
