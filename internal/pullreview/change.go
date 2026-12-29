// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
)

// A Change is what the commits of a pull request do to a repository, which has them.
type Change struct {
	folder string
	head   string // the last of them
	since  string // the commit of the target that they begin at
	target string // the last commit of the target
}

// Between returns the change from the target of a pull request to its last commit.
func Between(ctx context.Context, folder, target, head string) (Change, error) {
	c := Change{folder: folder, head: head, target: target}
	since, err := c.git(ctx, "merge-base", target, head)
	if err != nil {
		return Change{}, fmt.Errorf("find where the pull request begins: %w", err)
	}
	c.since = strings.TrimSpace(string(since))
	return c, nil
}

func (c Change) git(ctx context.Context, args ...string) ([]byte, error) {
	return cmdexec.Git(c.folder, args...).WithContext(ctx).OutputBytes()
}

// Patch returns the change as git writes it.
func (c Change) Patch(ctx context.Context) (string, error) {
	out, err := c.git(ctx, gitpatch.Args("diff", c.since, c.head, "--")...)
	if err != nil {
		return "", fmt.Errorf("read the change: %w", err)
	}
	return strings.ToValidUTF8(string(out), "\uFFFD"), nil
}

// errNotThere is that the repository has nothing at a path.
var errNotThere = errors.New("there is no such file or folder")

// inside returns a path as git names it, or "" for one that leads out of the repository.
// The root is ".".
func inside(name string) string {
	name = path.Clean(strings.TrimPrefix(strings.TrimSpace(name), "/"))
	if name == ".." || strings.HasPrefix(name, "../") {
		return ""
	}
	return name
}

// file returns a file at a commit, or the names in a folder. A link is where it leads to, as
// text.
func (c Change) file(ctx context.Context, commit, name string) (text string, folder bool, err error) {
	name = inside(name)
	if name == "" {
		return "", false, errNotThere
	}
	object := commit + ":"
	if name != "." {
		object += name
	}
	kind, err := c.git(ctx, "cat-file", "-t", object)
	if err != nil {
		return "", false, errNotThere // or of another kind, such as a repository inside this one
	}
	switch strings.TrimSpace(string(kind)) {
	case "tree":
		out, err := c.git(ctx, "ls-tree", "--name-only", "-z", object)
		if err != nil {
			return "", false, fmt.Errorf("list %s: %w", name, err)
		}
		return strings.ReplaceAll(strings.TrimSuffix(string(out), "\x00"), "\x00", "\n"), true, nil
	case "blob":
		out, err := c.git(ctx, "cat-file", "blob", object)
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

// find returns the lines that have some words, as "path:line:text". The words are no pattern.
func (c Change) find(ctx context.Context, words string) ([]string, error) {
	out, err := c.git(ctx, "grep", "--no-color", "-I", "-n", "-F", "-e", words, c.head, "--")
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return nil, nil // nothing has them
	}
	if err != nil {
		return nil, fmt.Errorf("search for %s: %w", strconv.Quote(words), err)
	}
	var found []string
	for line := range strings.Lines(strings.ToValidUTF8(string(out), "\uFFFD")) {
		found = append(found, strings.TrimPrefix(strings.TrimSuffix(line, "\n"), c.head+":"))
	}
	return found, nil
}

// ruleFiles are where a repository says how it wants to be worked on. Each program for agents
// has a file of its own, and a repository has those of the programs that its people use.
var ruleFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md", ".cursorrules"}

// rules returns what the repository asks of those who change it, as the target has it. What
// the pull request writes there is only a change like any other.
func (c Change) rules(ctx context.Context) string {
	var parts, seen []string
	for _, name := range ruleFiles {
		text, folder, err := c.file(ctx, c.target, name)
		if text = strings.TrimSpace(text); err != nil || folder || text == "" || slices.Contains(seen, text) {
			continue
		}
		seen = append(seen, text) // the same rules are often there under several names
		parts = append(parts, "From "+name+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}
