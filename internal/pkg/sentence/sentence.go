// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package sentence puts lists into sentences, and sentences into a text.
package sentence

import (
	"slices"
	"strings"
)

// List joins names with commas, and the last one with the word: "a, b or c".
func List(names []string, word string) string {
	end := len(names) - 1
	if end < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:end], ", ") + " " + word + " " + names[end]
}

// All puts sentences one after the other. An empty one is left out.
func All(sentences ...string) string {
	return strings.Join(slices.DeleteFunc(slices.Clone(sentences), func(s string) bool { return s == "" }), " ")
}
