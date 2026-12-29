// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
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

// filesFound are the files that a prompt can name.
type filesFound struct {
	Files []string `json:"files"`
}

// GetFiles returns a flat list of files across all workspace directories.
// Hidden directories and common generated/dependency directories are skipped.
// Each path begins with the name of its workspace folder, which tells the
// folders apart in a prompt.
// The folders are read each time: a person looks for the file that an agent has made a moment
// ago, and the console asks once when they begin to look.
func (b *Board) GetFiles(w http.ResponseWriter, _ *http.Request) {
	workspaces := b.Folders()
	files := make([]string, 0, 256)

	for _, ws := range workspaces {
		files = append(files, filesIn(ws, constants.MaxFileListSize-len(files))...)
	}

	reply.JSON(w, http.StatusOK, filesFound{files})
}

// filesIn returns the files of a folder, limit at most, with the name of the folder in front.
func filesIn(folder string, limit int) []string {
	var files []string
	base := filepath.Base(folder)
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			logger.Handler.Warn("a folder is missing in the list of files", "path", path, "error", err)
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
		logger.Handler.Warn("the list of files is not complete", "folder", folder, "error", err)
	}
	return files
}
