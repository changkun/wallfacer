// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/webserver"
)

// consoleSettings returns what the page of `wallfacer run` is told. The server key
// is among it only for a caller that indexKeyAllowed admits.
func consoleSettings(data IndexViewData) func(*http.Request) webserver.Settings {
	return func(r *http.Request) webserver.Settings {
		settings := webserver.Settings{Version: data.Version}
		if indexKeyAllowed(r, data.ServerAPIKey) {
			settings.ServerAPIKey = data.ServerAPIKey
		}
		return settings
	}
}
