// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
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
		"The folder window of your system cannot be opened here. Enter the path of the folder.")
)

// pickedFolder is the folder the user chose, or Cancelled without one.
//
//ts:export PickedFolder
type pickedFolder struct {
	Path      string `json:"path,omitzero"`
	Cancelled bool   `json:"cancelled,omitzero"`
}

// folderWindow returns the command that opens the folder chooser for the person
// who sends r, or nil when there is none. The window opens on the machine that
// Wallfacer runs on, so it is of no use in the cloud, to a browser on another
// machine, or without a screen.
func (h *Handler) folderWindow(r *http.Request) []string {
	if h.cloudMode || !IsLoopbackPeer(r.RemoteAddr) {
		return nil
	}
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}
	name, args, ok := folderPickerArgs(runtime.GOOS, "Choose a folder")
	if !ok {
		return nil
	}
	if _, err := exec.LookPath(name); err != nil {
		return nil
	}
	return append([]string{name}, args...)
}

// closedByUser reports whether the chooser ended with err because the user
// closed it. Both choosers exit with 1 then, and osascript does so for every
// error, so that only its message tells.
func closedByUser(goos string, err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return false
	}
	if goos == "darwin" {
		return strings.Contains(string(exit.Stderr), "(-128)")
	}
	return exit.ExitCode() == 1
}

// PickFolder opens the folder chooser of the operating system on the machine
// that Wallfacer runs on. Where it cannot be opened the answer is 501.
func (h *Handler) PickFolder(w http.ResponseWriter, r *http.Request) {
	command := h.folderWindow(r)
	if command == nil {
		fail(w, r, failNoFolderPicker, nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, command[0], command[1:]...).Output()
	if err != nil && ctx.Err() == nil && !closedByUser(runtime.GOOS, err) {
		fail(w, r, failNoFolderPicker, err)
		return
	}
	path := strings.TrimSpace(string(out))
	if err != nil || path == "" {
		httpjson.Write(w, http.StatusOK, pickedFolder{Cancelled: true})
		return
	}
	httpjson.Write(w, http.StatusOK, pickedFolder{Path: path})
}
