// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	failures "latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/whiteboard"
)

// The server stores what was drawn as it arrives. Several windows may draw in one drawing; a
// save that starts from an older version is refused (see saveFile), and the window brings both
// together, or saves its own version beside the other. An agent has a whiteboard.Copy.

var (
	failDrawingNotFound = newFailure(http.StatusNotFound, "drawing_not_found",
		"This drawing does not exist or was deleted.")
	failDrawingName = newFailure(http.StatusUnprocessableEntity, "drawing_name",
		"Enter a name with up to 100 characters.")
	failDrawingChanged = newFailure(http.StatusConflict, "drawing_changed",
		"This drawing was changed in another window. Reload it before saving.")
	failDrawingEmpty = newFailure(http.StatusBadRequest, "drawing_empty",
		"The drawing was empty and was not saved. Reload the page and try again.")
	failDrawingsUnreadable = newFailure(http.StatusInternalServerError, "drawings_unreadable",
		"The drawings could not be loaded. See the server log.")
	failDrawingNotSaved = newFailure(http.StatusInternalServerError, "drawing_not_saved",
		"The drawing could not be saved. Check the free disk space and try again.")
	failDrawingNotDeleted = newFailure(http.StatusInternalServerError, "drawing_not_deleted",
		"The drawing could not be deleted. See the server log.")
)

// drawings returns the drawings of the workspace.
func (b *Board) drawings() whiteboard.Folder {
	return whiteboard.Of(filepath.Join(b.workspace.DataDir, b.key))
}

// failDrawing answers a request about a drawing that failed with err. otherwise is what a
// fault of the server is called.
func failDrawing(w http.ResponseWriter, r *http.Request, err error, otherwise failure) {
	switch {
	case errors.Is(err, whiteboard.ErrNotFound):
		fail(w, r, failDrawingNotFound, nil)
	case errors.Is(err, whiteboard.ErrName):
		fail(w, r, failDrawingName, nil)
	case errors.Is(err, errFileChanged):
		fail(w, r, failDrawingChanged, nil)
	default:
		fail(w, r, otherwise, err)
	}
}

// drawingList has the drawings of a workspace, the one that was changed last first.
//
//ts:export DrawingList
type drawingList struct {
	Drawings []whiteboard.Drawing `json:"drawings"`
}

// ListDrawings answers with the drawings of the workspace. There is always one.
func (b *Board) ListDrawings(w http.ResponseWriter, r *http.Request) {
	list, err := b.drawings().List()
	if err != nil {
		fail(w, r, failDrawingsUnreadable, err)
		return
	}
	reply.JSON(w, http.StatusOK, drawingList{Drawings: list})
}

// drawingName is the body of a request that names a drawing.
type drawingName struct {
	Name string `json:"name"`
}

// CreateDrawing makes an empty drawing. Without a name it gets a number.
func (b *Board) CreateDrawing(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[drawingName](w, r)
	if !ok {
		return
	}
	d, err := b.drawings().Create(req.Name)
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, d)
}

// RenameDrawing gives a drawing another name.
func (b *Board) RenameDrawing(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[drawingName](w, r)
	if !ok {
		return
	}
	d, err := b.drawings().Rename(r.PathValue("id"), req.Name)
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	reply.JSON(w, http.StatusOK, d)
}

// DeleteDrawing removes a drawing for good.
func (b *Board) DeleteDrawing(w http.ResponseWriter, r *http.Request) {
	if err := b.drawings().Delete(r.PathValue("id")); err != nil {
		failDrawing(w, r, err, failDrawingNotDeleted)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetDrawing returns a drawing as it was saved, or an empty body before the first save. The
// ETag names its version.
func (b *Board) GetDrawing(w http.ResponseWriter, r *http.Request) {
	path, err := b.drawings().File(r.PathValue("id"))
	if err != nil {
		failDrawing(w, r, err, failDrawingsUnreadable)
		return
	}
	data, err := wholefile.Read(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fail(w, r, failDrawingsUnreadable, err)
		return
	}
	w.Header().Set("ETag", fileVersion(data))
	if err == nil {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) // it fails when the browser has left
}

// SaveDrawing saves the drawing in the body. If-Match names the version that it started
// from; the answer is 409 when another one was saved since.
func (b *Board) SaveDrawing(w http.ResponseWriter, r *http.Request) {
	data, ok := readDrawing(w, r)
	if !ok {
		return
	}
	err := b.drawings().Save(r.PathValue("id"), func(file string) error { return saveFile(file, data, r.Header.Get("If-Match")) })
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	w.Header().Set("ETag", fileVersion(data))
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// SaveDrawingBeside saves the drawing in the body as another version of the one in the address,
// with a name of its own. A window does so when it cannot bring both together. If-Match names the
// version that the one in the body goes on from.
func (b *Board) SaveDrawingBeside(w http.ResponseWriter, r *http.Request) {
	data, ok := readDrawing(w, r)
	if !ok {
		return
	}
	from := r.Header.Get("If-Match")
	d, err := b.drawings().SaveBeside(r.PathValue("id"), data, func(old []byte) bool { return from != "" && from == fileVersion(old) })
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, d)
}

func readDrawing(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, ok := failures.ReadBody(w, r)
	// A drawing without a shape is a JSON object all the same.
	if ok && len(data) == 0 {
		fail(w, r, failDrawingEmpty, nil)
		return nil, false
	}
	return data, ok
}
