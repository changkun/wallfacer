// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitblame"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// blameTimeout bounds the search of git through the history of a file, which takes long in a
// large repository. Nobody waits for the answer.
const blameTimeout = 20 * time.Second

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

// ExplorerBlame tells which commits changed the lines of a file last. The addresses of the
// authors stay here.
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
	if path.Repository != "" && !core.IsGitPath(path.Real) && bytes.IndexByte(data, 0) < 0 {
		history.add(r.Context(), path.Real)
	}
	reply.JSON(w, http.StatusOK, history)
}

// add asks git about the file. Its folder can be in another repository than the folder of the
// workspace, such as in a submodule.
func (h *lineHistory) add(ctx context.Context, file string) {
	ctx, cancel := context.WithTimeout(ctx, blameTimeout)
	defer cancel()
	dir := filepath.Dir(file)
	blame, err := gitblame.Of(ctx, dir, filepath.Base(file))
	if err != nil {
		// git ends with an error for each file that it does not track.
		var ended *exec.ExitError
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || ctx.Err() == nil && !errors.As(err, &ended) {
			logger.Handler.WarnContext(ctx, "who changed the lines of a file is not known", "file", file, "error", err)
		}
		return
	}
	you := workcopy.PersonOf(ctx, dir).Email
	for _, c := range blame.Commits {
		h.Commits = append(h.Commits, lineCommit{
			Hash: c.Hash, Author: c.Author, IsYou: you != "" && strings.EqualFold(c.Email, you), At: c.At, Subject: c.Subject,
		})
	}
	for _, l := range blame.Lines {
		h.Lines = append(h.Lines, lineRange(l))
	}
}
