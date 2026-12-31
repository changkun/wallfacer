// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"io/fs"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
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
func FilesIn(folder string, limit int) []string {
	var files []string
	base := filepath.Base(folder)
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			logger.Core.Warn("a folder is missing in the list of files", "path", path, "error", err)
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case len(files) >= limit:
			return filepath.SkipAll
		case d.IsDir():
			if path != folder && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(filepath.Join(base, rel)))
		return nil
	})
	if err != nil {
		logger.Core.Warn("the list of files is not complete", "folder", folder, "error", err)
	}
	return files
}
