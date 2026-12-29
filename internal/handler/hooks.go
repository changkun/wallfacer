// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
)

// foundHooks has the hooks that the files of a workspace call for.
//
//ts:export FoundHooks
type foundHooks struct {
	Hooks []hooks.Found `json:"hooks"`
}

// FindHooks answers with the hooks that the files of the workspace call for.
func (b *Board) FindHooks(w http.ResponseWriter, _ *http.Request) {
	reply.JSON(w, http.StatusOK, foundHooks{Hooks: hooks.Find(b.Folders())})
}
