// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/place"
)

// Entry asks for the kind of what is there first, because git shows each kind in another way.
func (r repository) Entry(ctx context.Context, commit, path string) (place.Entry, error) {
	object := commit + ":"
	if path != "." {
		object += path
	}
	kind, err := cmdexec.Git(string(r), "cat-file", "-t", object).WithContext(ctx).Output()
	if err != nil {
		return place.Entry{}, fs.ErrNotExist // git ends in the same way for all that it cannot find
	}
	switch kind {
	case "tree":
		names, err := cmdexec.Git(string(r), "ls-tree", "--full-tree", "--name-only", "-z", object).WithContext(ctx).OutputBytes()
		if err != nil {
			return place.Entry{}, fmt.Errorf("list %s: %w", path, err)
		}
		return place.Entry{IsFolder: true, Names: byZero(names)}, nil
	case "blob":
		text, err := cmdexec.Git(string(r), "cat-file", "blob", object).WithContext(ctx).OutputBytes()
		if err != nil {
			return place.Entry{}, fmt.Errorf("read %s: %w", path, err)
		}
		return place.Entry{Text: text}, nil
	}
	return place.Entry{}, fs.ErrNotExist
}

func (r repository) All(ctx context.Context, commit string) ([]string, error) {
	return r.names(ctx, "ls-tree", "-r", "--full-tree", "--name-only", "-z", commit)
}

func (r repository) Find(ctx context.Context, commit, words string) ([]string, error) {
	// Without the setting git writes a name that is not ASCII in a form of its own, and nobody finds the file by that.
	out, err := cmdexec.Git(string(r), "-c", "core.quotePath=false", "grep", "--no-color", "-I", "-n", "-F", "--full-name", "-e", words, commit, "--", ":/").WithContext(ctx).OutputBytes()
	if gitrun.SaidNo(ctx, err) {
		return nil, nil // nothing has them
	}
	if err != nil {
		return nil, err
	}
	var found []string
	for line := range strings.Lines(strings.ToValidUTF8(string(out), "\uFFFD")) {
		found = append(found, strings.TrimPrefix(strings.TrimSuffix(line, "\n"), commit+":"))
	}
	return found, nil
}

func (r repository) Fork(ctx context.Context, one, other string) (string, error) {
	return cmdexec.Git(string(r), "merge-base", one, other).WithContext(ctx).Output()
}

func (r repository) Diff(ctx context.Context, from, to string) (string, error) {
	out, err := cmdexec.Git(string(r), gitpatch.Args("diff", from, to, "--")...).WithContext(ctx).OutputBytes()
	return strings.ToValidUTF8(string(out), "\uFFFD"), err
}
