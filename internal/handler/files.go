// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/constants"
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
// Results are served from a per-workspace cache; see fileIndex for invalidation policy.
func (b *Board) GetFiles(w http.ResponseWriter, _ *http.Request) {
	workspaces := b.Folders()
	files := make([]string, 0, 256)

	for _, ws := range workspaces {
		if len(files) >= constants.MaxFileListSize {
			break
		}
		wsFiles := b.fileIndex.Files(ws)
		remaining := constants.MaxFileListSize - len(files)
		if len(wsFiles) > remaining {
			wsFiles = wsFiles[:remaining] // utf8-safe: element slice, not a string
		}
		files = append(files, wsFiles...)
	}

	reply.JSON(w, http.StatusOK, filesFound{files})
}
