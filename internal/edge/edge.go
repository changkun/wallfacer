// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/notice"
)

// Edge is the core together with what only the computer of a person has: the
// account with which they are signed in, the windows and the terminal of that
// computer, their calendars, and the connection to a server over which people share
// comments.
type Edge struct {
	core    *handler.Handler
	account accountRoutes
	sharing *coordinationGate
	agenda  agenda

	// calendars are set by Start. Their routes are about nothing without it.
	calendars connectedCalendars
	// speech is what the person chose to write down what is said. It is set by Start too.
	speech speechRoutes
	// backups are those that the server makes. They are set by Start as well.
	backups backupRoutes
}

// New puts the edge around the core. It has no sign-in and no server to share
// comments over, and nothing follows what the person planned; Start adds these.
func New(core *handler.Handler, book *calendar.Book) *Edge {
	e := &Edge{core: core, sharing: &coordinationGate{}, agenda: agenda{core: core, book: book, crier: notice.NewCrier(notice.System)}}
	core.SetHost(e)
	return e
}

// SignIn, FolderWindow, HasCommentServer and CannotRead make Edge a handler.Host.
var _ handler.Host = (*Edge)(nil)

// SignIn says how the person signs in.
func (e *Edge) SignIn() handler.SignIn {
	provider := e.account.provider
	if provider == nil {
		return handler.SignIn{}
	}
	return handler.SignIn{Offered: true, URL: provider.AuthURL(), ByRedirect: e.account.strayRedirect == nil}
}

// FolderWindow reports whether PickFolder can open a window for the person who
// sends r.
func (e *Edge) FolderWindow(r *http.Request) bool { return folderWindow(r) != nil }

// HasCommentServer reports whether there is a comment server.
func (e *Edge) HasCommentServer() bool { return e.sharing.HasServer() }

// CannotRead reports whether the host of a repository did not let the person read it.
func (e *Edge) CannotRead(repo string) bool { return e.sharing.reads.refused(repo) }
