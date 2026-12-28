// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
)

// rebuildIndexResponse is the JSON shape returned by POST /api/admin/rebuild-index.
type rebuildIndexResponse struct {
	Repaired int `json:"repaired"`
}

var failSearchIndex = newFailure(http.StatusInternalServerError, "search_index_not_rebuilt",
	"The search index could not be rebuilt. The server log has the reason.")

// RebuildIndex rebuilds the in-memory search index from disk. It is safe to
// call at any time; it holds locks only for the minimum duration per task.
func (b *Board) RebuildIndex(w http.ResponseWriter, r *http.Request) {
	s := b.store
	repaired, err := s.RebuildSearchIndex(r.Context())
	if err != nil {
		fail(w, r, failSearchIndex, err)
		return
	}
	logger.Handler.Info("search index rebuild complete", "repaired", repaired)
	reply.JSON(w, http.StatusOK, rebuildIndexResponse{Repaired: repaired})
}
