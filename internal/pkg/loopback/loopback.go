// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package loopback tells the names of this machine from those of others.
package loopback

import (
	"net"
	"strings"
)

// Host reports whether host, a name or an IP address without a port, stands for
// this machine: what is sent there passes no network.
func Host(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
