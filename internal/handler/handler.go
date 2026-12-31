// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/core"
)

// Handler answers the requests that are not about one workspace, and brings the others to
// their board, see [Handler.InWorkspace].
type Handler struct {
	*core.App

	startTime time.Time
	version   string // of this server, for /api/config
	// folderWindow reports whether the person who sends a request can choose a folder in a
	// window of the operating system.
	folderWindow func(*http.Request) bool
	// pageTickets are the addresses under which pages can be read.
	pageTickets *pageTickets
}

// NewHandler returns the API of an app.
func NewHandler(app *core.App) *Handler {
	return &Handler{
		App:          app,
		startTime:    time.Now(),
		folderWindow: func(*http.Request) bool { return false },
		pageTickets:  &pageTickets{},
	}
}

// A Board answers the requests about one open workspace.
type Board struct {
	*core.Board

	api *Handler // through which the request came
}
