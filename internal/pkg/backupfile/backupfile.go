// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package backupfile keeps the files of backups in a folder: each is complete or absent,
// only its owner can read it, and of those that are made each day the last seven stay. What
// is in them is for the caller.
package backupfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/product"
)

var (
	// ErrNoFolder is that the folder for the backup is not there.
	ErrNoFolder = errors.New("there is no such folder")
	// ErrNoRight is that nothing can be written into the folder for the backup.
	ErrNoRight = errors.New("nothing can be written into the folder")
)

const (
	// kept is how many daily backups stay.
	kept = 7
	// LookEvery is how often it is looked whether a day has no backup yet.
	LookEvery = time.Minute
	// TryAfter is how long after one that failed the next is tried.
	TryAfter = time.Hour
	// partEnding is that of a backup that is not complete.
	partEnding = ".part"
)

// Write has fill write a file, which must not be there, and returns its size. The file is
// complete or absent.
func Write(file string, fill func(to io.Writer) error) (bytes int64, err error) {
	if _, err := os.Lstat(file); err == nil {
		return 0, fmt.Errorf("write %s: %w", file, fs.ErrExist)
	}
	out, err := beside(file)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = out.Close() // what is in it is of no use
			_ = os.Remove(out.Name())
		}
	}()
	if err := fill(out); err != nil {
		return 0, err
	}
	if bytes, err = out.Seek(0, io.SeekEnd); err != nil {
		return 0, fmt.Errorf("write %s: %w", file, err)
	}
	// Else a crash after the renaming could leave a file with nothing in it.
	if err := errors.Join(out.Sync(), out.Close()); err != nil {
		return 0, fmt.Errorf("write %s: %w", file, err)
	}
	if err := os.Rename(out.Name(), file); err != nil {
		return 0, fmt.Errorf("write %s: %w", file, err)
	}
	return bytes, nil
}

// Try finds out whether a backup can be written into a folder.
func Try(folder string) error {
	try, err := beside(filepath.Join(folder, product.Command))
	if err != nil {
		return err
	}
	return errors.Join(try.Close(), os.Remove(try.Name()))
}

// beside creates the file under whose name a backup is written until it is complete.
// Only its person can read it.
func beside(file string) (*os.File, error) {
	out, err := os.CreateTemp(filepath.Dir(file), "."+filepath.Base(file)+".*"+partEnding)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: %w", ErrNoFolder, err)
	case errors.Is(err, fs.ErrPermission):
		return nil, fmt.Errorf("%w: %w", ErrNoRight, err)
	}
	return out, err
}

// Name returns the name of a backup that is made at a time. start says whose it is.
func Name(start string, at time.Time) string { return start + at.Format("2006-01-02-150405") + ".zip" }

// HasDay reports whether a folder has a backup whose name begins with one of starts and that
// was made on the day of a time.
func HasDay(folder string, at time.Time, starts ...string) (bool, error) {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("%w: %w", ErrNoFolder, err)
	}
	day := at.Format(time.DateOnly)
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return strings.HasPrefix(timeIn(e.Name(), starts), day)
	}), err
}

// timeIn returns what is behind one of starts in the name of a backup, which is its time. It is
// empty for every other file.
func timeIn(name string, starts []string) string {
	for _, start := range starts {
		if rest, ok := strings.CutPrefix(name, start); ok && timeInName.MatchString(rest) {
			return rest
		}
	}
	return ""
}

var timeInName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}\.zip$`)

// DeleteOld deletes the daily backups whose names begin with one of starts but the latest, and
// what is left of those that a crash has ended. It returns why some are still there.
func DeleteOld(folder string, now time.Time, starts ...string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	var daily, gone []string
	for _, e := range entries {
		if timeIn(e.Name(), starts) != "" {
			daily = append(daily, e.Name())
		}
		ours := slices.ContainsFunc(starts, func(start string) bool { return strings.HasPrefix(e.Name(), "."+start) })
		if ours && strings.HasSuffix(e.Name(), partEnding) {
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > 24*time.Hour {
				gone = append(gone, e.Name())
			}
		}
	}
	slices.SortFunc(daily, func(a, b string) int { return strings.Compare(timeIn(a, starts), timeIn(b, starts)) })
	gone = append(gone, daily[:max(0, len(daily)-kept)]...)
	var failed []error
	for _, name := range gone {
		failed = append(failed, os.Remove(filepath.Join(folder, name)))
	}
	return errors.Join(failed...)
}
