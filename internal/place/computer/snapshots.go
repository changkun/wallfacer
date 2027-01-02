// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/workcopy"
)

func (c workingCopy) Snapshot(ctx context.Context) (string, error) {
	return gittree.Of(ctx, c.at.Dir)
}

func (c workingCopy) Differ(ctx context.Context, before, after string) (changed, added []string, err error) {
	return gittree.Changes(ctx, c.at.Dir, before, after)
}

func (c workingCopy) LastChange(_ context.Context, files ...string) (last time.Time, err error) {
	for _, file := range files {
		at, err := lastChange(filepath.Join(c.at.Dir, filepath.FromSlash(file)))
		if err != nil {
			return time.Time{}, err
		}
		if at.After(last) {
			last = at
		}
	}
	return last, nil
}

// lastChange returns when a file was written, or for one that is deleted when the folder in which
// it was has changed.
func lastChange(file string) (time.Time, error) {
	info, err := os.Lstat(file)
	for errors.Is(err, fs.ErrNotExist) && filepath.Dir(file) != file {
		file = filepath.Dir(file)
		info, err = os.Stat(file)
	}
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

func (c workingCopy) TakeBack(ctx context.Context, snapshot string) (changed, added []string, err error) {
	now, err := c.Snapshot(ctx)
	if err != nil {
		return nil, nil, err
	}
	if changed, added, err = c.Differ(ctx, snapshot, now); err != nil {
		return nil, nil, err
	}
	return changed, added, gittree.Restore(ctx, c.at.Dir, snapshot, changed)
}

func (c workingCopy) PutBack(ctx context.Context, commit, snapshot string) error {
	steps := [][]string{{"reset", "-q", "--hard", commit}, {"clean", "-fdq"}}
	if snapshot != "" {
		steps = append(steps, []string{"read-tree", "-m", "-u", "HEAD", snapshot}, []string{"reset", "-q"})
	}
	for _, args := range steps {
		if out, err := cmdexec.Git(c.at.Dir, args...).WithContext(ctx).Combined(); err != nil {
			err = fmt.Errorf("git %s in %s: %w", args[0], c.at.Dir, err)
			if out = strings.TrimSpace(out); out != "" {
				err = fmt.Errorf("%w: %s", err, out)
			}
			return err
		}
	}
	return nil
}

func (c workingCopy) Note(ctx context.Context) ([]byte, error) { return workcopy.Note(ctx, c.at.Dir) }

func (c workingCopy) SetNote(ctx context.Context, note []byte) error {
	return workcopy.SetNote(ctx, c.at.Dir, note)
}

// Ignore writes the rule into the repository of the copy and not into a file of the work.
func (c workingCopy) Ignore(ctx context.Context, name string) error {
	repo, err := gitfolder.Of(ctx, c.at.Dir)
	if err != nil {
		return err
	}
	file := filepath.Join(repo.Common, "info", "exclude")
	if isOurs, err := relpath.Contains(filepath.Dir(c.at.Dir), file); err != nil || !isOurs {
		return err // a worktree of the person's repository, whose rules are theirs
	}
	rule := "/" + name + "/"
	content, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) || slices.Contains(strings.Split(string(content), "\n"), rule) {
		return err
	}
	// It keeps its time, by which a copy finds out that the person has changed theirs since.
	was, statErr := os.Stat(file)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		content = append(content, '\n')
	}
	if err := os.WriteFile(file, append(content, rule+"\n"...), 0o644); err != nil || statErr != nil {
		return err
	}
	return os.Chtimes(file, was.ModTime(), was.ModTime())
}
