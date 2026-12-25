// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"fmt"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/webserver"
)

// consolePage returns what writes the page of `wallfacer run` for
// webserver.Mount: the built page with the runtime configuration in it. The
// server key is in the page only for a caller that indexKeyAllowed admits.
func consolePage(data IndexViewData) func(w http.ResponseWriter, r *http.Request, page string) {
	return func(w http.ResponseWriter, r *http.Request, page string) {
		var apiKey string
		if indexKeyAllowed(r, data.ServerAPIKey) {
			apiKey = data.ServerAPIKey
		}
		config := fmt.Sprintf(`<script>window.__WALLFACER__={serverApiKey:%q,version:%q};</script>`, apiKey, data.Version)
		webserver.WritePage(w, r, strings.Replace(page, "</head>", config+"</head>", 1))
	}
}
