// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package folderlock keeps a folder from being replaced while programs use it.
//
// The system holds a lock for as long as its file is open, so that a process which
// dies leaves none behind.
package folderlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Name is the file in a folder that the locks are on. It says nothing by being there.
const Name = "server.lock"

// ErrInUse is that somebody else has the folder in a way that rules out the lock.
var ErrInUse = errors.New("the folder is in use")

// A Lock is held until it is closed.
type Lock struct{ file *os.File }

// Use takes the lock of those who use a folder. Any number of them can have it at
// once, but nobody while the folder is replaced.
func Use(dir string) (*Lock, error) { return take(dir, false) }

// Replace takes the lock of the one who replaces what is in a folder, while nobody
// uses it.
func Replace(dir string) (*Lock, error) { return take(dir, true) }

func take(dir string, alone bool) (*Lock, error) {
	file, err := os.OpenFile(filepath.Join(dir, Name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", dir, err)
	}
	if err := lock(file, alone); err != nil {
		_ = file.Close() // nothing was written
		return nil, fmt.Errorf("lock %s: %w", dir, err)
	}
	return &Lock{file}, nil
}

// Close lets go of the folder. A lock that is nil holds none.
func (l *Lock) Close() {
	if l == nil {
		return
	}
	// A process that is being started at this moment has the file open too, until it runs its
	// program, and would keep the lock for as long.
	_ = unlock(l.file) // the close does it too, then
	_ = l.file.Close() // nothing was written, and the system lets go of it in any case
}
