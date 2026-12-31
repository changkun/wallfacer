// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// ContinuePull has a new task go on with the pull request of somebody else, for what
// its checks and its reviews ask for.
func (b *Board) ContinuePull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[core.PullName](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	told, made, refused := b.GoOnWithPull(r.Context(), place, req)
	switch {
	case refused != nil:
		refuse(w, r, refused)
	case made:
		reply.JSON(w, http.StatusCreated, told)
	default:
		reply.JSON(w, http.StatusOK, told)
	}
}
