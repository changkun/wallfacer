// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"latere.ai/x/pkg/sanitize"
)

// mine is the heading of what the person typed, below what the agent wrote.
const mine = "## My notes"

// split takes the title off the content of note.md. It is a heading of the first level
// in the first line.
func split(content string) (title, text string) {
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	first, rest, _ := strings.Cut(content, "\n")
	if title, ok := strings.CutPrefix(first, "# "); ok {
		return strings.TrimSpace(title), strings.TrimSpace(rest)
	}
	return "", content
}

// join is the content of note.md for a title and a text.
func join(title, text string) string {
	content := strings.TrimSpace(text) + "\n"
	if title = oneLine(title); title != "" {
		content = "# " + title + "\n\n" + content
	}
	return strings.TrimSpace(content) + "\n"
}

// versionOf names the content of note.md.
func versionOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:16])
}

// withMine puts what the person typed below what the agent wrote.
func withMine(written, typed string) string {
	typed = strings.TrimSpace(typed)
	switch {
	case typed == "":
		return written
	case strings.HasPrefix(typed, mine+"\n"):
		return written + "\n\n" + typed
	default:
		return written + "\n\n" + mine + "\n\n" + typed
	}
}

// cutMine takes a text apart again that withMine put together.
func cutMine(text string) (written, typed string) {
	written, typed, _ = strings.Cut(text, "\n"+mine+"\n")
	return strings.TrimSpace(written), strings.TrimSpace(typed)
}

// oneLine makes one line of a text that is a part of another one.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// notWords are the characters of a title that a folder does not get.
var notWords = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]+`)

// longestName is how many letters of the title a folder gets.
const longestName = 48

// nameOf is a title as a part of the name of a folder: small letters of every script
// and digits, with hyphens in between.
func nameOf(title string) string {
	name := strings.Trim(notWords.ReplaceAllString(strings.ToLower(norm.NFC.String(title)), "-"), "-")
	if letters := []rune(name); len(letters) > longestName {
		name = string(letters[:longestName])
		if cut := strings.LastIndexByte(name, '-'); cut > 0 && letters[longestName] != '-' {
			name = name[:cut]
		}
	}
	return name
}

// marks are what begins a line of Markdown that is no sentence.
var marks = regexp.MustCompile(`^(?:[-*+>]|\d+[.)])\s+(?:\[[ xX]\]\s+)?`)

// longestSentence is how much of a sentence the list of notes shows.
const longestSentence = 200

// firstSentence returns what a text is about: the first sentence that is no heading.
func firstSentence(text string) string {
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
	mdLink  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdMarks = strings.NewReplacer("**", "", "__", "", "~~", "", "`", "")
)

// inWords is a line of Markdown without its marks, for a place that shows them as they are.
func inWords(line string) string { return mdMarks.Replace(mdLink.ReplaceAllString(line, "$1")) }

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
