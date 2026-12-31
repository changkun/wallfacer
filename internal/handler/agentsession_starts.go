// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
)

// startsWithin is how long an empty chat waits for what git says about a large folder.
const startsWithin = 2 * time.Second

// GetChatStarts lists the ways to begin a chat that fit the folders or, with ?spec=, the spec.
func (b *Board) GetChatStarts(w http.ResponseWriter, r *http.Request) {
	about, ok := b.specOfRequest(w, r)
	switch {
	case !ok:
	case about == nil:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().Starts(b.whatIsThere(r.Context())))
	default:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().StartsAbout(about))
	}
}

// GetAgentCommands lists the slash commands or, with ?spec=, those that fit the spec.
func (b *Board) GetAgentCommands(w http.ResponseWriter, r *http.Request) {
	about, ok := b.specOfRequest(w, r)
	switch {
	case !ok:
	case about == nil:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().Commands())
	default:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().CommandsAbout(about))
	}
}

// specOfRequest returns the spec that ?spec= names, or nil without one. When there is no such
// spec the request is answered, with false.
func (b *Board) specOfRequest(w http.ResponseWriter, r *http.Request) (*spec.Spec, bool) {
	about := r.URL.Query().Get("spec")
	if about == "" {
		return nil, true
	}
	file, found := spec.Find(b.specPlaces(), about)
	if !found {
		fail(w, r, failSpecNotFound, nil)
		return nil, false
	}
	s, err := file.Read()
	if err != nil { // the chat can be about how it is repaired
		return &spec.Spec{}, true
	}
	return s, true
}

// whatIsThere looks at the folders of the workspace, for what a first chat can begin with.
func (b *Board) whatIsThere(ctx context.Context) agentsession.Folders {
	ctx, cancel := context.WithTimeout(ctx, startsWithin)
	defer cancel()
	var there agentsession.Folders
	for _, folder := range b.Folders() {
		there.Code = there.Code || hasCode(folder)
		changed, err := gitcommit.Changed(ctx, folder)
		if err != nil {
			slog.Info("chat: what is not committed is not known", "folder", folder, "err", err)
		}
		there.Changed += changed
	}
	if chats := b.agentSession.Sessions(); chats != nil {
		there.Chatted = chats.Used()
	}
	return there
}

// hasCode reports whether a folder has a file of a program.
func hasCode(folder string) bool {
	return slices.ContainsFunc(filesIn(folder, constants.MaxFileListSize), isCode)
}

// isCode tells a file of a program from what a new repository has: a readme, a licence, and
// settings of git.
func isCode(file string) bool {
	name := path.Base(file)
	switch strings.ToLower(path.Ext(name)) {
	case "", ".md", ".txt", ".rst", ".adoc", ".pdf", ".png", ".jpg", ".jpeg", ".svg", ".gif":
		return false
	}
	return !strings.HasPrefix(name, ".")
}
