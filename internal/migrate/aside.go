// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/pkg/filecopy"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// An aside keeps the files of a folder that are replaced or not needed any more, as they
// were, in a folder inside it and at the path that they had.
type aside struct {
	root, dir string
	used      atomic.Bool
}

func newAside(root, stamp string) *aside {
	return &aside{root: root, dir: filepath.Join(root, backup.MigrationPrefix+stamp)}
}

// placeFor returns where a file is kept, and makes the folder for it. One from outside of the
// folder is kept by its name.
func (a *aside) placeFor(file string) (string, error) {
	rel, err := filepath.Rel(a.root, file)
	if err != nil || !filepath.IsLocal(rel) {
		rel = filepath.Base(file)
	}
	to := filepath.Join(a.dir, rel)
	// Settings and chats are in it, whatever their own folders allow.
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return "", err
	}
	a.used.Store(true)
	return to, os.MkdirAll(filepath.Dir(to), 0o755)
}

// replace gives a file another content and keeps the one that it had. What was kept first
// stays, when a file is replaced twice.
func (a *aside) replace(file string, content []byte) error {
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	to, err := a.placeFor(file)
	if err != nil {
		return err
	}
	// A link is enough, because the new content becomes a file of its own. It also is on the
	// disk already, whatever happens to the computer next.
	if err := os.Link(file, to); err != nil && !errors.Is(err, fs.ErrExist) {
		if err := filecopy.File(file, to, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return wholefile.Write(file, content, info.Mode().Perm())
}

// move takes a file or a folder away. One that is not there is no fault.
func (a *aside) move(path string) error {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	to, err := a.placeFor(path)
	if err != nil {
		return err
	}
	return wholefile.Rename(path, to)
}
