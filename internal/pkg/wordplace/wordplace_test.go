// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package wordplace

import "testing"

func TestIndex(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       int
	}{
		{"are there three addresses", "re", -1},
		{"there is a report", "re", 11},
		{"src/render.go", "go", 11},
		{"rapid, then the api", "api", 16},
		{"are there three addresses", "addr", 16},
		{"the latest", "test", 6},
		{"it re-reads", "re", 3},
		{"the fire repeats: re run", "re run", 18},
		{"表格导出为文件", "导出", 6},
		{"see #12 and c++", "#12", 4},
		{"see #12 and c++", "++", 13},
		{"été, prêt", "té", -1},
		{"", "a", -1},
	} {
		if got := Index(c.text, c.word); got != c.want {
			t.Errorf("Index(%q, %q) = %d, want %d", c.text, c.word, got, c.want)
		}
	}
}
