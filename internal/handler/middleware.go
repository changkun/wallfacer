// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/pkg/bearer"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/constants"
)

// Convenience aliases so callers can write handler.BodyLimitDefault etc.
// These re-export constants used by MaxBytesMiddleware to enforce per-route
// request body size limits.
const (
	BodyLimitDefault    = constants.BodyLimitDefault
	BodyLimitFeedback   = constants.BodyLimitFeedback
	BodyLimitWhiteboard = constants.BodyLimitWhiteboard
	BodyLimitFile       = constants.BodyLimitFile
)

// MaxBytesMiddleware limits the size of the request body for downstream handlers.
func MaxBytesMiddleware(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}

var (
	failUnauthorized = newFailure(http.StatusUnauthorized, "unauthorized",
		"Access needs a sign-in or the server key. Reload the page, or open it with ?token= followed by the key.")
	failForeignOrigin = newFailure(http.StatusForbidden, "foreign_origin",
		"The request came from another site and was refused.")
)

// CSRFMiddleware validates the Origin/Referer header against the expected host.
// Safe methods (GET, HEAD, OPTIONS) are always allowed. State-changing methods
// require the Origin or Referer header to match either the server's known
// host:port or the request's own Host header. The latter handles remote access
// where the browser-visible address differs from the bind address (e.g. IP,
// custom hostname, port-forwarding). When neither Origin nor Referer is present
// the request is allowed through — this covers API clients and tools that
// don't send browser-style origin headers.
func CSRFMiddleware(serverHostPort string) func(http.Handler) http.Handler {
	allowedHost := strings.TrimSpace(serverHostPort)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Safe methods never need CSRF protection.
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			if allowedHost == "" {
				next.ServeHTTP(w, r)
				return
			}
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			referer := strings.TrimSpace(r.Header.Get("Referer"))
			// Allow requests without Origin/Referer (non-browser clients).
			if origin == "" && referer == "" {
				next.ServeHTTP(w, r)
				return
			}
			raw := origin
			if raw == "" {
				raw = referer
			}
			parsed, err := url.Parse(raw)
			if err != nil || parsed.Host == "" {
				fail(w, r, failForeignOrigin, fmt.Errorf("origin %q names no host", raw))
				return
			}
			// Accept if the origin matches either the server's known host:port
			// or the Host header of this request (same-origin check). The Host
			// header reflects the address the user actually typed, so this
			// covers remote/IP access without weakening CSRF protection.
			if parsed.Host == allowedHost || (r.Host != "" && parsed.Host == r.Host) {
				next.ServeHTTP(w, r)
				return
			}
			fail(w, r, failForeignOrigin, fmt.Errorf("origin %q is neither %q nor %q", raw, allowedHost, r.Host))
		})
	}
}

// BearerAuthMiddleware requires the server key as a bearer token. Routes
// marked KeyInURL in the route table also take it as ?token=. The console and
// /metrics need no key (see openMatcher), and neither do the requests of the
// redirect sign-in that signInRoute admits. The sandbox proxy checks its callers
// itself, by a token that is not the key (see SandboxProxy).
//
// A request that already carries an identity from the session cookie or a
// bearer JWT (populated upstream by auth.CookieAuth and auth.OptionalAuth)
// passes without the key in two cases only:
//
//   - cloudMode is set. Sign-in is forced there and data is scoped per
//     principal, so the identity is the credential and the key stays an
//     optional credential for scripts.
//   - The TCP peer is loopback. The index page already hands such a peer the
//     key (see indexKeyAllowed in internal/cli), so the identity grants it
//     nothing it could not present anyway.
//
// On an instance that is not in cloud mode, a peer on another host therefore
// needs the server key whatever identity it presents: an identity says who
// the caller is, not that the operator admitted them, and a local instance
// does not scope its data to the principal.
//
// Without an apiKey a local instance checks nothing. In cloud mode an identity
// is then the only credential, and the health check stays open, because a
// probe has nothing it could present.
func BearerAuthMiddleware(apiKey string, cloudMode bool) func(http.Handler) http.Handler {
	key := strings.TrimSpace(apiKey)
	if key == "" && !cloudMode {
		return func(next http.Handler) http.Handler { return next }
	}
	keyInURL, isOpen := keyInURLMatcher(), openMatcher()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isOpen(r) || signInRoute(r, cloudMode) || (key == "" && healthProbe(r)) ||
				strings.HasPrefix(r.URL.Path, sandboxProxyPrefix) {
				next.ServeHTTP(w, r)
				return
			}
			// An identity stands in for the key in cloud mode and for a
			// peer on this machine; see the function comment.
			if _, ok := auth.PrincipalFromContext(r.Context()); ok && (cloudMode || IsLoopbackPeer(r.RemoteAddr)) {
				next.ServeHTTP(w, r)
				return
			}
			if key == "" {
				fail(w, r, failUnauthorized, nil)
				return
			}
			// Constant-time compares: a plain == returns on the first differing
			// byte and leaks how much of the key a probe got right.
			if keyInURL(r) && bearer.Equal(r.URL.Query().Get("token"), key) {
				next.ServeHTTP(w, r)
				return
			}
			got, ok := auth.BearerToken(r.Header.Get("Authorization"))
			if !ok || !bearer.Equal(got, key) {
				fail(w, r, failUnauthorized, nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// keyInURLMatcher returns a function that reports whether the route table lets
// a request carry the server key in its address.
func keyInURLMatcher() func(*http.Request) bool {
	routes := http.NewServeMux()
	for _, route := range apicontract.Routes {
		if route.KeyInURL {
			routes.Handle(route.FullPattern(), http.NotFoundHandler())
		}
	}
	return func(r *http.Request) bool {
		_, pattern := routes.Handler(r)
		return pattern != ""
	}
}

// signInRoute reports whether r is a request of the redirect sign-in that
// passes without a credential: GET /login, which sends the browser to the
// issuer, and GET /callback, which the issuer sends it back to. Both are browser
// navigations, which cannot carry an Authorization header, and a signed-out
// browser has no session to pass the key check with either.
//
// In cloud mode they pass from every host, since signing in is how anybody gets
// in there. So do /logout and /logout/notify, which end only the session they
// come with: the issuer calls the second in a frame that has no credential.
//
// Elsewhere the first two pass only from a peer on this machine. A session
// passes the key check, so a peer on another host that could reach both
// routes would sign in with an account of its own and hold a session the key
// no longer stops. A loopback peer is handed the key with the index page, so
// admitting it grants nothing it could not already present. The other two sign
// the whole machine out there, because they clear the token store shared with
// the command line, and a signed-in browser reaches /logout through its session.
func signInRoute(r *http.Request, cloudMode bool) bool {
	if r.Method != http.MethodGet {
		return false
	}
	switch r.URL.Path {
	case "/login", "/callback":
		return cloudMode || IsLoopbackPeer(r.RemoteAddr)
	case "/logout", "/logout/notify":
		return cloudMode
	}
	return false
}

func healthProbe(r *http.Request) bool {
	return r.Method == http.MethodGet && r.URL.Path == "/api/debug/health"
}

// IsLoopbackPeer reports whether remoteAddr, a host:port TCP peer address as
// in http.Request.RemoteAddr, is a loopback IP: the caller runs on this
// machine. It reads the peer address and never a forwarded header, so a
// reverse proxy on another host does not make its clients loopback.
func IsLoopbackPeer(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// openMatcher returns a function that reports whether a request needs no key:
// a GET that no route of the table and nothing under /api/ or /internal/ takes.
// What is left is the console, which must load before it can show anything, an
// address it does not know included; /metrics, whose scraper cannot present a
// key and which holds no user data; and the files of the artifacts, which the
// ticket in their address opens (see ServeArtifact).
func openMatcher() func(*http.Request) bool {
	closed := http.NewServeMux()
	for _, pattern := range []string{"GET /api/", "GET /internal/"} {
		closed.Handle(pattern, http.NotFoundHandler())
	}
	for _, route := range apicontract.Routes {
		closed.Handle(route.FullPattern(), http.NotFoundHandler())
	}
	return func(r *http.Request) bool {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return false
		}
		_, pattern := closed.Handler(r)
		return pattern == ""
	}
}
