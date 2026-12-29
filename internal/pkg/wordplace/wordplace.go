// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package wordplace says where a text has a word that a person types to find it. A short word
// is in the middle of almost every text, as "re" is in "there", so it counts only at the
// beginning of one. The console has the same rule in frontend/src/lib/wordPlace.ts, which finds
// what the browser has and marks what was found.
package wordplace

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// long is the number of letters from which on a word counts anywhere.
const long = 4

// Index returns the byte at which the first place begins where text has word, or -1. Both are
// in lower case.
func Index(text, word string) int {
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return -1
		}
		at += from
		if Counts(text, at, word) {
			return at
		}
		_, size := utf8.DecodeRuneInString(text[at:])
		from = at + size
	}
}

// Counts reports whether word, which text has at the byte at, is found there. For words with
// spaces between them the first one decides.
func Counts(text string, at int, word string) bool {
	first, _, _ := strings.Cut(word, " ")
	begins, _ := utf8.DecodeRuneInString(first)
	if utf8.RuneCountInString(first) >= long || !inWord(begins) || unicode.In(begins, withoutSpaces...) {
		return true
	}
	before, _ := utf8.DecodeLastRuneInString(text[:at])
	return !inWord(before)
}

// withoutSpaces are the scripts that put no space between words.
var withoutSpaces = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai}

func inWord(r rune) bool { return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
