// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package codebase takes text out of a repository as it is at a commit, for an agent that has
// no tools and says what it wants to see. Git reads no file outside of the repository and
// follows no link, so nothing else of the computer can be reached.
package codebase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/pkg/gitrun"
)

const (
	// MostLines is how many lines of a file one answer has at most.
	MostLines  = 400
	mostHits   = 60 // lines with the words of a search
	longestHit = 240
)

// A Tree is a repository at a commit.
type Tree struct {
	Folder string
	Commit string
}

func (t Tree) git(ctx context.Context, args ...string) ([]byte, error) {
	return cmdexec.Git(t.Folder, args...).WithContext(ctx).OutputBytes()
}

// errNotThere is that the repository has nothing at a path.
var errNotThere = errors.New("there is no such file or folder")

// Inside returns a path as git names it, or "" for one that leads out of the repository.
// The root is ".".
func Inside(name string) string {
	name = path.Clean(strings.TrimPrefix(strings.TrimSpace(name), "/"))
	if name == ".." || strings.HasPrefix(name, "../") {
		return ""
	}
	return name
}

// File returns a file, or the names in a folder. A link is where it leads to, as text.
func (t Tree) File(ctx context.Context, name string) (text string, folder bool, err error) {
	name = Inside(name)
	if name == "" {
		return "", false, errNotThere
	}
	object := t.Commit + ":"
	if name != "." {
		object += name
	}
	kind, err := t.git(ctx, "cat-file", "-t", object)
	if err != nil {
		return "", false, errNotThere // or of another kind, such as a repository inside this one
	}
	switch strings.TrimSpace(string(kind)) {
	case "tree":
		out, err := t.git(ctx, "ls-tree", "--name-only", "-z", object)
		if err != nil {
			return "", false, fmt.Errorf("list %s: %w", name, err)
		}
		return strings.ReplaceAll(strings.TrimSuffix(string(out), "\x00"), "\x00", "\n"), true, nil
	case "blob":
		out, err := t.git(ctx, "cat-file", "blob", object)
		if err != nil {
			return "", false, fmt.Errorf("read %s: %w", name, err)
		}
		if bytes.IndexByte(out, 0) >= 0 {
			return "", false, errors.New("it is a binary file")
		}
		return strings.ToValidUTF8(string(out), "\uFFFD"), false, nil
	}
	return "", false, errNotThere
}

// Names returns the names of all files, or of what is at the top when there are more than most.
func (t Tree) Names(ctx context.Context, most int) string {
	out, err := t.git(ctx, "ls-tree", "-r", "--name-only", "-z", t.Commit)
	names := strings.Split(strings.TrimSuffix(strings.ToValidUTF8(string(out), "\uFFFD"), "\x00"), "\x00")
	if err == nil && len(names) <= most {
		return strings.Join(names, "\n")
	}
	_, top := t.Lines(ctx, ".", 0, 0)
	return top
}

// Find returns the lines that have some words, as "path:line:text". The words are no pattern.
func (t Tree) Find(ctx context.Context, words string) ([]string, error) {
	out, err := t.git(ctx, "grep", "--no-color", "-I", "-n", "-F", "-e", words, t.Commit, "--")
	if gitrun.SaidNo(ctx, err) {
		return nil, nil // nothing has them
	}
	if err != nil {
		return nil, fmt.Errorf("search for %s: %w", strconv.Quote(words), err)
	}
	var found []string
	for line := range strings.Lines(strings.ToValidUTF8(string(out), "\uFFFD")) {
		found = append(found, strings.TrimPrefix(strings.TrimSuffix(line, "\n"), t.Commit+":"))
	}
	return found, nil
}

// ruleFiles are where a repository says how it wants to be worked on. Each program for agents
// has a file of its own, and a repository has those of the programs that its people use.
var ruleFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md", ".cursorrules"}

// Rules returns what the repository asks of those who change it.
func (t Tree) Rules(ctx context.Context) string {
	var parts, seen []string
	for _, name := range ruleFiles {
		text, folder, err := t.File(ctx, name)
		if text = strings.TrimSpace(text); err != nil || folder || text == "" || slices.Contains(seen, text) {
			continue
		}
		seen = append(seen, text) // the same rules are often there under several names
		parts = append(parts, "From "+name+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// Cut leaves out the end of a long text, and says so.
func Cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return sanitize.TruncateBytes(text, limit) + "\n[The rest is left out.]"
}

// Hits returns the lines that have some words, or why there are none, below a name for them.
func (t Tree) Hits(ctx context.Context, words string) (name, text string) {
	name = fmt.Sprintf("Lines with %q", words)
	found, err := t.Find(ctx, words)
	switch {
	case err != nil:
		return name, "The search failed."
	case len(found) == 0:
		return name, "There are none."
	}
	for i, line := range found[:min(len(found), mostHits)] {
		found[i] = sanitize.Truncate(line, longestHit)
	}
	if more := len(found) - mostHits; more > 0 {
		found = append(found[:mostHits], fmt.Sprintf("[%d more are left out.]", more))
	}
	return name, strings.Join(found, "\n")
}

// Lines returns the lines of a file with their numbers, the names in a folder, or why there is
// nothing, below a name for them. from and to can be 0.
func (t Tree) Lines(ctx context.Context, file string, from, to int) (name, text string) {
	text, folder, err := t.File(ctx, file)
	switch {
	case err != nil:
		return file, "It cannot be read: " + err.Error() + "."
	case folder:
		return "The folder " + file, text
	case text == "":
		return file, "It is empty."
	}
	all := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	from = min(max(from, 1), len(all))
	last := min(len(all), from+MostLines-1)
	if to != 0 {
		last = min(max(to, from), last)
	}
	var out strings.Builder
	for i, line := range all[from-1 : last] {
		fmt.Fprintf(&out, "%6d %s\n", from+i, line)
	}
	return fmt.Sprintf("%s, lines %d to %d of %d", file, from, last, len(all)), strings.TrimSuffix(out.String(), "\n")
}
