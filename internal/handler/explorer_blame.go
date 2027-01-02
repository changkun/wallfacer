// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/reply"
)

// lineHistory says who changed the lines of a file last. It has no lines for a file that git
// does not track.
//
//ts:export LineHistory
type lineHistory struct {
	Version string       `json:"version"` // the ETag of the text that the numbers are of
	Commits []lineCommit `json:"commits"`
	Lines   []lineRange  `json:"lines"` // from the first line to the last one
}

//ts:export LineCommit
type lineCommit struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	IsYou   bool      `json:"is_you"` // the author is the person who works in the folder
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
}

//ts:export LineRange
type lineRange struct {
	From   int `json:"from"`
	To     int `json:"to"`
	Commit int `json:"commit"` // the place in commits, or -1 for lines that are not committed
}

// ExplorerBlame tells which commits changed the lines of a file last.
func (b *Board) ExplorerBlame(w http.ResponseWriter, r *http.Request) {
	path, info, refused := b.findFile(r)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	if info.Size() > constants.ExplorerMaxFileSize {
		failWith(w, r, failFileTooLarge, nil, map[string]any{"size": info.Size(), "max": constants.ExplorerMaxFileSize})
		return
	}
	data, err := wholefile.Read(path.Real)
	if err != nil {
		refuse(w, r, core.UnreadableFile(err))
		return
	}
	history := lineHistory{Version: fileVersion(data), Commits: []lineCommit{}, Lines: []lineRange{}}
	// A page that Wallfacer keeps has no history, also when the folder of its data lies in a
	// repository of the person.
	if path.Repository != "" && !place.IsGitPath(path.Real) && bytes.IndexByte(data, 0) < 0 {
		known := b.HistoryOf(r.Context(), path.Real)
		for _, c := range known.Commits {
			history.Commits = append(history.Commits, lineCommit(c))
		}
		for _, l := range known.Lines {
			history.Lines = append(history.Lines, lineRange(l))
		}
	}
	reply.JSON(w, http.StatusOK, history)
}
