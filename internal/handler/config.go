// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/reply"
)

// SetVersion names the version of the server in the configuration it answers.
func (h *Handler) SetVersion(version string) { h.version = version }

// GetConfig returns the settings of the server.
func (h *Handler) GetConfig(w http.ResponseWriter, _ *http.Request) {
	settings := h.ServerSettings() //nolint:contextcheck // the question which models there are outlives the request
	settings.Version = h.version
	reply.JSON(w, http.StatusOK, settings)
}
