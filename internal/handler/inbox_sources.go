// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/reply"
)

// GetInboxSources answers with the sources of the workspace.
func (b *Board) GetInboxSources(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.InboxSources(r.Context()))
}

// UpdateInboxSource changes what is done with what a source has, and answers with all sources.
// What is new there is looked for at once.
func (b *Board) UpdateInboxSource(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Takes *automation.Takes `json:"takes,omitzero"`
		Label *string           `json:"label,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	id := automation.SourceID(r.PathValue("source"))
	if refused := b.ChangeInboxSource(r.Context(), id, req.Takes, req.Label); refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, b.InboxSources(r.Context()))
}
