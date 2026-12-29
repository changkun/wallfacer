// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package headline says what a text in Markdown is about, and gives what is made of the text
// a name for a file.
package headline

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"latere.ai/x/pkg/sanitize"
)

// marks are what begins a line of Markdown that is no sentence.
var marks = regexp.MustCompile(`^(?:[-*+>]|\d+[.)])\s+(?:\[[ xX]\]\s+)?`)

// longestSentence is how much of a sentence stands in a list.
const longestSentence = 200

// Sentence returns what a text is about: the first sentence that is no heading, with its
// marks.
func Sentence(text string) string {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "```") {
			continue
		}
		line = oneLine(marks.ReplaceAllString(line, ""))
		return sanitize.TruncateTrimRight(line[:endOfSentence(line)], longestSentence, " ,;:")
	}
	return ""
}

var (
	link      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	textMarks = strings.NewReplacer("**", "", "__", "", "~~", "", "`", "")
)

// Plain is a line of Markdown without its marks, for a place that shows them as they are.
func Plain(line string) string { return textMarks.Replace(link.ReplaceAllString(line, "$1")) }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// endOfSentence returns where the first sentence of a line ends. A point inside of a
// word, as in 1.5, is no end.
func endOfSentence(line string) int {
	for i, r := range line {
		switch r {
		case '。', '！', '？':
			return i + len(string(r))
		case '.', '!', '?':
			if rest := line[i+1:]; rest == "" || unicode.IsSpace(rune(rest[0])) {
				return i + 1
			}
		}
	}
	return len(line)
}

// notWords are the characters of a title that a file does not get.
var notWords = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]+`)

// longestFileName is how many letters of a title a file gets.
const longestFileName = 48

// FileName is a title as the name of a file or as a part of it: small letters of every script
// and digits, with hyphens in between. It is empty for a title without any of them.
func FileName(title string) string {
	name := strings.Trim(notWords.ReplaceAllString(strings.ToLower(norm.NFC.String(title)), "-"), "-")
	if letters := []rune(name); len(letters) > longestFileName {
		name = string(letters[:longestFileName])
		if cut := strings.LastIndexByte(name, '-'); cut > 0 && letters[longestFileName] != '-' {
			name = name[:cut]
		}
	}
	return name
}
