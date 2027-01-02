// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
)

// skipDirs lists directory names that should never be traversed during file listing.
var skipDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	".next":        true,
	"__pycache__":  true,
	"dist":         true,
	"build":        true,
	".cache":       true,
	".tox":         true,
	".venv":        true,
	"venv":         true,
	"target":       true, // Rust/Maven build output
}

// FilesIn returns the files of a folder, limit at most, with the name of the folder in front.
func (a *App) FilesIn(folder string, limit int) []string {
	var files []string
	base := filepath.Base(folder)
	err := place.Walk(a.place.Files(folder), ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			logger.Core.Warn("a folder is missing in the list of files", "folder", folder, "path", name, "error", err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case len(files) >= limit:
			return fs.SkipAll
		case d.IsDir():
			if name != "." && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) {
				return fs.SkipDir
			}
			return nil
		}
		files = append(files, path.Join(base, name))
		return nil
	})
	if err != nil {
		logger.Core.Warn("the list of files is not complete", "folder", folder, "error", err)
	}
	return files
}

// CheckFolder returns why the programs of a task cannot run in its copy of a folder, or nil.
func (a *App) CheckFolder(path string) error {
	if path == "" {
		return errors.New("the task has no copy of it")
	}
	info, err := a.place.Files(path).Stat(".")
	if err == nil && !info.IsDir() {
		return fmt.Errorf("%s is a file", path)
	}
	return err
}
