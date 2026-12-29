// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package folderlist reads what is in a folder that is made when its first file is.
package folderlist

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Read returns the entries of a folder, sorted by name, and none when there is no folder, as
// [IsThere] has it.
func Read(dir string) ([]fs.DirEntry, error) {
	if there, err := IsThere(dir); err != nil || !there {
		return nil, err
	}
	return os.ReadDir(dir)
}

// IsThere reports whether there is a folder. A file in its place, or in the place of one that it is
// in, is an error on every system. Windows calls such a folder missing, which would tell a person
// that nothing is there.
func IsThere(dir string) (bool, error) {
	info, err := os.Stat(dir)
	if err == nil && info.IsDir() {
		return true, nil
	}
	if file := fileAt(dir); file != "" {
		return false, fmt.Errorf("%s is not a folder", file)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// fileAt returns the first that is there of dir and what it is in, when that is no folder.
func fileAt(dir string) string {
	for {
		info, err := os.Stat(dir)
		above := filepath.Dir(dir)
		switch {
		case err == nil && !info.IsDir():
			return dir
		case err == nil, above == dir:
			return ""
		}
		dir = above
	}
}
