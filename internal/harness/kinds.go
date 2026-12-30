// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
)

// KindOf takes the name of a model apart: claude-opus-5-6 and anthropic/claude-opus-5.6 are of
// the kind claude-opus, in the version 5 6. A name without a version has none.
func KindOf(name string) (kind string, version []int) {
	name = name[strings.LastIndexByte(name, '/')+1:]
	var words []string
	for word := range strings.FieldsFuncSeq(strings.ToLower(name), func(r rune) bool { return r == '-' || r == '.' || r == '_' }) {
		switch n, err := strconv.Atoi(word); {
		case err != nil:
			words = append(words, word)
		case n < 1000: // a longer number is the date of a version
			version = append(version, n)
		}
	}
	return strings.Join(words, "-"), version
}

// wellKnown are the kinds that a person sees first in a long list, in the order in which one is
// the default.
var wellKnown = []string{"claude-opus", "claude-sonnet", "claude-haiku", "claude-fable", "gpt-sol", "gpt-astra", "gpt-terra", "gpt-luna"}

// Newest returns the model to take among those that an address has: the newest of the first
// well known kind that is there.
func Newest(names []string) string {
	for _, kind := range wellKnown {
		if name := NewestOf(kind, names); name != "" {
			return name
		}
	}
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// NewestOf returns the newest model of a kind, and nothing when there is none.
func NewestOf(kind string, names []string) string {
	newest, version := "", []int(nil)
	for _, name := range names {
		if of, v := KindOf(name); of == kind && (newest == "" || slices.Compare(v, version) > 0) {
			newest, version = name, v
		}
	}
	return newest
}

// offers returns the models of an account that lists its own: the newest of each kind that is
// well known, and then all others.
func offers(a account.ID, names []string) []Model {
	var list []Model
	for _, kind := range wellKnown {
		if name := NewestOf(kind, names); name != "" {
			list = append(list, Model{ID: string(a) + "/" + name, Label: labelOf(name)})
		}
	}
	first := len(list)
	for _, name := range slices.Sorted(slices.Values(names)) {
		id := string(a) + "/" + name
		if !slices.ContainsFunc(list[:first], func(m Model) bool { return m.ID == id }) {
			list = append(list, Model{ID: id, Label: labelOf(name), Older: true})
		}
	}
	return list
}

// labelOf returns the name of a model for people: Opus 5.6 for anthropic/claude-opus-5.6. One
// that is not well known keeps its name.
func labelOf(name string) string {
	kind, version := KindOf(name)
	maker, word, ok := strings.Cut(kind, "-")
	if !slices.Contains(wellKnown, kind) || !ok || len(version) == 0 {
		return name
	}
	numbers := make([]string, len(version))
	for i, n := range version {
		numbers[i] = strconv.Itoa(n)
	}
	word, number := strings.ToUpper(word[:1])+word[1:], strings.Join(numbers, ".")
	if maker == "gpt" {
		return "GPT-" + number + " " + word
	}
	return word + " " + number
}
