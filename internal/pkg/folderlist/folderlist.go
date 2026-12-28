// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package folderlist reads what is in a folder that is made when its first file is.
package folderlist

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Read returns the entries of a folder, sorted by name, and none when there is no folder. A
// file in its place is an error on every system. Windows calls such a folder missing, which
// would tell a person that nothing is there.
func Read(dir string) ([]fs.DirEntry, error) {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil && !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	return os.ReadDir(dir)
}
