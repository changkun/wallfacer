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
	about := r.URL.Query().Get("spec")
	if about == "" {
		reply.JSON(w, http.StatusOK, b.commandRegistry.Starts(b.whatIsThere(r.Context())))
		return
	}
	file, found := spec.Find(b.Folders(), about)
	if !found {
		fail(w, r, failSpecNotFound, nil)
		return
	}
	s, err := file.Read()
	if err != nil { // the chat can be about how it is repaired
		reply.JSON(w, http.StatusOK, b.commandRegistry.StartsAbout(""))
		return
	}
	reply.JSON(w, http.StatusOK, b.commandRegistry.StartsAbout(s.Status))
}

func (b *Board) whatIsThere(ctx context.Context) agentsession.Folders {
	ctx, cancel := context.WithTimeout(ctx, startsWithin)
	defer cancel()
	var there agentsession.Folders
	for _, folder := range b.Folders() {
		there.Code = there.Code || slices.ContainsFunc(filesIn(folder, constants.MaxFileListSize), isCode)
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
