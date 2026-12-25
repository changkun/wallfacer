// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"html/template"
	"net/http"

	"latere.ai/x/wallfacer/internal/coordinator"
)

// webHome is all that this server shows in a browser.
var webHome = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Wallfacer comment server</title>
<h1>Wallfacer comment server</h1>
<p>This server shares comments on specs between people who run Wallfacer. It has no console.</p>
<p>To connect to it, start Wallfacer with this variable, or add the line to <code>~/.wallfacer/.env</code>, and sign in:</p>
<pre>WALLFACER_COORDINATION_URL={{.}}</pre>
</html>
`))

// serveWebHome says what this server is and how to connect to it.
func serveWebHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_ = webHome.Execute(w, coordinatorAddress(r)) // the browser went away
}

// coordinatorAddress is the address of the coordinator as the sender of r
// reaches this server. TLS usually ends at a proxy, which says so in
// X-Forwarded-Proto.
func coordinatorAddress(r *http.Request) string {
	scheme := "ws"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "wss"
	}
	return scheme + "://" + r.Host + coordinator.Path
}
