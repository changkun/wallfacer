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
	"latere.ai/x/wallfacer/internal/newer"
	"latere.ai/x/wallfacer/internal/notice"
)

// Edge is the core together with what only the computer of a person has: the
// account with which they are signed in, the windows and the terminal of that
// computer, their calendars, and the connection to a server over which people share
// comments.
type Edge struct {
	core    *handler.Handler
	account accountRoutes
	agenda  agenda
	// organizations are those that this computer has joined.
	organizations *organizations

	// calendars are set by Start. Their routes are about nothing without it.
	calendars connectedCalendars
	// speech is what the person chose to write down what is said. It is set by Start too.
	speech speechRoutes
	// backups are those that the server makes. They are set by Start as well.
	backups backupRoutes
	// slack is where the person is told while they are away. It is set by Start too.
	slack slackRoutes
	// devices are the others of the person that may use the console. They are set by Start
	// too.
	devices deviceRoutes
	// awake is of the computer. Start names it when there is one to keep awake.
	awake *awake.Keeper
	// looker looks for a newer release. Start names it for a program that may ask for one.
	looker *newer.Looker
	// startedIn is the repository in which the person started the server, or empty.
	startedIn string
}

// New puts the edge around the core. It has no sign-in and no organization, and nothing
// follows what the person planned; Start adds these.
func New(core *handler.Handler, book *calendar.Book) *Edge {
	e := &Edge{core: core, organizations: new(organizations), awake: new(awake.Keeper), looker: new(newer.Looker), agenda: agenda{core: core, book: book, crier: notice.NewCrier(notice.System())}}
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

// Awake reports whether the computer is kept from going to sleep by itself.
func (e *Edge) Awake() bool { return e.awake.Awake() }

// KeepAwake begins to do so, or stops to.
func (e *Edge) KeepAwake(on bool) error { return e.awake.Keep(on) }

// ShowsNotices reports whether the computer shows a notice while no page can.
func (e *Edge) ShowsNotices() bool { return e.agenda.crier.HasSystem() }

// Newer is the release that is newer than this program, or nil when none is known.
func (e *Edge) Newer() *newer.Release { return e.looker.Newer() }

// LookForUpdates begins to look for one, or stops to.
func (e *Edge) LookForUpdates(on bool) { e.looker.Look(on) }
