// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"regexp"
	"slices"
	"strings"
)

// taskFilter is what a text typed to find tasks asks for. The filter over the
// board in the console, frontend/src/board/taskFilter.ts, reads a text the same
// way.
type taskFilter struct {
	tags  []string // the task has each of them
	words []string // each is in a text of the task or begins its id
}

// A term is #tag, #"a tag with spaces" or a word. As in the console, a space is
// what Unicode calls one.
var filterTerm = regexp.MustCompile(`#"([^"]*)"?|[^\s\p{Z}]+`)

func parseTaskFilter(text string) (f taskFilter) {
	for _, term := range filterTerm.FindAllStringSubmatch(strings.ToLower(text), -1) {
		tag, isTag := strings.CutPrefix(term[0], "#")
		if strings.HasPrefix(tag, `"`) {
			tag = strings.TrimSpace(term[1])
		}
		switch {
		case !isTag:
			f.words = append(f.words, term[0])
		case tag != "":
			f.tags = append(f.tags, tag)
		}
	}
	return f
}

func (f taskFilter) empty() bool { return len(f.tags)+len(f.words) == 0 }

// match reports whether the task has all that f asks for, and where the first
// word or, without words, the first tag was found.
func (f taskFilter) match(t *Task, entry indexedTaskText) (field, snippet string, ok bool) {
	for _, tag := range f.tags {
		if !slices.ContainsFunc(t.Tags, func(has string) bool { return strings.ToLower(has) == tag }) {
			return "", "", false
		}
	}
	for i, word := range f.words {
		at, text, found := findWord(t, entry, word)
		if !found {
			return "", "", false
		}
		if i == 0 {
			field, snippet = at, text
		}
	}
	if len(f.words) == 0 && len(f.tags) > 0 {
		field, snippet, _ = findWord(t, indexedTaskText{tags: entry.tags}, f.tags[0])
	}
	return field, snippet, true
}
