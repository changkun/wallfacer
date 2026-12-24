// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/webserver"
)

// consolePage returns the page of `wallfacer run` for webserver.Mount: the
// built index.html with the runtime configuration in it. The server key is in
// the page only for a caller that indexKeyAllowed admits.
//
// The build prerenders the product page into index.html. It is right only for
// "/" in cloud mode; under any other address it would show for a moment before
// the real page replaces it, so there it is cleared.
func consolePage(serverAPIKey string, cloudMode bool) func(index string) http.HandlerFunc {
	mode := "local"
	if cloudMode {
		mode = "cloud"
	}
	return func(index string) http.HandlerFunc {
		withConfig := func(apiKey string) string {
			config := fmt.Sprintf(`<script>window.__WALLFACER__={mode:%q,serverApiKey:%q,version:%q};</script>`, mode, apiKey, Version)
			return strings.Replace(index, "</head>", config+"</head>", 1)
		}
		keyed, anonymous := withConfig(serverAPIKey), withConfig("")
		return func(w http.ResponseWriter, r *http.Request) {
			page := anonymous
			if indexKeyAllowed(r, serverAPIKey) {
				page = keyed
			}
			if !cloudMode || r.URL.Path != "/" {
				page = clearPrerendered(page)
			}
			webserver.WritePage(w, page)
		}
	}
}

// clearPrerendered makes the browser drop the prerendered markup and build the
// page anew. The script stands before the first module script, so it runs before
// the application starts.
func clearPrerendered(page string) string {
	const script = `<script>var e=document.getElementById("app");if(e)e.textContent=""</script>`
	page = strings.Replace(page, `data-server-rendered="true"`, "", 1)
	return strings.Replace(page, `<script type="module"`, script+`<script type="module"`, 1)
}
