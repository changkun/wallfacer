// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build windows

package handler

import (
	"net/http"

	"latere.ai/x/pkg/httpjson"
)

// HandleTerminalWS is not supported on Windows.
func (h *Handler) HandleTerminalWS(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusNotImplemented, map[string]string{"error": "terminal not supported on windows"})
}
