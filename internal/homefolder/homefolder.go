// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package homefolder finds the folder of a Wallfacer that is told none, and moves the one of
// an earlier version to where it is today.
//
// Paths below the earlier folder are recorded in many places: with the tasks, in what git
// keeps for their working copies, by the programs of the agents and in scripts. So a link
// stays where the folder was, and none of these records changes.
package homefolder

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

const (
	name   = ".latere"
	former = ".wallfacer" // up to version 0.8
)

// MovedFile is in a folder that was moved, and says where it was.
const MovedFile = "moved.json"

type moved struct {
	From string `json:"from"`
}

// In returns the folder of the Wallfacer of a person, by their home folder. It changes
// nothing: as long as only the earlier folder has something of a Wallfacer, it is that one.
func In(home string) string {
	now, was := filepath.Join(home, name), filepath.Join(home, former)
	if IsUsed(now) || isEmpty(was) || isSame(now, was) {
		return now
	}
	return was
}

// IsUsed reports whether a Wallfacer has worked with a folder. Its name does not say so, because
// other programs of Latere can use it. Each start writes format.json. Before there was one, each
// start made worktrees.
func IsUsed(dir string) bool {
	for _, file := range []string{MovedFile, "format.json", "worktrees", "workspaces.json", "workspace-groups.json"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err == nil {
			return true
		}
	}
	return false
}

// isEmpty reports whether a folder has nothing in it, or is none.
func isEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	return len(entries) == 0 && (err == nil || errors.Is(err, fs.ErrNotExist))
}

func isSame(a, b string) bool {
	inA, errA := os.Stat(a)
	inB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(inA, inB)
}

// Known returns the path by which a folder was known first. It is for what is named after the
// path and has to keep its name when the folder moves: the session cookie, and entries in the
// keyring of the system. A copy of a moved folder is another one.
func Known(dir string) string {
	raw, err := wholefile.Read(filepath.Join(dir, MovedFile))
	if err != nil {
		return dir
	}
	var is moved
	if err := json.Unmarshal(raw, &is, jsonopt.Read); err != nil || !isSame(filepath.Join(filepath.Dir(is.From), name), dir) {
		return dir
	}
	return is.From
}

// keepLink sees to it that the earlier path leads to a folder that was moved. The link is
// missing when the move was cut off, or when somebody has deleted it.
func keepLink(now, was string) {
	if isSame(now, was) {
		return
	}
	if !isEmpty(was) {
		logger.Main.Warn("this folder has things of another Wallfacer, which only -home shows", "folder", was, "used", now)
		return
	}
	if _, err := os.Stat(filepath.Join(now, MovedFile)); err != nil {
		return // it was here from the beginning
	}
	err := makeRoom(was)
	if err == nil {
		err = link(was)
	}
	if err != nil {
		logger.Main.Warn("what knows the folder of Wallfacer by its earlier path does not find it", "folder", now, "before", was, "error", err)
	}
}

// link has the earlier path lead to the folder beside it. It names no home folder, which can
// be moved itself. Another start can have been faster.
func link(was string) error {
	if err := os.Symlink(name, was); err != nil && !isSame(filepath.Join(filepath.Dir(was), name), was) {
		return err
	}
	return nil
}

// makeRoom takes a folder without anything in it out of the way.
func makeRoom(dir string) error {
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%w: %s", errTaken, dir)
	}
	return os.Remove(dir) // which refuses one with something in it
}
