// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build windows

package edge

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/handler"
)

var failTerminalUnsupported = failure.New(http.StatusNotImplemented, "terminal_unsupported",
	"The terminal does not run on Windows. Use a terminal of your own in the folder.")

// HandleTerminalWS refuses, because there is no terminal on Windows.
func HandleTerminalWS(b *handler.Board, w http.ResponseWriter, r *http.Request) {
	failTerminalUnsupported.Answer(w, r, nil)
}
