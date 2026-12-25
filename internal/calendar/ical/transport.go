// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"syscall"
	"time"

	"latere.ai/x/pkg/otel"
)

// errLocal means that an address leads into the network of this computer.
var errLocal = errors.New("ical: the address leads into the local network")

// newTransport returns what the file is asked for with. An address, and each one that
// it leads to, was given by somebody who may want wallfacer to ask the devices of the
// local network for something. So the address that is really dialled is checked, after
// the name was looked up. thisComputer allows those of this computer.
//
// A proxy is not used, as it would look up the name and dial in place of this check.
func newTransport(thisComputer bool) http.RoundTripper {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil || !mayAsk(at.Addr(), thisComputer) {
			return errLocal
		}
		return nil
	}}
	return hidden{otel.Transport(revealed{&http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: patience,
		DisableKeepAlives:     true, // the next request is minutes away
	}})}
}

// notPublic are the networks that are not on the internet, or are another way to one
// that is not, and for which netip has no name.
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // of a provider, and of networks such as Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("fec0::/10"), // the local networks of IPv6 as they once were
	netip.MustParsePrefix("::/96"),     // these and the next contain an IPv4 address
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func mayAsk(ip netip.Addr, thisComputer bool) bool {
	ip = ip.Unmap()
	if thisComputer && ip.IsLoopback() {
		return true
	}
	return ip.IsGlobalUnicast() && !ip.IsPrivate() &&
		!slices.ContainsFunc(notPublic, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// A trace has the address of each request. hidden gives it only the host, and revealed,
// which is behind the trace, puts the address back.

type addressKey struct{}

type hidden struct{ next http.RoundTripper }

func (h hidden) RoundTrip(req *http.Request) (*http.Response, error) {
	bare := req.Clone(context.WithValue(req.Context(), addressKey{}, req.URL))
	bare.URL = &url.URL{Scheme: req.URL.Scheme, Host: req.URL.Host, Path: "/"}
	return h.next.RoundTrip(bare)
}

type revealed struct{ next http.RoundTripper }

func (r revealed) RoundTrip(req *http.Request) (*http.Response, error) {
	full := req.Clone(req.Context())
	full.URL, _ = req.Context().Value(addressKey{}).(*url.URL)
	return r.next.RoundTrip(full)
}
