// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// RepairBranch has an agent repair a branch whose checks fail. When only one task
// can be the reason, its agent goes on. Otherwise, or when nobody works on that
// one any more, there is a new task for it.
func (b *Board) RepairBranch(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
	}](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	told, made, refused := b.MendBranch(r.Context(), place, req.Folder)
	switch {
	case refused != nil:
		refuse(w, r, refused)
	case made:
		reply.JSON(w, http.StatusCreated, told)
	default:
		reply.JSON(w, http.StatusOK, told)
	}
}

// TellOfPull tells the agent of a task what its pull request needs: checks that
// failed, a conflict, and what reviews ask for.
func (b *Board) TellOfPull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[core.PullName](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	told, refused := b.TellAgent(r.Context(), place, req)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, told)
}
