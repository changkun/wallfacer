// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"reflect"
	"testing"
)

func TestSplitFields(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"a", []string{"a"}},
		{"a b c", []string{"a", "b", "c"}},
		{"a, b, c", []string{"a", "b", "c"}},
		{"  a  b ", []string{"a", "b"}},
		{"a\tb\nc", []string{"a", "b", "c"}}, // tab and newline delimiters
	}
	for _, tc := range cases {
		got := splitFields(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitFields(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
