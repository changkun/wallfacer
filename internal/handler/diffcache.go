// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// answerDiff sends the diff, or only that the browser has it already. A browser keeps that of a
// task that has ended for good. That of any other one it asks for each time: a sync changes
// how far the task is behind.
func answerDiff(w http.ResponseWriter, r *http.Request, e core.DiffCacheEntry) {
	w.Header().Set("ETag", `"`+e.ETag+`"`)
	if e.Immutable {
		w.Header().Set("Cache-Control", "immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if r.Header.Get("If-None-Match") == `"`+e.ETag+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	reply.JSON(w, http.StatusOK, e.Diff)
}
