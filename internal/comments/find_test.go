// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/comments"
)

// marked reads a text in which the lines that a comment is about end in " <". It returns
// the text without the signs, and the lines, which are none when no line has one.
func marked(text string) (string, comments.Lines) {
	lines := strings.Split(strings.TrimPrefix(text, "\n"), "\n")
	var at comments.Lines
	for i, line := range lines {
		if said, is := strings.CutSuffix(line, " <"); is {
			lines[i], at.To = said, i+1
			if at.From == 0 {
				at.From = i + 1
			}
		}
	}
	return strings.Join(lines, "\n"), at
}

const spec = `
# Comments

## Fields

One is the section.
Two is the hash of the line. <
Three is what stands above it.

## Relay

One is the section.
The server passes it on.
`

const code = `
func Get(id string) (*Task, error) {
	t, ok := tasks[id]
	if !ok {
		return nil, err <
	}
	return t, nil
}

func Put(t *Task) error {
	if t == nil {
		return err
	}
	tasks[t.ID] = t
	return nil
}
`

func TestFind(t *testing.T) {
	for name, tt := range map[string]struct {
		before, after string
		headings      bool
	}{
		"nothing has changed":    {spec, spec, true},
		"lines were added above": {spec, strings.Replace(spec, "## Fields", "Some words.\n\n## Fields", 1), true},
		"the line was changed":   {spec, strings.Replace(spec, "Two is the hash of the line.", "Two is a hash of all lines.", 1), true},
		"the line was changed, and its heading": {spec,
			strings.NewReplacer("## Fields", "## The fields", "Two is the hash of the line.", "Two is a hash of all lines.").Replace(spec), true},
		"the line was moved to another part": {spec, `
# Comments

## Fields

One is the section.
Three is what stands above it.

## Relay

One is the section.
The server passes it on.
Two is the hash of the line. <
`, true},
		"everything was written anew": {spec, "\n# Comments\n\nNothing of it is left.\nIt has other words.\n", true},

		"a line was replaced by several": {code, strings.Replace(code, "		return nil, err <", "		slog.Warn(\"no such task\") <\n		return nil, ErrNotFound <", 1), false},
		"an import was added above the function": {`
package store

func Get() error {
	return err <
}
`, `
package store

import "fmt"

func Get() error {
	return fmt.Errorf("get: %w", err) <
}
`, false},
		// What it says is still there, but in another function.
		"the line was changed, and another one says the same": {
			strings.Replace(code, "return nil, err", "return err", 1), strings.Replace(code, "return nil, err", "return ErrNotFound", 1), false},
		"the function was removed": {strings.Replace(code, "return nil, err", "return err", 1), `
func Put(t *Task) error {
	if t == nil {
		return err
	}
	tasks[t.ID] = t
	return nil
}
`, false},
		"the lines were removed": {`
a := 1
b := 2
log.Print(a, b) <
log.Print("done") <
c := a + b
d := a * b
`, `
a := 1
b := 2
c := a + b
d := a * b
`, false},
		"one of several places with the same surroundings": {`
- run: make
- run: test

- run: make
- run: test <

- run: make
- run: test
`, `
- run: make
- run: test

- run: make
- run: test <

- run: make
- run: test
`, false},
		"it cannot be told which of them it was": {`
- run: make
- run: test

- run: make
- run: test <

- run: make
- run: test

- run: make
- run: test
`, `
# new

# lines

- run: make
- run: test

- run: make
- run: test

- run: make
- run: test

- run: make
- run: test
`, false},
		"a line that begins with # is no heading in code": {`
## a
u = 1
v = 2
x = 3
y = 4 <
z = 5
u += 1
v += 1
`, `
## b
u = 1
v = 2
x = 3
y = 5 <
z = 5
u += 1
v += 1

## a
w = 1
`, false},
		"the first line":           {"\n#!/bin/sh <\nset -e\nmake\n", "\n#!/bin/bash <\nset -e\nmake\n", false},
		"a file that is empty now": {code, "\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			before, at := marked(tt.before)
			after, want := marked(tt.after)
			anchor := comments.AnchorOf(before, at, tt.headings)
			got, found := comments.Find(after, anchor)
			if got != want || found != (want.From > 0) {
				t.Errorf("found at %v (%v), want %v", got, found, want)
			}
		})
	}
}

// Files of Windows have other line ends, and an editor may have changed the spaces.
func TestFind_OtherSpaces(t *testing.T) {
	text, at := marked(code)
	anchor := comments.AnchorOf(text, at, false)
	if got, found := comments.Find(strings.ReplaceAll(text, "\n", " \r\n"), anchor); !found || got != at {
		t.Errorf("found at %v (%v), want %v", got, found, at)
	}
}

// Lines that were never in this text are found when they say enough to be told from others.
func TestFind_LinesSeenInAnotherText(t *testing.T) {
	for seen, want := range map[string]comments.Lines{
		"\treturn nil, errors.New(\"no key\")": {From: 3, To: 3},
		"\treturn nil, fmt.Errorf(\"no key\")": {},
		"}":                                    {},
		"if a {\n":                             {},
	} {
		got, found := comments.Find("if a {\n\tb()\n\treturn nil, errors.New(\"no key\")\n}\n", comments.AnchorOfSeen(seen, 1))
		if got != want || found != (want.From > 0) {
			t.Errorf("%q is found at %v (%v), want %v", seen, got, found, want)
		}
	}
}

func TestSays(t *testing.T) {
	text := "a := 1\n\tb := 2\n\nc := 3\n"
	for seen, tt := range map[string]struct {
		at   comments.Lines
		want bool
	}{
		"a := 1":           {comments.Lines{From: 1, To: 1}, true},
		"\tb  :=  2  ":     {comments.Lines{From: 2, To: 2}, true},
		"a := 1\n\tb := 2": {comments.Lines{From: 1, To: 2}, true},
		"":                 {comments.Lines{From: 3, To: 3}, true},
		"b := 3":           {comments.Lines{From: 2, To: 2}, false},
		"c := 3\nd := 4":   {comments.Lines{From: 4, To: 5}, false},
		"c := 3\n":         {comments.Lines{From: 4, To: 4}, false},
		"a := 1\n":         {comments.Lines{From: 2, To: 1}, false},
		"what was above":   {comments.Lines{From: 0, To: 0}, false},
	} {
		if got := comments.Says(text, tt.at, seen); got != tt.want {
			t.Errorf("lines %v say %q: %v, want %v", tt.at, seen, got, tt.want)
		}
	}
}
