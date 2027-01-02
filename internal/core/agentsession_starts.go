// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
)

// startsWithin is how long an empty chat waits for what git says about a large folder.
const startsWithin = 2 * time.Second

// WhatIsThere looks at the folders of the workspace, for what a first chat can begin with.
func (b *Board) WhatIsThere(ctx context.Context) agentsession.Folders {
	ctx, cancel := context.WithTimeout(ctx, startsWithin)
	defer cancel()
	var there agentsession.Folders
	for _, folder := range b.Folders() {
		there.Code = there.Code || b.hasCode(folder)
		changed, err := b.place.Repository(folder).Uncommitted(ctx)
		if err != nil && !errors.Is(ctx.Err(), context.Canceled) { // the page that asked is still there
			slog.Info("chat: what is not committed is not known", "folder", folder, "err", err)
		}
		there.Changed += changed
	}
	if chats := b.Chats.Sessions(); chats != nil {
		there.Chatted = chats.Used()
	}
	return there
}

// hasCode reports whether a folder has a file of a program.
func (a *App) hasCode(folder string) bool {
	return slices.ContainsFunc(a.FilesIn(folder, constants.MaxFileListSize), isCode)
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
