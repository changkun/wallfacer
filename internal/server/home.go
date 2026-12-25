// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"cmp"
	"html/template"
	"net/http"

	"latere.ai/x/wallfacer/internal/coordinator"
)

// homePage is all that a server without a way to sign in shows in a browser. It
// is read by somebody who wants to connect, and by whoever sets the server up.
var homePage = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Wallfacer server</title>
<h1>Wallfacer server</h1>
<p>This server shares comments on specs between people who run Wallfacer. Nobody can sign in here yet, so it has no console.</p>
<h2>Connect to it with an account at latere.ai</h2>
<p>Start Wallfacer with this variable, or add the line to <code>~/.wallfacer/.env</code>, and sign in:</p>
<pre>WALLFACER_COORDINATION_URL={{.}}</pre>
<h2>Let people sign in here</h2>
<p>Start this server with its own address in <code>WALLFACER_URL</code> and with the services to sign in with in <code>WALLFACER_SIGNIN</code>, for example <code>google</code>, <code>github</code> or the sign-in of your company. The configuration guide of Wallfacer says under “Signing in” how to register the server there.</p>
</html>
`))

// webHome says what this server is and how to connect to it. address is that of
// the server, or empty when it is not configured.
func webHome(address string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_ = homePage.Execute(w, coordinator.Address(cmp.Or(address, addressIn(r)))) // the browser went away
	}
}

// addressIn is the address of this server as the sender of r reaches it. It is
// good for a text that the sender reads and for nothing else, because the sender
// writes it. TLS usually ends at a proxy, which says so in X-Forwarded-Proto.
func addressIn(r *http.Request) string {
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}
