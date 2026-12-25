// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"latere.ai/x/wallfacer/internal/logger"
)

// listen binds addr, or a free port on the same host when it is taken, by
// another wallfacer for example. It returns the port it got.
func listen(ctx context.Context, addr string) (net.Listener, int, error) {
	// ctx bounds the lookup of the address and not the listener.
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		logger.Main.Warn("requested address unavailable, finding free port", "addr", addr, "error", err)
		host, _, _ := net.SplitHostPort(addr)
		ln, err = lc.Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return nil, 0, fmt.Errorf("listen: %w", err)
		}
	}
	bound, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close() // it was never used
		return nil, 0, fmt.Errorf("listen: %s is not a TCP address", ln.Addr())
	}
	return ln, bound.Port, nil
}

// normalizeBrowserVisibleHostPort derives a host:port string suitable for
// display and CSRF origin checks. When the listener bound to a wildcard
// address (0.0.0.0 or ::), it substitutes the originally requested host or
// falls back to "localhost" so the resulting address is reachable from a browser.
func normalizeBrowserVisibleHostPort(requestedAddr string, addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	if isWildcardHost(host) {
		host = "localhost"
		if requested, _, err := net.SplitHostPort(requestedAddr); err == nil && !isWildcardHost(requested) {
			host = requested
		}
	}
	return net.JoinHostPort(host, port)
}

// browserURL is where a browser on this machine finds a board that was asked to
// listen on addr and got port.
func browserURL(addr string, port int) string {
	host, _, _ := net.SplitHostPort(addr)
	if isWildcardHost(host) {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}

// isWildcardHost reports whether a listener on host takes connections on every
// address of the machine, so that host names none of them.
func isWildcardHost(host string) bool {
	return host == "" || host == "0.0.0.0" || host == "::" || host == "[::]"
}
