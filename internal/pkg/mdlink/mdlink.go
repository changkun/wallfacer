// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package mdlink changes where the links of a Markdown text lead and leaves every other byte
// of it as it is.
package mdlink

import (
	"regexp"
	"slices"
	"strings"
)

// Rewrite gives the links and images of a Markdown text other destinations. change is asked
// about each, as it is written and without the <> that can be around it, and answers with what
// is written there instead. The definition of a reference, "[label]: destination", is a link
// too. What stands in code, in a header of YAML or behind a backslash is none.
func Rewrite(text string, change func(destination string) string) string {
	var out strings.Builder
	done := 0
	for _, at := range destinations(withoutCode(text)) {
		out.WriteString(text[done:at.from])
		out.WriteString(change(text[at.from:at.to]))
		done = at.to
	}
	out.WriteString(text[done:])
	return out.String()
}

type span struct{ from, to int }

const (
	destination = `(?:<([^<>\n]*)>|([^\s<>()]+(?:\([^\s<>()]*\)[^\s<>()]*)*))`
	title       = `(?:\s+(?:"[^"]*"|'[^']*'|\([^()]*\)))?`
)

var (
	inlineRe     = regexp.MustCompile(`\]\(\s*` + destination + title + `\s*\)`)
	definitionRe = regexp.MustCompile(`(?m)^[ \t>]*\[[^\]\n^][^\]\n]*\]:[ \t]*` + destination + title + `[ \t\r]*$`)
)

// destinations finds the destinations in a text without code, in their order.
func destinations(text string) []span {
	var found []span
	add := func(match []int) {
		at := span{match[2], match[3]}
		if at.from < 0 {
			at = span{match[4], match[5]}
		}
		found = append(found, at)
	}
	for _, match := range inlineRe.FindAllStringSubmatchIndex(text, -1) {
		if hasOpening(text[:match[0]]) {
			add(match)
		}
	}
	for _, match := range definitionRe.FindAllStringSubmatchIndex(text, -1) {
		add(match)
	}
	slices.SortFunc(found, func(a, b span) int { return a.from - b.from })
	return found
}

// hasOpening reports whether the paragraph that before ends in has a bracket that a closing one
// after it would belong to.
func hasOpening(before string) bool {
	closed := 0
	for i := len(before) - 1; i >= 0; i-- {
		switch before[i] {
		case ']':
			closed++
		case '[':
			if closed == 0 {
				return true
			}
			closed--
		case '\n':
			if line := before[strings.LastIndexByte(before[:i], '\n')+1 : i]; strings.TrimSpace(line) == "" {
				return false
			}
		}
	}
	return false
}
