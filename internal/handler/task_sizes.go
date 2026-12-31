// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/reply"
)

// ListTaskSizes answers GET …/tasks/sizes for the tasks of the board that have begun.
func (b *Board) ListTaskSizes(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.SizesOfTasks(r.Context()))
}
