// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"strings"
)

// outcomeHeading is the section of the body that says what came of the spec.
const outcomeHeading = "## Outcome"

// Outcome returns what the spec has below "## Outcome", up to the next section.
func (s *Spec) Outcome() string {
	at := indexOfHeading(s.Body, outcomeHeading)
	if at < 0 {
		return ""
	}
	section := s.Body[at+len(outcomeHeading):]
	if next := indexOfNextH2(section); next >= 0 {
		section = section[:next]
	}
	return strings.TrimSpace(section)
}

// withOutcome returns the text of a spec with another "## Outcome" section. The
// header stays byte for byte. An existing section (up to the next "## " heading
// or the end) is replaced; otherwise the section is appended.
func withOutcome(text, outcome string) (string, error) {
	content := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return "", errors.New("missing frontmatter: file must start with ---")
	}
	rest := content[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return "", errors.New("missing frontmatter: no closing --- delimiter")
	}
	head := content[:4+end+5] // through the closing "---\n"
	body := content[4+end+5:]
	section := outcomeHeading + "\n\n" + strings.TrimSpace(outcome) + "\n"
	return head + replaceOrAppendSection(body, section), nil
}

// replaceOrAppendSection replaces an existing "## Outcome" section (spanning to
// the next "## " heading or end) with section, or appends it when absent.
func replaceOrAppendSection(body, section string) string {
	idx := indexOfHeading(body, outcomeHeading)
	if idx < 0 {
		trimmed := strings.TrimRight(body, "\n")
		if trimmed == "" {
			return section
		}
		return trimmed + "\n\n" + section
	}

	// Find the end of the existing section: the next "## " heading at line start.
	afterStart := idx + len(outcomeHeading)
	rest := body[afterStart:]
	next := indexOfNextH2(rest)
	before := strings.TrimRight(body[:idx], "\n")
	var tail string
	if next >= 0 {
		tail = rest[next:]
	}
	out := section
	if before != "" {
		out = before + "\n\n" + section
	}
	if tail != "" {
		out = strings.TrimRight(out, "\n") + "\n\n" + tail
	}
	return out
}

// indexOfHeading returns the byte index of a heading that sits at the start of
// a line, or -1.
func indexOfHeading(body, heading string) int {
	if strings.HasPrefix(body, heading) {
		return 0
	}
	if i := strings.Index(body, "\n"+heading); i >= 0 {
		return i + 1
	}
	return -1
}

// indexOfNextH2 returns the index (within s) of the next "## " heading at a line
// start, or -1.
func indexOfNextH2(s string) int {
	if i := strings.Index(s, "\n## "); i >= 0 {
		return i + 1
	}
	return -1
}
