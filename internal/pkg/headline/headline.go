// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package headline says what a text in Markdown is about, and gives what is made of the text
// a name for a file.
package headline

import (
	"cmp"
	"iter"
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
	for line := range lines(text) {
		if !strings.HasPrefix(line, "#") {
			return sanitize.TruncateTrimRight(line[:endOfSentence(line)], longestSentence, " ,;:")
		}
	}
	return ""
}

// longestTitle is how many letters a title has at most, which is what fits into a line.
const longestTitle = 72

// Title returns what to call a text that nobody has given a name: its first heading or
// sentence without marks. A long one ends after a word, with an ellipsis.
func Title(text string) string {
	for line := range lines(text) {
		line = Plain(strings.TrimSpace(strings.TrimLeft(line, "#")))
		title := strings.TrimRight(line[:endOfSentence(line)], " .。,;:")
		if title == "" {
			continue
		}
		letters := []rune(title)
		if len(letters) <= longestTitle {
			return title
		}
		title = string(letters[:longestTitle-1])
		if cut := strings.LastIndexByte(title, ' '); cut > 0 && letters[longestTitle-1] != ' ' {
			title = title[:cut]
		}
		return strings.TrimRight(title, " .,;:") + "…"
	}
	return ""
}

// Name is what a text is called: by the title that it was given or, as long as it has none, by
// what it begins with.
func Name(title, text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return cmp.Or(title, Title(text), sanitize.Truncate(first, longestTitle))
}

// lines yields the lines of a text that have words, without what begins an entry of a list.
// Code, comments and tables have none.
func lines(text string) iter.Seq[string] {
	return func(yield func(string) bool) {
		inCode := false
		for line := range strings.Lines(comment.ReplaceAllString(text, "")) {
			line = strings.TrimSpace(line)
			fence := strings.HasPrefix(line, "```")
			inCode = inCode != fence
			if line == "" || fence || inCode || strings.HasPrefix(line, "|") {
				continue
			}
			if !yield(oneLine(marks.ReplaceAllString(line, ""))) {
				return
			}
		}
	}
}

var (
	link      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	comment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	emphasis  = regexp.MustCompile(`\B\*([^*\s](?:[^*]*[^*\s])?)\*\B`)
	textMarks = strings.NewReplacer("**", "", "__", "", "~~", "", "`", "")
)

// Plain is a line of Markdown without its marks, for a place that shows them as they are.
func Plain(line string) string {
	return emphasis.ReplaceAllString(textMarks.Replace(link.ReplaceAllString(line, "$1")), "$1")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// endOfSentence returns where the first sentence of a line ends. A point inside of a
// word, as in 1.5, is no end, and neither is that of an abbreviation such as "e.g." or "z. B.".
func endOfSentence(line string) int {
	for i, r := range line {
		switch r {
		case '。', '！', '？':
			return i + len(string(r))
		case '.', '!', '?':
			rest := line[i+1:]
			if rest == "" || unicode.IsSpace(rune(rest[0])) && (r != '.' || !abbreviation.MatchString(line[:i])) {
				return i + 1
			}
		}
	}
	return len(line)
}

// abbreviation is the end of a text whose last word is one, without its last point: a letter, or
// letters with points in between.
var abbreviation = regexp.MustCompile(`(?:^|[\s(])(?:\p{L}{1,2}\.)*\p{L}$`)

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
