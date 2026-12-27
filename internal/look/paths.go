// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package look finds the changes that a person looks at before work lands.
package look

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Paths name files in a repository in the way of a .gitignore file. A path with a
// slash before its end begins at the top of the repository, and any other is found at
// every depth. One that names a folder has all that is in it.
type Paths []string

const (
	maxPaths = 100
	maxPath  = 200 // characters
)

// ErrPath is returned for a path that names nothing.
var ErrPath = errors.New("this is no path in a repository")

// Tidy returns p without empty lines, without space around a path and without one that
// is there twice. The error of a path that cannot be used is an ErrPath and names it.
func (p Paths) Tidy() (Paths, error) {
	tidy := Paths{}
	for _, path := range p {
		path = strings.TrimSpace(path)
		if path == "" || slices.Contains(tidy, path) {
			continue
		}
		// "!" takes a path out of others in a .gitignore file, which nothing here does.
		if len(path) > maxPath || strings.HasPrefix(path, "!") || strings.ContainsAny(path, "\\\n\r\x00") || slices.Contains(strings.Split(path, "/"), "..") || strings.Trim(path, "/") == "" {
			return nil, fmt.Errorf("%w: %q", ErrPath, path)
		}
		tidy = append(tidy, path)
	}
	if len(tidy) > maxPaths {
		return nil, fmt.Errorf("%w: there are more than %d", ErrPath, maxPaths)
	}
	return tidy, nil
}

// Of returns those of the files, which are relative to the top of their repository, that
// p names.
func (p Paths) Of(files []string) []string {
	patterns := make([]*regexp.Regexp, len(p))
	for i, path := range p {
		patterns[i] = pattern(path)
	}
	var named []string
	for _, file := range files {
		if slices.ContainsFunc(patterns, func(r *regexp.Regexp) bool { return r.MatchString(file) }) {
			named = append(named, file)
		}
	}
	return named
}

func pattern(path string) *regexp.Regexp {
	var p strings.Builder
	p.WriteString("^")
	if !strings.Contains(strings.TrimSuffix(path, "/"), "/") {
		p.WriteString("(?:.*/)?")
	}
	for rest := strings.Trim(path, "/"); rest != ""; {
		part, is := 1, "[^/]" // which is what a ? stands for
		switch {
		case strings.HasPrefix(rest, "**/"):
			part, is = 3, "(?:.*/)?"
		case strings.HasPrefix(rest, "**"):
			part, is = 2, ".*"
		case rest[0] == '*':
			is = "[^/]*"
		case rest[0] == '?':
		default:
			if part = strings.IndexAny(rest, "*?"); part < 0 {
				part = len(rest)
			}
			is = regexp.QuoteMeta(rest[:part])
		}
		p.WriteString(is)
		rest = rest[part:]
	}
	p.WriteString("(?:/.*)?$")
	return regexp.MustCompile("(?s)" + p.String()) // of quoted text and what is written above
}
