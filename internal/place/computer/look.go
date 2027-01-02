// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"iter"
	"os"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// LookAt reads a copy whose files are away from what it has put away of them.
func (w work) LookAt(ctx context.Context, folder, since string, paths look.Paths) ([]look.File, error) {
	c := workcopy.Copy{Folder: folder, Dir: w.task.WorktreePaths[folder]}
	stands := workingCopy{at: c}.Stands(ctx)
	if stands == place.Missing || len(paths) == 0 {
		return nil, nil
	}
	from, to := since, ""
	if from == "" {
		var err error
		if from, err = w.Begins(ctx, folder); err != nil {
			return nil, err
		}
	}
	if stands == place.Away {
		var err error
		if to, err = c.Content(ctx); err != nil {
			return nil, err
		}
	}
	dir := workcopy.At(c.Dir)
	changed, err := changedIn(ctx, dir, from, to)
	if err != nil {
		return nil, err
	}
	var files []look.File
	for _, path := range paths.Of(slices.Concat(changed.Tracked, changed.Untracked)) {
		if !strings.HasSuffix(path, "/") { // a repository inside the working copy, which does not land
			files = append(files, look.File{Folder: folder, Path: path})
		}
	}
	span := []string{from}
	if to != "" {
		span = append(span, to)
	}
	var prints errgroup.Group
	prints.SetLimit(8) // each runs git
	for i := range files {
		f := &files[i]
		prints.Go(func() (err error) {
			f.Print, err = printOf(ctx, dir, span, f.Path, slices.Contains(changed.Untracked, f.Path))
			return err
		})
	}
	if err := prints.Wait(); err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b look.File) int { return cmp.Compare(a.Path, b.Path) })
	return files, nil
}

// changedIn returns what has changed from a commit to another one, or without that to what is there.
func changedIn(ctx context.Context, dir, from, to string) (gitchanges.Files, error) {
	if to == "" {
		return gitchanges.Since(ctx, dir, from)
	}
	between, err := gitchanges.Between(ctx, dir, from, to)
	return gitchanges.Files{Tracked: between}, err
}

// printOf returns the print of the change to a file, see [look.File].
func printOf(ctx context.Context, dir string, span []string, path string, untracked bool) (string, error) {
	of := append(slices.Clone(span), "--", ":(literal)"+path)
	if untracked {
		of = []string{"--no-index", "--", os.DevNull, path}
	}
	args := gitpatch.Args("diff", append([]string{"--unified=0", "--no-renames", "--binary"}, of...)...)
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if untracked && gitrun.SaidNo(ctx, err) {
		err = nil // the two differ
	}
	if err != nil {
		return "", fmt.Errorf("read what has changed in %s: %w", path, err)
	}
	sum := sha256.New()
	for line := range changesIn(string(out)) {
		sum.Write([]byte(line)) // which never fails
	}
	return hex.EncodeToString(sum.Sum(nil))[:32], nil
}

// changesIn returns the lines of the diff of one file without those that say where the
// change is: they move when others change the rest of the file.
func changesIn(diff string) iter.Seq[string] {
	return func(yield func(string) bool) {
		head := true
		for line := range strings.Lines(diff) {
			if strings.HasPrefix(line, "@@ ") {
				head = false // from here on a line can begin like a name, as the removed "-- a" does
				continue
			}
			names := head && slices.ContainsFunc([]string{"diff --git ", "index ", "--- ", "+++ "}, func(begin string) bool { return strings.HasPrefix(line, begin) })
			if !names && !yield(line) {
				return
			}
		}
	}
}
