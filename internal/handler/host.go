// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/newer"
)

// Host is the part of Wallfacer that runs the core. The core asks it for what
// the console shows and only that part knows.
type Host interface {
	// SignIn says how a person signs in to this server.
	SignIn() SignIn
	// FolderWindow reports whether the person who sends r can choose a folder in
	// a window of the operating system.
	FolderWindow(r *http.Request) bool
	// StartedIn is the repository in which the person started Wallfacer, or empty.
	StartedIn() string
	// Awake reports whether the computer is kept from going to sleep by itself.
	Awake() bool
	// KeepAwake begins to do so, or stops to.
	KeepAwake(on bool) error
	// ShowsNotices reports whether the computer shows a notice while no page can.
	ShowsNotices() bool
	// Newer is the release that is newer than this program, or nil when none is known.
	Newer() *newer.Release
	// LookForUpdates begins to look for one, or stops to.
	LookForUpdates(on bool)
}

// SignIn is how a person signs in to a server. The zero value is a server
// without a sign-in.
type SignIn struct {
	Offered bool
	URL     string // of the sign-in service
	// ByRedirect reports whether the browser can go to the service and come back.
	// If not, the person signs in with a code.
	ByRedirect bool
}

// SetHost names the part that runs the core. Without the call there is nothing
// but the core. Call it before the server answers requests.
func (h *Handler) SetHost(host Host) { h.host = host }

// noHost is a core that runs alone.
type noHost struct{}

func (noHost) SignIn() SignIn                  { return SignIn{} }
func (noHost) FolderWindow(*http.Request) bool { return false }
func (noHost) StartedIn() string               { return "" }
func (noHost) Awake() bool                     { return false }
func (noHost) KeepAwake(on bool) error {
	if on {
		return errors.New("the computer is not known here")
	}
	return nil
}
func (noHost) ShowsNotices() bool    { return false }
func (noHost) Newer() *newer.Release { return nil }
func (noHost) LookForUpdates(bool)   {}
