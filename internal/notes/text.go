// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// The text of a note that an agent wrote up begins with the first of these headings. Below the
// second is what the person typed.
const (
	summary = "## Summary"
	mine    = "## My notes"
)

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

// cutMine takes a text apart again that withMine put together. All of a text without the two
// headings is typed. An older write-up that was taken for typed text is left out.
func cutMine(text string) (written, typed string) {
	typed = strings.TrimSpace(text)
	for strings.HasPrefix(typed, summary+"\n") {
		above, below, found := strings.Cut(typed, "\n"+mine+"\n")
		if !found {
			break
		}
		written, typed = cmp.Or(written, strings.TrimSpace(above)), strings.TrimSpace(below)
	}
	return written, typed
}

// parts returns what an agent wrote into the note, and what the person typed.
func (n Note) parts() (written, typed string) {
	if written, typed = cutMine(n.Text); written == "" && n.Version == n.WriteUp.After {
		return n.Text, ""
	}
	return written, typed
}

// oneLine makes one line of a text that is a part of another one.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
