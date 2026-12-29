// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package evidence

import (
	"regexp"
	"slices"
	"strings"
)

// Given returns the requirements that a task was given: the lines of those that its person has
// written, and the list below the heading "Acceptance" in its prompt, which the text of a spec
// has. They are numbered in this order.
func Given(written, prompt string) []string {
	given := entriesOf(written, false)
	for _, says := range entriesOf(acceptance(prompt), true) {
		if !slices.Contains(given, says) {
			given = append(given, says)
		}
	}
	return given
}

var (
	bullet     = regexp.MustCompile(`^(?:[-*+]|\d{1,3}[.)])[ \t]+(?:\[[ xX]\][ \t]+)?(.*)$`)
	heading    = regexp.MustCompile(`^(#{1,6})[ \t]+(.*)$`)
	acceptedBy = regexp.MustCompile(`(?i)^acceptance(?: (?:criteria|criterion|tests?))?[ \t]*:?[ \t]*#*$`)
)

// entriesOf returns the entries of the lists in a Markdown text, each in one line, with what is
// indented below it. Lines beside the lists are entries too, unless only the lists count.
func entriesOf(text string, onlyLists bool) []string {
	var all []string
	open, follows, indent := false, false, 0 // follows: the line before belongs to the entry
	for line := range outsideFences(text) {
		bare := strings.TrimSpace(line)
		at := len(line) - len(strings.TrimLeft(line, " \t"))
		found := bullet.FindStringSubmatch(bare)
		switch {
		case bare == "":
			follows = false
			continue
		case heading.MatchString(bare), strings.HasPrefix(bare, "<!--"):
			open = false
			continue
		case open && (at > indent || onlyLists && follows && found == nil):
			all[len(all)-1] += " " + bare
			continue
		case found != nil:
			bare = strings.TrimSpace(found[1])
		case onlyLists:
			open = false
			continue
		}
		if bare != "" {
			all = append(all, bare)
		}
		open, follows, indent = bare != "", true, at
	}
	return all
}

// acceptance returns what stands below the heading "Acceptance".
func acceptance(text string) string {
	var below strings.Builder
	level := 0
	for line := range outsideFences(text) {
		if h := heading.FindStringSubmatch(line); h != nil {
			switch {
			case level == 0 && acceptedBy.MatchString(h[2]):
				level = len(h[1])
				continue
			case level > 0 && len(h[1]) <= level:
				return below.String()
			}
		}
		if level > 0 {
			below.WriteString(line + "\n")
		}
	}
	return below.String()
}

// outsideFences returns the lines of a Markdown text that are no code in a fence.
func outsideFences(text string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		fenced := false
		for line := range strings.Lines(text) {
			line = strings.TrimRight(line, " \t\r\n")
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				fenced = !fenced
				continue
			}
			if !fenced && !yield(line) {
				return
			}
		}
	}
}
