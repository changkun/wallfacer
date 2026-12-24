// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/webserver"
)

// consolePage returns what writes a page of `wallfacer run` for
// webserver.Mount: the built page with the runtime configuration in it. The
// server key is in the page only for a caller that indexKeyAllowed admits.
func consolePage(serverAPIKey string, cloudMode bool) func(w http.ResponseWriter, r *http.Request, page string) {
	mode := "local"
	if cloudMode {
		mode = "cloud"
	}
	return func(w http.ResponseWriter, r *http.Request, page string) {
		var apiKey string
		if indexKeyAllowed(r, serverAPIKey) {
			apiKey = serverAPIKey
		}
		config := fmt.Sprintf(`<script>window.__WALLFACER__={mode:%q,serverApiKey:%q,version:%q};</script>`, mode, apiKey, Version)
		webserver.WritePage(w, r, strings.Replace(page, "</head>", config+"</head>", 1))
	}
}
