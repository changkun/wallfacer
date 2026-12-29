// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A KindCount is how many commits are of one kind.
//
//ts:export CommitKind
type KindCount struct {
	Name    string `json:"name"` // empty for all that are of no kind or of a rare one
	Commits int    `json:"commits"`
}

// A subject names its kind before a colon: "feat(board): …", "fix!: …", "board: …" or
// "internal/board: …".
var beforeColon = regexp.MustCompile(`^([\p{L}\d][\p{L}\d_.-]{0,23})(?:/[^\s:()]*)?(?:\([^()]*\))?!?: `)

// KindOf returns the kind that the subject of a commit names, or "". That is a word such as
// feat or fix, or the first part of a path.
func KindOf(subject string) string {
	m := beforeColon.FindStringSubmatch(subject)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// The words for kinds that are in use everywhere. Others, such as the parts of the code, are a
// matter of the repository and say nothing about its users.
var (
	features     = []string{"feat", "feature"}
	forUsers     = []string{"fix", "perf", "revert"}
	housekeeping = []string{"docs", "doc", "test", "tests", "refactor", "chore", "build", "ci", "style", "deps"}
)

// IsFeature reports whether commits of a kind bring something new.
func IsFeature(kind string) bool { return slices.Contains(features, kind) }

// IsHousekeeping reports whether commits of a kind change nothing for those who use the software.
func IsHousekeeping(kind string) bool { return slices.Contains(housekeeping, kind) }

var afterKind = regexp.MustCompile(`^([\p{L}\d]+)(?:\([^()]*\))?!?: +(.+)$`)

// Sentence returns what a subject says without the word for its kind, where that is in use
// everywhere: "fix(cli): count the empty lines" is "Count the empty lines".
func Sentence(subject string) string {
	m := afterKind.FindStringSubmatch(subject)
	if m == nil {
		return subject
	}
	if kind := strings.ToLower(m[1]); !IsFeature(kind) && !IsHousekeeping(kind) && !slices.Contains(forUsers, kind) {
		return subject
	}
	first, size := utf8.DecodeRuneInString(m[2])
	return string(unicode.ToUpper(first)) + m[2][size:]
}

var broken = regexp.MustCompile(`(?m)^BREAKING[ -]CHANGE: `)

// Breaks reports whether a commit says that what others rely on is different after it: with a
// "!" before the colon of its subject, or in a line of its message.
func (c Commit) Breaks() bool {
	before, _, _ := strings.Cut(c.Subject, ": ")
	return KindOf(c.Subject) != "" && strings.HasSuffix(before, "!") || broken.MatchString(c.Body)
}

// mostKinds is how many colors a person tells apart in one drawing.
const mostKinds = 4

// Kinds counts the kinds of commits, the most frequent first and the rare ones together at
// the end. Where fewer than half of the commits name one, the few that do say nothing about
// the rest, and all are counted together.
func Kinds(commits []Commit) []KindCount {
	counted := map[string]int{}
	for _, c := range commits {
		counted[KindOf(c.Subject)]++
	}
	rest := counted[""]
	delete(counted, "")
	if 2*rest > len(commits) || len(counted) == 0 {
		return []KindCount{{Commits: len(commits)}}
	}
	kinds := make([]KindCount, 0, len(counted))
	for name, n := range counted {
		kinds = append(kinds, KindCount{name, n})
	}
	slices.SortFunc(kinds, func(a, b KindCount) int {
		return cmp.Or(cmp.Compare(b.Commits, a.Commits), cmp.Compare(a.Name, b.Name))
	})
	for _, k := range kinds[min(mostKinds, len(kinds)):] {
		rest += k.Commits
	}
	kinds = kinds[:min(mostKinds, len(kinds))]
	if rest > 0 {
		kinds = append(kinds, KindCount{Commits: rest})
	}
	return kinds
}
