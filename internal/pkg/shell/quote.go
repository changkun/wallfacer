// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shell

import (
	"strings"
	"unicode"
)

// Quoted returns text as one word of a command line, such as the path of a file: in quotes when
// the shell would read it as something else.
func Quoted(text string) string {
	special := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(plain, r)
	}
	if text != "" && !strings.ContainsFunc(text, special) {
		return text
	}
	return quote(text)
}
