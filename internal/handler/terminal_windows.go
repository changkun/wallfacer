// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build windows

package handler

import "net/http"

var failTerminalUnsupported = newFailure(http.StatusNotImplemented, "terminal_unsupported",
	"The terminal does not run on Windows. Use a terminal of your own in the folder.")

// HandleTerminalWS refuses, because there is no terminal on Windows.
func (h *Handler) HandleTerminalWS(w http.ResponseWriter, r *http.Request) {
	fail(w, r, failTerminalUnsupported, nil)
}
