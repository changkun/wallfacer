// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"
)

// folderPickerArgs returns the command that pops the host OS native folder
// chooser and prints the chosen absolute path to stdout, plus whether the
// current platform has one. macOS drives Finder via osascript; Linux uses
// zenity. Pure (no I/O) so the per-platform shape is unit-testable.
func folderPickerArgs(goos, prompt string) (name string, args []string, ok bool) {
	switch goos {
	case "darwin":
		// `choose folder` returns an alias; POSIX path yields the absolute path.
		script := fmt.Sprintf("POSIX path of (choose folder with prompt %q)", prompt)
		return "osascript", []string{"-e", script}, true
	case "linux":
		return "zenity", []string{"--file-selection", "--directory", "--title", prompt}, true
	default:
		return "", nil, false
	}
}

var (
	failNoFolderPicker = newFailure(http.StatusNotImplemented, "folder_picker_unavailable",
		"The folder window of your system cannot be opened here. Choose the folder in the list or enter its path.")
)

// pickedFolder is the folder the user chose, or Cancelled without one.
//
//ts:export PickedFolder
type pickedFolder struct {
	Path      string `json:"path,omitzero"`
	Cancelled bool   `json:"cancelled,omitzero"`
}

// PickFolder opens the folder chooser of the operating system on the machine
// that Wallfacer runs on. In the cloud and on a system without a chooser the
// answer is 501.
func (h *Handler) PickFolder(w http.ResponseWriter, r *http.Request) {
	// The window would open on the server, where nobody sees it.
	if h.cloudMode {
		fail(w, r, failNoFolderPicker, nil)
		return
	}
	name, args, ok := folderPickerArgs(runtime.GOOS, "Select a folder for this workspace")
	if !ok {
		fail(w, r, failNoFolderPicker, nil)
		return
	}
	if _, err := exec.LookPath(name); err != nil {
		fail(w, r, failNoFolderPicker, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	path := strings.TrimSpace(string(out))
	if err != nil || path == "" {
		// Both choosers exit with an error when the user closes them.
		httpjson.Write(w, http.StatusOK, pickedFolder{Cancelled: true})
		return
	}
	httpjson.Write(w, http.StatusOK, pickedFolder{Path: path})
}
