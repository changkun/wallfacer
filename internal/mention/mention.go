// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package mention reads the links by which a text names a task or a spec, as in
// [Export the week](task:1a2b3c4d) and [Export](spec:specs/export.md). The console
// writes and draws them (frontend/src/lib/named.ts), and agents use them as well.
package mention

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Kind is what a link names.
type Kind string

// The kinds are the schemes of the links.
const (
	Task Kind = "task"
	Spec Kind = "spec"
)

// Named is a task or a spec that a text names.
type Named struct {
	Kind Kind
	Of   string // the ID of a task, or the first 8 characters of it, and the path of a spec
}

var (
	// An address with a space or a parenthesis in it stands between < and >.
	link = regexp.MustCompile(`\]\((?:<((?:task|spec):[^<>\n]+)>|((?:task|spec):[^\s()<>]+))\)`)
	id   = regexp.MustCompile(`^[0-9a-f]{8}(?:(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})?$`)
)

// In returns what a text names, each once, in the order of the text.
func In(text string) []Named {
	var all []Named
	for _, found := range link.FindAllStringSubmatch(text, -1) {
		address, err := url.PathUnescape(found[1] + found[2])
		if err != nil {
			address = found[1] + found[2] // a % that stands for itself
		}
		kind, of, _ := strings.Cut(address, ":")
		n := Named{Kind(kind), of}
		if n.isExact() && !slices.Contains(all, n) {
			all = append(all, n)
		}
	}
	return all
}

// isExact reports whether it is what such a link can have. Anyone can write one, so the path
// of a spec leads nowhere but down.
func (n Named) isExact() bool {
	if n.Kind == Task {
		return id.MatchString(n.Of)
	}
	return strings.HasSuffix(n.Of, ".md") && !strings.ContainsAny(n.Of, "\\:?#<>\"\n") &&
		!path.IsAbs(n.Of) && path.Clean(n.Of) == n.Of && !strings.HasPrefix(n.Of, "../")
}
