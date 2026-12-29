// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package oldname finds the name that the program had before, Wallfacer, in the files of its
// repository, and puts the present one in its place. scripts/rename-product.go and a test of
// internal/product use it.
package oldname

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ListFile is the list of what stays, by its path in the repository.
const ListFile = "internal/product/stays.txt"

var old = regexp.MustCompile(`(?i)wallfacer`)

// renamed has the names of which more changes than the name of the program.
var renamed = map[string]string{"WALLFACERD_ADDR": "NEUTRON_WEB_ADDR"}

// A List says where the old name stays.
type List struct {
	rules []*rule
}

type rule struct {
	line    int // in the file, from 1
	pattern *regexp.Regexp
	files   *regexp.Regexp
	used    bool
}

// Read reads a list. A line of it is a regular expression, the files in which it holds, and the
// reason, with tabs between them. What the expression matches stays as it is. The files are
// paths from the root with a space between them, in which * is a part of a name and ** any path.
func Read(text string) (*List, error) {
	l := &List{}
	for i, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := regexp.MustCompile(`\t+`).Split(line, -1)
		if len(parts) != 3 || slices.Contains(parts, "") {
			return nil, fmt.Errorf("line %d: a pattern, files and a reason are expected, with tabs between them", i+1)
		}
		pattern, err := regexp.Compile(parts[0])
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		l.rules = append(l.rules, &rule{line: i + 1, pattern: pattern, files: filesOf(parts[1])})
	}
	return l, nil
}

// filesOf returns an expression for the paths that a list of them names.
func filesOf(list string) *regexp.Regexp {
	var each []string
	for name := range strings.FieldsSeq(list) {
		name = regexp.QuoteMeta(name)
		name = strings.ReplaceAll(name, `\*\*/`, `(.*/)?`)
		name = strings.ReplaceAll(name, `\*\*`, `.*`)
		each = append(each, strings.ReplaceAll(name, `\*`, `[^/]*`))
	}
	return regexp.MustCompile("^(" + strings.Join(each, "|") + ")$")
}

// Left returns where the old name begins in the text of a file, except for the places at which
// it stays.
func (l *List) Left(path, text string) []int {
	places := old.FindAllStringIndex(text, -1)
	if places == nil {
		return nil
	}
	var stay [][]int
	for _, r := range l.rules {
		if !r.files.MatchString(path) {
			continue
		}
		found := r.pattern.FindAllStringIndex(text, -1)
		stay = append(stay, found...)
		r.used = r.used || slices.ContainsFunc(found, func(m []int) bool { return old.MatchString(text[m[0]:m[1]]) })
	}
	var left []int
	for _, at := range places {
		if !slices.ContainsFunc(stay, func(m []int) bool { return m[0] <= at[0] && at[1] <= m[1] }) {
			left = append(left, at[0])
		}
	}
	return left
}

// Replace returns the text of a file with the present name in place of the old one, spelled in
// the same way.
func (l *List) Replace(path, text string) string {
	var b strings.Builder
	done := 0
	for _, at := range l.Left(path, text) {
		was, is := text[at:at+len("wallfacer")], "neutron"
		for name, new := range renamed {
			if strings.HasPrefix(text[at:], name) {
				was, is = name, new
			}
		}
		switch {
		case is != "neutron":
		case was == strings.ToUpper(was):
			is = "NEUTRON"
		case was[0] == 'W':
			is = "Neutron"
		}
		b.WriteString(text[done:at])
		b.WriteString(is)
		done = at + len(was)
	}
	b.WriteString(text[done:])
	return b.String()
}

// Unused returns the lines of the list by which nothing has stayed in any text so far.
func (l *List) Unused() []int {
	var lines []int
	for _, r := range l.rules {
		if !r.used {
			lines = append(lines, r.line)
		}
	}
	return lines
}

// Files returns the texts among the files that git tracks in a repository, by their path.
func Files(root string) (map[string]string, error) {
	list := exec.Command("git", "ls-files", "-z")
	list.Dir = root
	out, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("list the files of %s: %w", root, err)
	}
	texts := map[string]string{}
	for path := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		file := filepath.Join(root, filepath.FromSlash(path))
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			continue // deleted and not committed yet, or a link
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read a file of the repository: %w", err)
		}
		if !bytes.Contains(content[:min(len(content), 8000)], []byte{0}) {
			texts[path] = string(content)
		}
	}
	return texts, nil
}
