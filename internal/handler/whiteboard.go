// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"io/fs"
	"net/http"
	"os"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/whiteboard"
)

// The server stores what was drawn as it arrives. Several windows may draw in one drawing; a
// save that starts from an older version is refused (see saveIn), and the window brings both
// together, or saves its own version beside the other. An agent has a whiteboard.Copy.

var (
	failDrawingNotFound = failure.New(failure.NotFound, "drawing_not_found",
		"This drawing does not exist or was deleted.")
	failDrawingName = failure.New(failure.Unprocessable, "drawing_name",
		"Enter a name with up to 100 characters.")
	failDrawingChanged = failure.New(failure.Conflict, "drawing_changed",
		"This drawing was changed in another window. Reload it before saving.")
	failDrawingEmpty = failure.New(failure.Invalid, "drawing_empty",
		"The drawing was empty and was not saved. Reload the page and try again.")
	failDrawingsUnreadable = failure.New(failure.Fault, "drawings_unreadable",
		"The drawings could not be loaded. See the server log.")
	failDrawingNotSaved = failure.New(failure.Fault, "drawing_not_saved",
		"The drawing could not be saved. Check the free disk space and try again.")
	failDrawingNotDeleted = failure.New(failure.Fault, "drawing_not_deleted",
		"The drawing could not be deleted. See the server log.")
)

// failDrawing answers a request about a drawing that failed with err. otherwise is what a
// fault of the server is called.
func failDrawing(w http.ResponseWriter, r *http.Request, err error, otherwise failure.Failure) {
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
	list, err := b.Drawings().List()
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
	d, err := b.Drawings().Create(req.Name)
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
	d, err := b.Drawings().Rename(r.PathValue("id"), req.Name)
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	reply.JSON(w, http.StatusOK, d)
}

// DeleteDrawing removes a drawing for good.
func (b *Board) DeleteDrawing(w http.ResponseWriter, r *http.Request) {
	if err := b.Drawings().Delete(r.PathValue("id")); err != nil {
		failDrawing(w, r, err, failDrawingNotDeleted)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetDrawing returns a drawing as it was saved, or an empty body before the first save. The
// ETag names its version.
func (b *Board) GetDrawing(w http.ResponseWriter, r *http.Request) {
	path, err := b.Drawings().File(r.PathValue("id"))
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
	err := b.Drawings().Save(r.PathValue("id"), func(file string) error {
		return saveIn(r.Header.Get("If-Match"),
			func() ([]byte, error) { return wholefile.Read(file) },
			func() error { return replaceDrawing(file, data) })
	})
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	w.Header().Set("ETag", fileVersion(data))
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// replaceDrawing keeps the permissions of the file.
func replaceDrawing(file string, data []byte) error {
	perm := fs.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		perm = info.Mode().Perm()
	}
	return wholefile.Write(file, data, perm)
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
	d, err := b.Drawings().SaveBeside(r.PathValue("id"), data, func(old []byte) bool { return from != "" && from == fileVersion(old) })
	if err != nil {
		failDrawing(w, r, err, failDrawingNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, d)
}

func readDrawing(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, ok := failure.ReadBody(w, r)
	// A drawing without a shape is a JSON object all the same.
	if ok && len(data) == 0 {
		fail(w, r, failDrawingEmpty, nil)
		return nil, false
	}
	return data, ok
}
