// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"os"
	"path/filepath"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/awake"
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
	// awake is of the computer. Start names it when there is one to keep awake.
	awake *awake.Keeper
	// startedIn is the repository in which the person started the server, or empty.
	startedIn string
}

// New puts the edge around the core. It has no sign-in and no server to share
// comments over, and nothing follows what the person planned; Start adds these.
func New(core *handler.Handler, book *calendar.Book) *Edge {
	e := &Edge{core: core, sharing: &coordinationGate{}, awake: new(awake.Keeper), agenda: agenda{core: core, book: book, crier: notice.NewCrier(notice.System)}}
	core.SetHost(e)
	return e
}

// SignIn and the methods below it make Edge a handler.Host.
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

// StartedIn is the repository in which the person started the server, or empty.
func (e *Edge) StartedIn() string { return e.startedIn }

// repositoryAt is the repository that a folder lies in, or empty when there is none. A home
// folder that is one, as some people keep theirs, is not what somebody works on.
func repositoryAt(folder string) string {
	if folder == "" {
		return ""
	}
	out, err := cmdexec.Git(folder, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	root := filepath.FromSlash(out)
	if home, err := os.UserHomeDir(); err == nil && root == filepath.Clean(home) {
		return ""
	}
	return root
}

// SharesComments reports whether what people say about specs goes to the server of their team.
func (e *Edge) SharesComments() bool {
	t := e.sharing
	// With a connection somebody is signed in, and to ask that can cost a request.
	return t.HasServer() && t.OptedIn() && (t.Connected() || t.SignedIn())
}

// Member is the ID of the person at the server that this computer has joined, or empty.
func (e *Edge) Member() string {
	joined, _ := e.sharing.Joined()
	return joined.PersonID
}

// CannotRead reports whether the host of a repository did not let the person read it.
func (e *Edge) CannotRead(repo string) bool { return e.sharing.reads.refused(repo) }

// Awake reports whether the computer is kept from going to sleep by itself.
func (e *Edge) Awake() bool { return e.awake.Awake() }

// KeepAwake begins to do so, or stops to.
func (e *Edge) KeepAwake(on bool) error { return e.awake.Keep(on) }
