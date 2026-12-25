// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/pkg/bearer"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/failure"
)

// limitBody limits the size of the request body for downstream handlers.
func limitBody(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}

var (
	failUnauthorized = failure.New(http.StatusUnauthorized, "unauthorized",
		"Access needs a sign-in or the server key. Reload the page, or open it with ?token= followed by the key.")
)

// refuseForeignOrigin validates the Origin/Referer header against the expected host.
// Safe methods (GET, HEAD, OPTIONS) are always allowed. State-changing methods
// require the Origin or Referer header to match either the server's known
// host:port or the request's own Host header. The latter handles remote access
// where the browser-visible address differs from the bind address (e.g. IP,
// custom hostname, port-forwarding). When neither Origin nor Referer is present
// the request is allowed through — this covers API clients and tools that
// don't send browser-style origin headers.
func refuseForeignOrigin(serverHostPort string) func(http.Handler) http.Handler {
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
				failure.ForeignOrigin.Answer(w, r, fmt.Errorf("origin %q names no host", raw))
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
			failure.ForeignOrigin.Answer(w, r, fmt.Errorf("origin %q is neither %q nor %q", raw, allowedHost, r.Host))
		})
	}
}

// requireKey requires the server key as a bearer token. Routes
// marked KeyInURL in the route table also take it as ?token=. The console and
// /metrics need no key (see openMatcher), and neither do the requests of the
// redirect sign-in that signInRoute admits. The sandbox proxy checks its callers
// itself, by a token that is not the key (see sandboxProxy).
//
// A request that already carries an identity, from the session cookie or a
// token (see latere.CookieAuth and latere.OptionalAuth), passes without the key only
// when its TCP peer is loopback. The index page already hands such a peer the
// key (see indexKeyAllowed in internal/edge), so the identity grants it nothing
// it could not present anyway. A peer on another host needs the key whatever
// identity it presents: an identity says who the caller is, not that the owner
// of this machine admitted them.
func requireKey(apiKey string) func(http.Handler) http.Handler {
	key := strings.TrimSpace(apiKey)
	// Constant-time compares: a plain == returns on the first differing byte and
	// leaks how much of the key a probe got right. Without a key there is
	// nothing to match, and not the empty ?token= either.
	matches := func(token string) bool { return key != "" && bearer.Equal(token, key) }
	keyInURL, isOpen := keyInURLMatcher(), openMatcher()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isOpen(r) || signInRoute(r) || strings.HasPrefix(r.URL.Path, sandboxProxyPrefix) {
				next.ServeHTTP(w, r)
				return
			}
			if _, ok := auth.PrincipalFromContext(r.Context()); ok && isLoopbackPeer(r.RemoteAddr) {
				next.ServeHTTP(w, r)
				return
			}
			if keyInURL(r) && matches(r.URL.Query().Get("token")) {
				next.ServeHTTP(w, r)
				return
			}
			got, ok := auth.BearerToken(r.Header.Get("Authorization"))
			if !ok || !matches(got) {
				failUnauthorized.Answer(w, r, nil)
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
// They pass only from a peer on this machine. A session passes the key check,
// so a peer on another host that could reach both routes would sign in with an
// account of its own and hold a session the key no longer stops. A loopback peer
// is handed the key with the index page, so admitting it grants nothing it could
// not already present.
//
// The ways to sign out need a credential. They sign the whole machine out,
// because they clear the token store shared with the command line, and a
// signed-in browser reaches them through its session.
func signInRoute(r *http.Request) bool {
	return r.Method == http.MethodGet && (r.URL.Path == "/login" || r.URL.Path == "/callback") &&
		isLoopbackPeer(r.RemoteAddr)
}

// isLoopbackPeer reports whether remoteAddr, a host:port TCP peer address as
// in http.Request.RemoteAddr, is a loopback IP: the caller runs on this
// machine. It reads the peer address and never a forwarded header, so a
// reverse proxy on another host does not make its clients loopback.
func isLoopbackPeer(remoteAddr string) bool {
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

// requirePerson lets only a signed-in caller through where the comments go by a
// sign-in. The console cannot be the one to ask: this instance keeps the token of the last sign-in
// and the comments it fetched with it, so it could serve them to a browser that
// is signed out. Without a sign-in, or when the computer itself has joined a
// server, there is nobody to tell apart, and every caller passes.
func (e *Edge) requirePerson(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.PrincipalFromContext(r.Context()); !ok && e.account.provider != nil {
			if _, joined := e.sharing.Joined(); !joined {
				failure.SignInRequired.Answer(w, r, nil)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

var failNotAdministrator = failure.New(http.StatusForbidden, "administrator_required",
	"Only an administrator of the platform can do this.")

// requireAdministrator lets only an administrator of the platform through.
func requireAdministrator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := auth.PrincipalFromContext(r.Context())
		if !ok {
			failure.SignInRequired.Answer(w, r, nil)
			return
		}
		if !c.Administrator {
			failNotAdministrator.Answer(w, r, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}
