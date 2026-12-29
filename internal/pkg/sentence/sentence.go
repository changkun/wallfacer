// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package sentence puts lists into sentences.
package sentence

import "strings"

// List joins names with commas, and the last one with the word: "a, b or c".
func List(names []string, word string) string {
	end := len(names) - 1
	if end < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:end], ", ") + " " + word + " " + names[end]
}
