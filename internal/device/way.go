// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package device

import (
	"cmp"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
)

// By is how a device reaches this computer.
//
//ts:export DeviceBy
type By string

// The ways that there can be.
const (
	ByName      By = "name"      // the same network, by the name that the computer has there
	ByNetwork   By = "network"   // the same network, by its number
	ByTailscale By = "tailscale" // from anywhere, with Tailscale on both
	ByOwn       By = "own"       // what the person has set up
)

// A Way is an address under which a device may find this computer.
//
//ts:export DeviceWay
type Way struct {
	By      By     `json:"by"`
	Address string `json:"address"` // without a slash at its end
	// Encrypted means that nobody on the way can read along.
	Encrypted bool `json:"encrypted"`
}

// ErrAddress means that a text is not the address of a server.
var ErrAddress = errors.New("device: not an address")

// Own returns the way of an address that a person has entered.
func Own(address string) (Way, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return Way{}, ErrAddress
	}
	return Way{By: ByOwn, Address: u.Scheme + "://" + u.Host, Encrypted: u.Scheme == "https"}, nil
}

// Choose keeps the way that the person wants to use. One that Wallfacer finds by itself
// is kept without its address, which changes with the network.
func (d *Devices) Choose(way Way) error {
	if way.By != ByOwn {
		way.Address, way.Encrypted = "", false
	}
	return d.file.Change(func(was kept) (kept, error) {
		was.Way = way
		return was, nil
	})
}

// Ways returns those that there are now, of which the first is the one to use: what the
// person has chosen, if it is still there.
func (d *Devices) Ways(found []Way) ([]Way, error) {
	now, err := d.file.View()
	ways := append([]Way{}, found...) // the console gets a list, also an empty one
	if now.Way.By == ByOwn {
		ways = append(ways, now.Way)
	}
	slices.SortStableFunc(ways, func(a, b Way) int {
		return cmp.Compare(rank(a.By == now.Way.By), rank(b.By == now.Way.By))
	})
	return ways, err
}

func rank(chosen bool) int {
	if chosen {
		return 0
	}
	return 1
}

// A Computer is what is known of this one in its networks.
type Computer struct {
	Name string // as others in the network find it, or empty
	// Addresses are its numbers, the one first over which it reaches others.
	Addresses []netip.Addr
}

// tailscale has the numbers that Tailscale gives.
var tailscale = netip.MustParsePrefix("100.64.0.0/10")

// Ways returns those to a server that listens at an address of the computer.
func (c Computer) Ways(at net.Addr) []Way {
	tcp, ok := at.(*net.TCPAddr)
	if !ok || tcp.IP.IsLoopback() {
		return nil
	}
	listens, everywhere := tcp.AddrPort().Addr().Unmap(), tcp.IP.IsUnspecified()
	address := func(host string) string { return "http://" + net.JoinHostPort(host, strconv.Itoa(tcp.Port)) }

	var ways []Way
	if c.Name != "" && everywhere {
		ways = append(ways, Way{By: ByName, Address: address(c.Name)})
	}
	for _, by := range []By{ByNetwork, ByTailscale} {
		i := slices.IndexFunc(c.Addresses, func(a netip.Addr) bool {
			return (everywhere || a == listens) && (tailscale.Contains(a) == (by == ByTailscale)) && (a.IsPrivate() || by == ByTailscale)
		})
		if i >= 0 {
			ways = append(ways, Way{By: by, Address: address(c.Addresses[i].String()), Encrypted: by == ByTailscale})
		}
	}
	return ways
}

// virtual begins the names of networks that only programs on this computer are in.
var virtual = []string{"docker", "br-", "veth", "virbr", "vmnet", "vboxnet", "bridge", "podman", "cni", "flannel"}

// ThisComputer looks at the networks that the computer is in now.
func ThisComputer() Computer {
	var c Computer
	// Only macOS says the name with this ending, and only then others find it by the name.
	if name, err := os.Hostname(); err == nil && strings.HasSuffix(name, ".local") {
		c.Name = strings.ToLower(name)
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return c
	}
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || slices.ContainsFunc(virtual, func(begins string) bool { return strings.HasPrefix(i.Name, begins) }) {
			continue
		}
		addresses, err := i.Addrs()
		if err != nil {
			continue // it has gone
		}
		for _, a := range addresses {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && !p.Addr().IsLoopback() && !p.Addr().IsLinkLocalUnicast() {
				c.Addresses = append(c.Addresses, p.Addr())
			}
		}
	}
	if first, ok := outward(); ok {
		slices.SortStableFunc(c.Addresses, func(a, b netip.Addr) int { return cmp.Compare(rank(a == first), rank(b == first)) })
	}
	return c
}

// outward returns the number under which the computer would send something out. Nothing is
// sent: the address is one of those that are for documents only.
func outward() (netip.Addr, bool) {
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:9")))
	if err != nil {
		return netip.Addr{}, false
	}
	defer conn.Close() //nolint:errcheck // nothing was sent
	at, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return netip.Addr{}, false
	}
	return at.AddrPort().Addr().Unmap(), true
}
