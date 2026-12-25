// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// letters is a text without what an agent changes when it copies one: the case, the
// spaces and the punctuation.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(s))
}

// fewestLetters is how long a source is at least. Shorter ones are in every text.
const fewestLetters = 5

// sentenceOf takes the time and the name off a source that was copied with them.
func sentenceOf(source string) string {
	return cmp.Or(writtenLine.FindStringSubmatch(source)[3], source)
}

// isIn reports whether a source was said. said is the letters of all that was. The parts
// of a source that was shortened with "…" are looked up one after the other.
func isIn(said, source string) bool {
	if _, words := speakerOf(source); words != source && isIn(said, words) {
		return true
	}
	found := false
	for part := range strings.SplitSeq(strings.ReplaceAll(source, "...", "…"), "…") {
		part = letters(part)
		if part == "" {
			continue
		}
		k := strings.Index(said, part)
		if k < 0 || utf8.RuneCountInString(part) < fewestLetters {
			return false
		}
		said, found = said[k+len(part):], true
	}
	return found
}

// isIdeograph reports whether a letter is a word of its own, as in a script without
// spaces.
func isIdeograph(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai)
}

// partsOf cuts a text into parts of at most this many words: at the end of a paragraph,
// else between words, unless this leaves less than half of a part.
func partsOf(text string, most int) []string {
	type place struct{ at, words int }
	var parts []string
	var space, paragraph place // the last ones
	start, words, inWord := 0, 0, false
	for i, r := range text {
		if unicode.IsSpace(r) {
			inWord, space = false, place{i, words}
			if r == '\n' && i > 0 && text[i-1] == '\n' {
				paragraph = space
			}
			continue
		}
		if inWord && !isIdeograph(r) {
			continue
		}
		inWord = true
		if words++; words <= most {
			continue
		}
		cut := place{i, most}
		for _, better := range []place{space, paragraph} {
			if better.at > start && better.words >= most/2 {
				cut = better
			}
		}
		parts = append(parts, strings.TrimSpace(text[start:cut.at]))
		start, words = cut.at, words-cut.words
		space.words, paragraph.words = space.words-cut.words, paragraph.words-cut.words
	}
	return append(parts, strings.TrimSpace(text[start:]))
}
