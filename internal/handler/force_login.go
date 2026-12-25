// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/auth"
)

// unprotectedPaths are never answered with a redirect: the steps of the sign-in
// itself, which would lead back to themselves, and addresses that a page reads
// from a script.
var unprotectedPaths = map[string]struct{}{
	"/login":         {},
	"/callback":      {},
	"/logout":        {},
	"/logout/notify": {},
	"/api/config":    {},
	"/api/me":        {},
	"/favicon.ico":   {},
}

// unprotectedPrefixes begin the addresses of what a page loads, which answer
// with a file or not at all. What the page of an artifact loads comes without
// the session, and is opened by the ticket in its address.
var unprotectedPrefixes = []string{
	"/css/",
	"/js/",
	"/assets/",
	"/static/",
	"/artifact/",
}

// ForceLogin sends a browser that opens a page without being signed in to
// /login, and from there back to the page. It asks for this only where sign-in
// is configured, and the server installs it in cloud mode only: a local run
// belongs to one person, who may work without an account.
//
// Requests to the API are not redirected. BearerAuthMiddleware refuses them.
func (h *Handler) ForceLogin(next http.Handler) http.Handler {
	if !h.HasAuth() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldForceLogin(r) {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := auth.PrincipalFromContext(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, loginRedirectURL(r), http.StatusFound)
	})
}

// shouldForceLogin encodes the request-shape gate: only GETs for
// HTML paths that are not in the allowlist get considered. API
// requests with Accept: application/json pass through untouched, so
// 401 stays 401 instead of becoming a browser redirect.
func shouldForceLogin(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if _, ok := unprotectedPaths[r.URL.Path]; ok {
		return false
	}
	for _, p := range unprotectedPrefixes {
		if strings.HasPrefix(r.URL.Path, p) {
			return false
		}
	}
	// Browser navigation requests carry Accept with text/html somewhere
	// in the list. XHR / fetch calls typically don't. This is a
	// heuristic but matches what the platform's other services use.
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/html")
}

// loginRedirectURL returns the /login address that brings the browser back to
// the page r asked for. The parameter is the one the sign-in client reads. A
// request whose target names another host gets a plain /login, so the sign-in
// can only end on this server. A server key in the target is left out, because
// the session of the sign-in takes its place.
func loginRedirectURL(r *http.Request) string {
	page := r.URL.RequestURI()
	u, err := url.Parse(page)
	if err != nil || u.Host != "" || u.Scheme != "" || !strings.HasPrefix(page, "/") {
		return "/login"
	}
	if query := u.Query(); query.Has("token") {
		query.Del("token")
		u.RawQuery = query.Encode()
		page = u.RequestURI()
	}
	return "/login?" + url.Values{"return_to": {page}}.Encode()
}
