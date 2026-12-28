// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package look

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"iter"
	"os"
	"os/exec"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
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
	tracked, err := list(ctx, dir, slices.Concat([]string{"diff", "--name-only", "--no-renames", "-z"}, span, []string{"--"})...)
	if err != nil {
		return nil, err
	}
	var untracked []string
	if to == "" {
		if untracked, err = list(ctx, dir, "ls-files", "-z", "--others", "--exclude-standard"); err != nil {
			return nil, err
		}
	}
	var files []File
	for _, path := range paths.Of(append(tracked, untracked...)) {
		if !strings.HasSuffix(path, "/") { // a repository inside the working copy, which does not land
			files = append(files, File{Folder: folder, Path: path})
		}
	}
	var prints errgroup.Group
	prints.SetLimit(8) // each runs git
	for i := range files {
		f := &files[i]
		prints.Go(func() (err error) {
			f.Print, err = printOf(ctx, dir, span, f.Path, slices.Contains(untracked, f.Path))
			return err
		})
	}
	if err := prints.Wait(); err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	return files, nil
}

func list(ctx context.Context, dir string, args ...string) ([]string, error) {
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("list what has changed in %s: %w", dir, err)
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
}

func printOf(ctx context.Context, dir string, span []string, path string, untracked bool) (string, error) {
	of := append(slices.Clone(span), "--", ":(literal)"+path)
	if untracked {
		of = []string{"--no-index", "--", os.DevNull, path}
	}
	args := gitpatch.Args("diff", append([]string{"--unified=0", "--no-renames", "--binary"}, of...)...)
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if exit := (*exec.ExitError)(nil); untracked && errors.As(err, &exit) && exit.ExitCode() == 1 {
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
