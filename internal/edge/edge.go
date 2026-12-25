// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/handler"
)

// Edge is the core together with what only the computer of a person has: the
// account with which they are signed in, the windows and the terminal of that
// computer, and the connection to a server over which people share comments.
type Edge struct {
	core    *handler.Handler
	account accountRoutes
	sharing *coordinationGate
}

// New puts the edge around the core. It has no sign-in and no server to share
// comments over; Start adds both.
func New(core *handler.Handler) *Edge {
	e := &Edge{core: core, sharing: &coordinationGate{}}
	core.SetHost(e)
	return e
}

// SignIn, FolderWindow and HasCommentServer make Edge a handler.Host.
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
