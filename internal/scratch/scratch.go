// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package scratch gives a server a folder for files that are needed only while it runs, such as
// what an agent has to read.
//
// Whoever makes such a file removes it when it is done, but a server that is killed is never done.
// In the temporary folder of the system nobody can remove what it leaves, because nobody knows
// whether another server is using it. Here a server says so with a lock, which ends with it.
package scratch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
)

// startsFile is locked while a server makes its folder and removes those that were left.
const startsFile = "starts.lock"

// longEnough is how old a folder is that no server of an earlier version is using any more.
const longEnough = 24 * time.Hour

// A Folder is that of one server. Only the person can read what is in it.
type Folder struct {
	path string
	lock *folderlock.Lock // nil on a disk that has no locks
}

// Make makes a folder for this server in place, where all servers with the same settings have
// theirs, and removes those of servers that have ended without doing it. It waits until ctx ends
// for another one that does the same at this moment. Before a folder that was left is removed,
// before gets its path, to undo what the files there are not all of.
//
// On a disk without locks nothing says which servers run, and everything stays.
func Make(ctx context.Context, place string, before func(ctx context.Context, left string) error) (*Folder, error) {
	if err := os.MkdirAll(place, 0o755); err != nil {
		return nil, fmt.Errorf("make a folder for temporary files: %w", err)
	}
	// A folder that was made a moment ago has no lock yet, and looks like one that was left.
	starts, err := folderlock.Wait(ctx, filepath.Join(place, startsFile))
	if errors.Is(err, folderlock.ErrInUse) {
		return nil, fmt.Errorf("wait for another Wallfacer that removes temporary files: %w", err)
	}
	defer starts.Close()
	if err == nil {
		removeLeft(ctx, place, before)
	}
	path, failed := os.MkdirTemp(place, strconv.Itoa(os.Getpid())+"-")
	if failed != nil {
		return nil, fmt.Errorf("make a folder for temporary files: %w", failed)
	}
	f := &Folder{path: path}
	if err == nil {
		f.lock, err = folderlock.Replace(path)
	}
	if err != nil {
		logger.Main.Warn("temporary files will stay if Wallfacer is killed", "folder", path, "error", err)
	}
	return f, nil
}

// Path is where the folder is.
func (f *Folder) Path() string { return f.path }

// Remove removes the folder with all that is in it.
func (f *Folder) Remove() {
	f.lock.Close() // first, because Windows removes no file that is open
	if err := os.RemoveAll(f.path); err != nil {
		logger.Main.Warn("temporary files stay until the next start", "folder", f.path, "error", err)
	}
}

// removeLeft removes the folders in place that no server has. Earlier versions had theirs there
// without a lock. One of them can still run, with other tasks, so these go only when they are old.
func removeLeft(ctx context.Context, place string, before func(ctx context.Context, left string) error) {
	entries, err := os.ReadDir(place)
	if err != nil {
		logger.Main.Warn("look for temporary files of a server that was killed", "error", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		left := filepath.Join(place, entry.Name())
		if isRecent(entry) && !hasLock(left) {
			continue
		}
		lock, err := folderlock.Replace(left)
		if errors.Is(err, folderlock.ErrInUse) {
			continue
		}
		lock.Close()
		if err == nil {
			err = errors.Join(before(ctx, left), os.RemoveAll(left))
		}
		if err != nil {
			logger.Main.Warn("something of a server that was killed stays", "folder", left, "error", err)
		}
	}
}

func isRecent(folder os.DirEntry) bool {
	info, err := folder.Info()
	return err == nil && time.Since(info.ModTime()) < longEnough
}

// hasLock reports whether a folder is of a server that locks it, also when the server has ended.
func hasLock(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, folderlock.Name))
	return err == nil
}
