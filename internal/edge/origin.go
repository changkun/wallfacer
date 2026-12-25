// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/loopback"
)

// fromOwnPage reports whether no page of another site has made a request.
func fromOwnPage(r *http.Request) bool { return sameHostOrigin(r.Header.Get("Origin"), r.Host) }

// sameHostOrigin reports whether a browser Origin belongs to this server:
// the origin's host:port equals the request Host, or both are loopback
// aliases (localhost, 127.0.0.1, ::1) on the same port. An empty Origin
// passes, as in a request that changes something: browsers always send it on a WebSocket
// upgrade, so an absent header is a non-browser client that could not have
// been driven by a foreign page.
func sameHostOrigin(origin, host string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, host) {
		return true
	}
	originHost, originPort := splitHostPortDefault(u.Host, u.Scheme)
	reqHost, reqPort := splitHostPortDefault(host, "http")
	return loopback.Host(originHost) && loopback.Host(reqHost) && originPort == reqPort
}

// splitHostPortDefault splits host[:port], filling the scheme's default port
// (443 for https/wss, 80 otherwise) when none is given.
func splitHostPortDefault(hostport, scheme string) (host, port string) {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
		port = ""
	}
	if port == "" {
		port = "80"
		if scheme == "https" || scheme == "wss" {
			port = "443"
		}
	}
	return host, port
}
