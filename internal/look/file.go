// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package look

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

	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
)

// A File is a change to one file that a person looks at before it lands.
//
//ts:export LookFile
type File struct {
	Folder string `json:"folder"`
	Path   string `json:"path"` // in the repository
	// Print tells this change from any other to the file. It stays the same while the
	// work is only put on other commits.
	Print string `json:"print"`
}

// Missing returns those of the changes now that are not among seen, so that somebody
// still has to look at them.
func Missing(now, seen []File) []File {
	return slices.DeleteFunc(slices.Clone(now), func(f File) bool { return slices.Contains(seen, f) })
}

// Read returns the changes to the files that paths name, in the working copy dir of the
// folder and since the commit from. What is not committed yet counts as well. A working copy
// without files is read at the commit to, which is empty for one that has them.
func Read(ctx context.Context, folder, dir, from, to string, paths Paths) ([]File, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	span := []string{from}
	if to != "" {
		span = append(span, to)
	}
	changed, err := changedIn(ctx, dir, from, to)
	if err != nil {
		return nil, err
	}
	var files []File
	for _, path := range paths.Of(slices.Concat(changed.Tracked, changed.Untracked)) {
		if !strings.HasSuffix(path, "/") { // a repository inside the working copy, which does not land
			files = append(files, File{Folder: folder, Path: path})
		}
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
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	return files, nil
}

func changedIn(ctx context.Context, dir, from, to string) (gitchanges.Files, error) {
	if to == "" {
		return gitchanges.Since(ctx, dir, from)
	}
	between, err := gitchanges.Between(ctx, dir, from, to)
	return gitchanges.Files{Tracked: between}, err
}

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
