// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"latere.ai/x/pkg/httpjson"
)

// The whiteboard is a per-workspace infinite drawing canvas. Its scene is
// persisted as a single opaque JSON file in the active workspace's scoped data
// directory: ~/.wallfacer/data/<workspace-key>/whiteboard.json. This is
// workspace-level (not task-level) data, so it lives directly under
// ScopedDataDir rather than under a task UUID. The server stores the bytes
// verbatim and never parses or validates the scene. Several tabs may draw in
// it; a save that starts from an older version is refused (see saveFile).

var (
	failWhiteboardChanged = newFailure(http.StatusConflict, "whiteboard_changed",
		"The whiteboard was changed in another window since you opened it. Load it again before you save.")
	failWhiteboardEmpty = newFailure(http.StatusBadRequest, "whiteboard_empty",
		"The drawing arrived without content and was not saved. Reload the page and try again.")
	failWhiteboardUnreadable = newFailure(http.StatusInternalServerError, "whiteboard_unreadable",
		"The whiteboard could not be read. The server log has the reason.")
	failWhiteboardNotSaved = newFailure(http.StatusInternalServerError, "whiteboard_not_saved",
		"The whiteboard could not be saved. Check the free space on the disk, then try again.")
)

// requireWhiteboard returns the file with the drawing of the open workspace. It
// answers the request when it returns false.
func (h *Handler) requireWhiteboard(w http.ResponseWriter, r *http.Request) (path string, ok bool) {
	if !h.requireVisibleWorkspace(w, r) {
		return "", false
	}
	h.snapshotMu.RLock()
	dir := h.scopedDataDir
	h.snapshotMu.RUnlock()
	// There is a data folder also without a workspace.
	if len(h.currentWorkspaces()) == 0 || dir == "" {
		fail(w, r, failNoWorkspace, nil)
		return "", false
	}
	return filepath.Join(dir, "whiteboard.json"), true
}

// GetWhiteboard returns the drawing of the open workspace as it was saved, or an
// empty body before the first save. The ETag names its version.
func (h *Handler) GetWhiteboard(w http.ResponseWriter, r *http.Request) {
	path, ok := h.requireWhiteboard(w, r)
	if !ok {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fail(w, r, failWhiteboardUnreadable, err)
		return
	}
	w.Header().Set("ETag", fileVersion(data))
	if err == nil {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) // it fails when the browser has left
}

// PutWhiteboard saves the drawing in the body. If-Match names the version that
// it started from; the answer is 409 when another one was saved since.
func (h *Handler) PutWhiteboard(w http.ResponseWriter, r *http.Request) {
	path, ok := h.requireWhiteboard(w, r)
	if !ok {
		return
	}
	data, ok := readBody(w, r)
	if !ok {
		return
	}
	// A drawing without a shape is a JSON object all the same.
	if len(data) == 0 {
		fail(w, r, failWhiteboardEmpty, nil)
		return
	}
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = saveFile(path, data, r.Header.Get("If-Match"))
	}
	switch {
	case errors.Is(err, errFileChanged):
		fail(w, r, failWhiteboardChanged, nil)
	case err != nil:
		fail(w, r, failWhiteboardNotSaved, err)
	default:
		w.Header().Set("ETag", fileVersion(data))
		httpjson.Write(w, http.StatusOK, savedResponse{Status: "ok"})
	}
}
