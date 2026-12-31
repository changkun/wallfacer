// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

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
		files = append(files, core.FilesIn(ws, constants.MaxFileListSize-len(files))...)
	}

	reply.JSON(w, http.StatusOK, filesFound{files})
}
