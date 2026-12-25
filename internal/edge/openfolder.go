// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"net/http"
	"runtime"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/handler"
)

var failOpenFolder = failure.New(http.StatusInternalServerError, "git_open_folder_failed",
	"The folder could not be opened on the machine Wallfacer runs on.")

// OpenFolder opens a workspace directory in the OS file manager (Finder on macOS, xdg-open on Linux).
func OpenFolder(b *handler.Board, w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Workspace string `json:"workspace"`
		Path      string `json:"path"` // the older name of workspace
	}](w, r)
	if !ok {
		return
	}
	folder := cmp.Or(req.Workspace, req.Path)
	if !b.RequireFolder(w, r, folder) {
		return
	}

	var cmd *cmdexec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = cmdexec.New("open", folder).WithContext(r.Context())
	case "windows":
		cmd = cmdexec.New("explorer", folder).WithContext(r.Context())
	default:
		cmd = cmdexec.New("xdg-open", folder).WithContext(r.Context())
	}

	if err := cmd.Run(); err != nil {
		failOpenFolder.Answer(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]string{"status": "ok"})
}
